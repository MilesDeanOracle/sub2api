package service

import (
	"context"
	"crypto/sha256"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// Keep the account projection read-only. Credentials and raw probe data never
// leave the service, including when an account has no usable API key.
type OperationsFundAccount struct {
	ID           int64    `json:"id"`
	Name         string   `json:"name"`
	UpstreamRate *float64 `json:"upstream_rate"`
	Schedulable  bool     `json:"schedulable"`
	Groups       []string `json:"groups"`
	CanRepresent bool     `json:"can_represent"`
}

type OperationsFundGroup struct {
	BaseURL          string                  `json:"base_url"`
	Alias            string                  `json:"alias"`
	RepresentativeID int64                   `json:"representative_id"`
	Accounts         []OperationsFundAccount `json:"accounts"`
	representative   *Account
}

// Separate settings allow alias edits and representative changes to be saved
// independently. Hashing keeps even long tenant URLs within the key length limit.
func operationsFundKeys(base string) (string, string) {
	id := fmt.Sprintf("%x", sha256.Sum256([]byte(base)))
	return "operations_fund_alias_" + id, "operations_fund_rep_" + id
}

func ListOperationsFundGroups(ctx context.Context, admin AdminService, repo SettingRepository) ([]OperationsFundGroup, error) {
	accounts := make([]Account, 0)
	for page := 1; ; page++ {
		batch, total, err := admin.ListAccounts(ctx, page, 200, "", "", "", "", 0, "", "id", "asc")
		if err != nil {
			return nil, err
		}
		accounts = append(accounts, batch...)
		if len(batch) == 0 || int64(len(accounts)) >= total {
			break
		}
	}
	return LoadOperationsFundGroups(ctx, repo, accounts)
}

func LoadOperationsFundGroups(ctx context.Context, repo SettingRepository, accounts []Account) ([]OperationsFundGroup, error) {
	byBase := make(map[string][]*Account)
	keys := make([]string, 0)
	for i := range accounts {
		account := &accounts[i]
		base := operationsBaseURL(account.GetCredential("base_url"))
		if base == "" {
			continue
		}
		if _, found := byBase[base]; !found {
			aliasKey, repKey := operationsFundKeys(base)
			keys = append(keys, aliasKey, repKey)
		}
		byBase[base] = append(byBase[base], account)
	}
	groups := make([]OperationsFundGroup, 0, len(byBase))
	if len(keys) == 0 {
		return groups, nil
	}
	if repo == nil {
		return nil, fmt.Errorf("fund monitoring settings unavailable")
	}
	settings, err := repo.GetMultiple(ctx, keys)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	for base, members := range byBase {
		aliasKey, repKey := operationsFundKeys(base)
		repID, _ := strconv.ParseInt(settings[repKey], 10, 64)
		group := OperationsFundGroup{BaseURL: base, Alias: settings[aliasKey]}
		for _, account := range members {
			row := OperationsFundAccount{
				ID: account.ID, Name: account.Name, Schedulable: account.Schedulable,
				CanRepresent: strings.TrimSpace(account.GetCredential("api_key")) != "",
				Groups:       make([]string, 0, len(account.Groups)),
			}
			for _, g := range account.Groups {
				if g != nil {
					row.Groups = append(row.Groups, g.Name)
				}
			}
			if rate, ok := openAIFreshUpstreamBillingRate(account, now); ok {
				row.UpstreamRate = &rate
			}
			group.Accounts = append(group.Accounts, row)
			// Never silently switch credentials if the representative moved or was deleted.
			if repID > 0 && account.ID == repID && row.CanRepresent {
				group.RepresentativeID = repID
				group.representative = account
			}
		}
		groups = append(groups, group)
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].BaseURL < groups[j].BaseURL })
	return groups, nil
}

// The URL in the request is a concurrency check, never a target for an HTTP call.
func SaveOperationsFund(ctx context.Context, repo SettingRepository, account *Account, base string, alias *string) error {
	if account == nil || base == "" || operationsBaseURL(account.GetCredential("base_url")) != base {
		return infraerrors.Conflict("FUND_URL_CHANGED", "Account URL changed. Refresh and try again.")
	}
	if repo == nil {
		return fmt.Errorf("fund monitoring settings unavailable")
	}
	aliasKey, repKey := operationsFundKeys(base)
	if alias != nil {
		name := strings.TrimSpace(*alias)
		if utf8.RuneCountInString(name) > 100 {
			return infraerrors.BadRequest("FUND_ALIAS_TOO_LONG", "Alias exceeds 100 characters")
		}
		return repo.Set(ctx, aliasKey, name)
	}
	if strings.TrimSpace(account.GetCredential("api_key")) == "" {
		return infraerrors.BadRequest("FUND_API_KEY_REQUIRED", "The representative account requires an API key")
	}
	return repo.Set(ctx, repKey, strconv.FormatInt(account.ID, 10))
}
