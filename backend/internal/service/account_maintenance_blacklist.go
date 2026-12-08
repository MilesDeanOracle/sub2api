package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
)

// AccountMaintenanceBlacklist is the saved blacklist of the maintenance table.
// An account is hidden when its ID is listed or when it belongs to any listed group.
type AccountMaintenanceBlacklist struct {
	GroupIDs   []int64 `json:"group_ids"`
	AccountIDs []int64 `json:"account_ids"`
}

// AccountMaintenanceBlacklistAccount is one selectable account of the blacklist dialog.
type AccountMaintenanceBlacklistAccount struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Platform string `json:"platform"`
}

// AccountMaintenanceBlacklistGroup is one selectable group with its member accounts.
type AccountMaintenanceBlacklistGroup struct {
	ID       int64                                `json:"id"`
	Name     string                               `json:"name"`
	Platform string                               `json:"platform,omitempty"`
	Accounts []AccountMaintenanceBlacklistAccount `json:"accounts"`
}

// AccountMaintenanceBlacklistOptions is everything the blacklist dialog can select.
type AccountMaintenanceBlacklistOptions struct {
	Groups            []AccountMaintenanceBlacklistGroup   `json:"groups"`
	UngroupedAccounts []AccountMaintenanceBlacklistAccount `json:"ungrouped_accounts"`
}

// GetBlacklist returns the saved blacklist. Nothing is hidden when it was never
// saved or holds a value that cannot be read.
func (s *AccountMaintenanceService) GetBlacklist(ctx context.Context) (*AccountMaintenanceBlacklist, error) {
	if s == nil || s.settings == nil {
		return emptyAccountMaintenanceBlacklist(), nil
	}
	raw, err := s.settings.GetValue(ctx, SettingKeyAccountMaintenanceBlacklist)
	if err != nil {
		if errors.Is(err, ErrSettingNotFound) {
			return emptyAccountMaintenanceBlacklist(), nil
		}
		return nil, fmt.Errorf("get account maintenance blacklist: %w", err)
	}
	var blacklist AccountMaintenanceBlacklist
	if strings.TrimSpace(raw) != "" {
		// A malformed value must not take the whole table down: hide nothing instead.
		if err := json.Unmarshal([]byte(raw), &blacklist); err != nil {
			slog.Warn("account maintenance: invalid blacklist setting", "error", err)
			blacklist = AccountMaintenanceBlacklist{}
		}
	}
	saved := normalizeAccountMaintenanceBlacklist(blacklist)
	return &saved, nil
}

// SetBlacklist replaces the whole blacklist and returns the saved value.
func (s *AccountMaintenanceService) SetBlacklist(ctx context.Context, blacklist AccountMaintenanceBlacklist) (*AccountMaintenanceBlacklist, error) {
	if s == nil || s.settings == nil {
		return nil, errors.New("account maintenance service is not configured")
	}
	saved := normalizeAccountMaintenanceBlacklist(blacklist)
	if len(saved.GroupIDs) > accountMaintenanceBlacklistMaxGroups ||
		len(saved.AccountIDs) > accountMaintenanceBlacklistMaxAccounts {
		return nil, ErrAccountMaintenanceBlacklistTooLarge
	}
	data, err := json.Marshal(saved)
	if err != nil {
		return nil, fmt.Errorf("marshal account maintenance blacklist: %w", err)
	}
	if err := s.settings.Set(ctx, SettingKeyAccountMaintenanceBlacklist, string(data)); err != nil {
		return nil, fmt.Errorf("save account maintenance blacklist: %w", err)
	}
	return &saved, nil
}

// BlacklistOptions lists every group with its member accounts plus the ungrouped accounts.
func (s *AccountMaintenanceService) BlacklistOptions(ctx context.Context) (*AccountMaintenanceBlacklistOptions, error) {
	if s == nil {
		return nil, errors.New("account maintenance service is not configured")
	}
	return s.accounts.BlacklistOptions(ctx)
}

func emptyAccountMaintenanceBlacklist() *AccountMaintenanceBlacklist {
	return &AccountMaintenanceBlacklist{GroupIDs: []int64{}, AccountIDs: []int64{}}
}

// normalizeAccountMaintenanceBlacklist drops non-positive and duplicate IDs, sorts
// both lists and always returns non-nil slices so the API never emits null.
func normalizeAccountMaintenanceBlacklist(blacklist AccountMaintenanceBlacklist) AccountMaintenanceBlacklist {
	normalize := func(ids []int64) []int64 {
		out := normalizeAccountMaintenanceIDs(ids)
		if len(out) == 0 {
			return []int64{}
		}
		sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
		return out
	}
	return AccountMaintenanceBlacklist{
		GroupIDs:   normalize(blacklist.GroupIDs),
		AccountIDs: normalize(blacklist.AccountIDs),
	}
}
