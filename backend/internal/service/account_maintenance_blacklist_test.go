package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/stretchr/testify/require"
)

func TestAccountMaintenanceBlacklistEmptyWhenNeverSaved(t *testing.T) {
	svc, _, _, _, _, _ := newAccountMaintenanceTestServiceWithSettings()

	blacklist, err := svc.GetBlacklist(context.Background())

	require.NoError(t, err)
	require.Equal(t, &AccountMaintenanceBlacklist{GroupIDs: []int64{}, AccountIDs: []int64{}}, blacklist)
}

func TestAccountMaintenanceBlacklistSetNormalizesIDs(t *testing.T) {
	svc, _, _, _, _, settings := newAccountMaintenanceTestServiceWithSettings()

	saved, err := svc.SetBlacklist(context.Background(), AccountMaintenanceBlacklist{
		GroupIDs:   []int64{9, 3, 3, 0, -1},
		AccountIDs: []int64{30, 10, 10},
	})

	require.NoError(t, err)
	require.Equal(t, []int64{3, 9}, saved.GroupIDs)
	require.Equal(t, []int64{10, 30}, saved.AccountIDs)

	var stored AccountMaintenanceBlacklist
	require.NoError(t, json.Unmarshal([]byte(settings.values[SettingKeyAccountMaintenanceBlacklist]), &stored))
	require.Equal(t, *saved, stored)

	loaded, err := svc.GetBlacklist(context.Background())
	require.NoError(t, err)
	require.Equal(t, saved, loaded)
}

func TestAccountMaintenanceBlacklistSetEmptyClears(t *testing.T) {
	svc, _, _, _, _, settings := newAccountMaintenanceTestServiceWithSettings()
	settings.values[SettingKeyAccountMaintenanceBlacklist] = `{"group_ids":[7],"account_ids":[3]}`

	saved, err := svc.SetBlacklist(context.Background(), AccountMaintenanceBlacklist{})

	require.NoError(t, err)
	require.Equal(t, &AccountMaintenanceBlacklist{GroupIDs: []int64{}, AccountIDs: []int64{}}, saved)
	require.JSONEq(t, `{"group_ids":[],"account_ids":[]}`, settings.values[SettingKeyAccountMaintenanceBlacklist])
}

func TestAccountMaintenanceBlacklistMalformedValueHidesNothing(t *testing.T) {
	svc, _, _, _, _, settings := newAccountMaintenanceTestServiceWithSettings()
	settings.values[SettingKeyAccountMaintenanceBlacklist] = "{not json"

	blacklist, err := svc.GetBlacklist(context.Background())

	require.NoError(t, err)
	require.Equal(t, &AccountMaintenanceBlacklist{GroupIDs: []int64{}, AccountIDs: []int64{}}, blacklist)
}

func TestAccountMaintenanceBlacklistSetRejectsOversized(t *testing.T) {
	svc, _, _, _, _, settings := newAccountMaintenanceTestServiceWithSettings()
	ids := make([]int64, accountMaintenanceBlacklistMaxAccounts+1)
	for i := range ids {
		ids[i] = int64(i + 1)
	}

	_, err := svc.SetBlacklist(context.Background(), AccountMaintenanceBlacklist{AccountIDs: ids})

	require.ErrorIs(t, err, ErrAccountMaintenanceBlacklistTooLarge)
	require.NotContains(t, settings.values, SettingKeyAccountMaintenanceBlacklist)
}

func TestAccountMaintenanceBlacklistStoreErrorsPropagate(t *testing.T) {
	svc, _, _, _, _, settings := newAccountMaintenanceTestServiceWithSettings()
	settings.getErr = errors.New("db down")
	_, err := svc.GetBlacklist(context.Background())
	require.ErrorIs(t, err, settings.getErr)

	svc, _, _, _, _, settings = newAccountMaintenanceTestServiceWithSettings()
	settings.setErr = errors.New("db down")
	_, err = svc.SetBlacklist(context.Background(), AccountMaintenanceBlacklist{AccountIDs: []int64{1}})
	require.ErrorIs(t, err, settings.setErr)
}

func seedAccountMaintenanceBlacklistFixture(accounts *fakeAccountMaintenanceAccounts) {
	accounts.accounts[1] = &Account{ID: 1, Name: "in-blacklisted-group", GroupIDs: []int64{7}}
	accounts.accounts[2] = &Account{ID: 2, Name: "kept", GroupIDs: []int64{8}}
	accounts.accounts[3] = &Account{ID: 3, Name: "blacklisted-account", GroupIDs: []int64{8}}
	accounts.accounts[4] = &Account{ID: 4, Name: "ungrouped"}
}

func TestAccountMaintenanceListHidesBlacklistedAccounts(t *testing.T) {
	svc, _, accounts, _, _, settings := newAccountMaintenanceTestServiceWithSettings()
	seedAccountMaintenanceBlacklistFixture(accounts)
	settings.values[SettingKeyAccountMaintenanceBlacklist] = `{"group_ids":[7],"account_ids":[3]}`

	result, err := svc.List(context.Background(), AccountMaintenanceListParams{Page: 1, PageSize: 20})

	require.NoError(t, err)
	ids := make([]int64, 0, len(result.Items))
	for _, row := range result.Items {
		ids = append(ids, row.ID)
	}
	require.Equal(t, []int64{2, 4}, ids)
	require.Equal(t, int64(2), result.Total)
	require.Equal(t, []int64{3}, accounts.excludeAccountIDs)
	require.Equal(t, []int64{7}, accounts.excludeGroupIDs)
}

func TestAccountMaintenanceListWithoutBlacklistExcludesNothing(t *testing.T) {
	svc, _, accounts, _, _, _ := newAccountMaintenanceTestServiceWithSettings()
	seedAccountMaintenanceBlacklistFixture(accounts)

	result, err := svc.List(context.Background(), AccountMaintenanceListParams{Page: 1, PageSize: 20})

	require.NoError(t, err)
	require.Len(t, result.Items, 4)
	require.Empty(t, accounts.excludeAccountIDs)
	require.Empty(t, accounts.excludeGroupIDs)
}

func TestAccountMaintenanceListFailsWhenBlacklistUnreadable(t *testing.T) {
	svc, _, accounts, _, _, settings := newAccountMaintenanceTestServiceWithSettings()
	seedAccountMaintenanceBlacklistFixture(accounts)
	settings.getErr = errors.New("db down")

	_, err := svc.List(context.Background(), AccountMaintenanceListParams{Page: 1, PageSize: 20})

	require.ErrorIs(t, err, settings.getErr)
}

func TestAccountMaintenanceOverallReportHidesBlacklistedAccounts(t *testing.T) {
	svc, _, accounts, _, _, settings := newAccountMaintenanceTestServiceWithSettings()
	seedAccountMaintenanceBlacklistFixture(accounts)
	settings.values[SettingKeyAccountMaintenanceBlacklist] = `{"group_ids":[7],"account_ids":[3]}`

	result, err := svc.OverallReport(context.Background(), AccountMaintenanceListParams{Page: 1, PageSize: 20})

	require.NoError(t, err)
	require.Equal(t, int64(2), result.Total)
	require.Equal(t, int64(2), result.Items[0].AccountID)
	require.Equal(t, int64(4), result.Items[1].AccountID)
}

func TestAccountMaintenanceBlacklistOptionsPassThrough(t *testing.T) {
	svc, _, accounts, _, _, _ := newAccountMaintenanceTestServiceWithSettings()
	accounts.options = &AccountMaintenanceBlacklistOptions{
		Groups: []AccountMaintenanceBlacklistGroup{{ID: 7, Name: "group", Accounts: []AccountMaintenanceBlacklistAccount{}}},
	}

	options, err := svc.BlacklistOptions(context.Background())

	require.NoError(t, err)
	require.Same(t, accounts.options, options)

	accounts.optionsErr = errors.New("boom")
	_, err = svc.BlacklistOptions(context.Background())
	require.ErrorIs(t, err, accounts.optionsErr)
}

type accountMaintenanceListerStub struct {
	AccountRepository

	calls             int
	params            pagination.PaginationParams
	platform, search  string
	groupID           int64
	onlyAccountIDs    []int64
	excludeAccountIDs []int64
	excludeGroupIDs   []int64
}

func (s *accountMaintenanceListerStub) ListForMaintenance(_ context.Context, params pagination.PaginationParams, platform, search string, groupID int64, onlyAccountIDs, excludeAccountIDs, excludeGroupIDs []int64) ([]Account, int64, error) {
	s.calls++
	s.params = params
	s.platform = platform
	s.search = search
	s.groupID = groupID
	s.onlyAccountIDs = onlyAccountIDs
	s.excludeAccountIDs = excludeAccountIDs
	s.excludeGroupIDs = excludeGroupIDs
	return []Account{{ID: 1}}, 1, nil
}

func (s *accountMaintenanceListerStub) ListMaintenanceBlacklistOptions(context.Context) (*AccountMaintenanceBlacklistOptions, error) {
	return &AccountMaintenanceBlacklistOptions{}, nil
}

type accountMaintenanceAdminStub struct {
	AdminService

	validated []int64
	err       error
}

func (s *accountMaintenanceAdminStub) ValidateAccountGroupBindings(_ context.Context, groupIDs []int64) error {
	s.validated = append(s.validated, groupIDs...)
	return s.err
}

func TestAccountMaintenanceAccountReaderListsThroughRepository(t *testing.T) {
	repo := &accountMaintenanceListerStub{}
	admin := &accountMaintenanceAdminStub{}
	reader := NewAccountMaintenanceAccountReader(admin, repo)

	accounts, total, err := reader.ListAccountsForMaintenance(context.Background(), AccountMaintenanceListParams{
		Page:     2,
		PageSize: 50,
		Platform: "openai",
		Search:   "acc",
		GroupID:  7,
	}, []int64{5}, AccountMaintenanceBlacklist{AccountIDs: []int64{3}, GroupIDs: []int64{9}})

	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, accounts, 1)
	require.Equal(t, []int64{7}, admin.validated)
	require.Equal(t, pagination.PaginationParams{Page: 2, PageSize: 50, SortBy: "name", SortOrder: "asc"}, repo.params)
	require.Equal(t, "openai", repo.platform)
	require.Equal(t, "acc", repo.search)
	require.Equal(t, int64(7), repo.groupID)
	require.Equal(t, []int64{5}, repo.onlyAccountIDs)
	require.Equal(t, []int64{3}, repo.excludeAccountIDs)
	require.Equal(t, []int64{9}, repo.excludeGroupIDs)
}

func TestAccountMaintenanceAccountReaderKeepsGroupValidation(t *testing.T) {
	repo := &accountMaintenanceListerStub{}
	admin := &accountMaintenanceAdminStub{err: errors.New("composite groups cannot be bound in simple mode")}
	reader := NewAccountMaintenanceAccountReader(admin, repo)

	_, _, err := reader.ListAccountsForMaintenance(context.Background(), AccountMaintenanceListParams{GroupID: 7}, nil, AccountMaintenanceBlacklist{})

	require.ErrorIs(t, err, admin.err)
	require.Equal(t, 0, repo.calls)
}

func TestAccountMaintenanceAccountReaderRequiresMaintenanceQueries(t *testing.T) {
	reader := NewAccountMaintenanceAccountReader(&accountMaintenanceAdminStub{}, nil)

	_, _, err := reader.ListAccountsForMaintenance(context.Background(), AccountMaintenanceListParams{}, nil, AccountMaintenanceBlacklist{})
	require.Error(t, err)

	_, err = reader.BlacklistOptions(context.Background())
	require.Error(t, err)
}

func TestAccountMaintenanceAccountReaderPassesProbeFilterAsOnlyIDs(t *testing.T) {
	// An empty-but-non-nil only list must reach the repository as-is: the
	// repository turns it into an empty page instead of listing everything.
	repo := &accountMaintenanceListerStub{}
	reader := NewAccountMaintenanceAccountReader(&accountMaintenanceAdminStub{}, repo)

	_, _, err := reader.ListAccountsForMaintenance(context.Background(), AccountMaintenanceListParams{}, []int64{}, AccountMaintenanceBlacklist{})

	require.NoError(t, err)
	require.Equal(t, []int64{}, repo.onlyAccountIDs)
	require.NotNil(t, repo.onlyAccountIDs)
}

// newAccountMaintenanceProbeStatusService starts the service before seeding the
// runs: on first use a real service fails runs left queued by an older process,
// which would sweep the queued probe this fixture relies on.
func newAccountMaintenanceProbeStatusService() (*AccountMaintenanceService, *fakeAccountMaintenanceRepo, *fakeAccountMaintenanceAccounts, *fakeAccountMaintenanceSettings) {
	svc, repo, accounts, _, _, settings := newAccountMaintenanceTestServiceWithSettings()
	svc.ensureStarted(context.Background())
	seedAccountMaintenanceProbeStatusFixture(repo, accounts)
	return svc, repo, accounts, settings
}

// seedAccountMaintenanceProbeStatusFixture leaves the accounts in this state:
//
//	1  probe failed, then probe success          → 正常
//	2  probe success, then probe partial         → 部分异常
//	3  only probe success                        → 正常
//	4  probe failed                              → 错误
//	5  probe success, then a newer failed pull   → 正常: pull runs never count
//	6  probe failed, then a newer queued probe   → matches nothing
//	7  never probed                              → matches nothing
func seedAccountMaintenanceProbeStatusFixture(repo *fakeAccountMaintenanceRepo, accounts *fakeAccountMaintenanceAccounts) {
	for id := int64(1); id <= 7; id++ {
		accounts.accounts[id] = &Account{ID: id, Name: "account-" + string(rune('0'+id))}
	}
	add := func(accountID int64, kind, status string) {
		repo.nextID++
		repo.runs[repo.nextID] = &AccountMaintenanceRun{ID: repo.nextID, AccountID: accountID, Kind: kind, Status: status}
	}
	add(1, AccountMaintenanceKindProbe, AccountMaintenanceStatusFailed)
	add(1, AccountMaintenanceKindProbe, AccountMaintenanceStatusSuccess)
	add(2, AccountMaintenanceKindProbe, AccountMaintenanceStatusSuccess)
	add(2, AccountMaintenanceKindProbe, AccountMaintenanceStatusPartial)
	add(3, AccountMaintenanceKindProbe, AccountMaintenanceStatusSuccess)
	add(4, AccountMaintenanceKindProbe, AccountMaintenanceStatusFailed)
	add(5, AccountMaintenanceKindProbe, AccountMaintenanceStatusSuccess)
	add(5, AccountMaintenanceKindPull, AccountMaintenanceStatusFailed)
	add(6, AccountMaintenanceKindProbe, AccountMaintenanceStatusFailed)
	add(6, AccountMaintenanceKindProbe, AccountMaintenanceStatusQueued)
}

func accountIDsFromMaintenanceRows(rows []AccountMaintenanceRow) []int64 {
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	return ids
}

func TestAccountMaintenanceListFiltersByLatestProbeStatus(t *testing.T) {
	for _, tc := range []struct {
		status string
		want   []int64
	}{
		{status: AccountMaintenanceStatusSuccess, want: []int64{1, 3, 5}},
		{status: AccountMaintenanceStatusPartial, want: []int64{2}},
		{status: AccountMaintenanceStatusFailed, want: []int64{4}},
	} {
		t.Run(tc.status, func(t *testing.T) {
			svc, repo, accounts, _ := newAccountMaintenanceProbeStatusService()

			// Surrounding whitespace is ignored, like the other filters.
			result, err := svc.List(context.Background(), AccountMaintenanceListParams{Page: 1, PageSize: 20, ProbeStatus: " " + tc.status + " "})

			require.NoError(t, err)
			require.Equal(t, tc.want, accountIDsFromMaintenanceRows(result.Items))
			require.Equal(t, int64(len(tc.want)), result.Total)
			require.Equal(t, tc.want, accounts.onlyAccountIDs)
			require.Equal(t, []string{tc.status}, repo.latestProbeStatuses)
		})
	}
}

func TestAccountMaintenanceListWithoutProbeStatusSkipsLookup(t *testing.T) {
	svc, repo, accounts, _ := newAccountMaintenanceProbeStatusService()

	result, err := svc.List(context.Background(), AccountMaintenanceListParams{Page: 1, PageSize: 20, ProbeStatus: "   "})

	require.NoError(t, err)
	require.Len(t, result.Items, 7)
	require.Empty(t, repo.latestProbeStatuses)
	require.Nil(t, accounts.onlyAccountIDs)
}

func TestAccountMaintenanceListProbeStatusWithoutMatchesReturnsEmptyPage(t *testing.T) {
	svc, repo, accounts, _ := newAccountMaintenanceProbeStatusService()
	// Only a pull run exists, so no account has a probe result at all.
	repo.runs = map[int64]*AccountMaintenanceRun{
		1: {ID: 1, AccountID: 1, Kind: AccountMaintenanceKindPull, Status: AccountMaintenanceStatusSuccess},
	}

	result, err := svc.List(context.Background(), AccountMaintenanceListParams{Page: 1, PageSize: 20, ProbeStatus: AccountMaintenanceStatusFailed})

	require.NoError(t, err)
	require.NotNil(t, result.Items)
	require.Empty(t, result.Items)
	require.Equal(t, int64(0), result.Total)
	require.Equal(t, 1, result.Page)
	require.Equal(t, 20, result.PageSize)
	require.Equal(t, 0, accounts.listCalls, "account list must not be queried when no account matches")
}

func TestAccountMaintenanceListProbeStatusLookupErrorPropagates(t *testing.T) {
	svc, repo, accounts, _ := newAccountMaintenanceProbeStatusService()
	repo.latestProbeStatusErr = errors.New("db down")

	_, err := svc.List(context.Background(), AccountMaintenanceListParams{Page: 1, PageSize: 20, ProbeStatus: AccountMaintenanceStatusFailed})

	require.ErrorIs(t, err, repo.latestProbeStatusErr)
	require.Equal(t, 0, accounts.listCalls)
}

func TestAccountMaintenanceListProbeStatusCombinesWithBlacklist(t *testing.T) {
	svc, _, accounts, settings := newAccountMaintenanceProbeStatusService()
	settings.values[SettingKeyAccountMaintenanceBlacklist] = `{"group_ids":[],"account_ids":[3]}`

	result, err := svc.List(context.Background(), AccountMaintenanceListParams{Page: 1, PageSize: 20, ProbeStatus: AccountMaintenanceStatusSuccess})

	require.NoError(t, err)
	// 正常 = accounts 1, 3, 5; the blacklist then removes 3.
	require.Equal(t, []int64{1, 5}, accountIDsFromMaintenanceRows(result.Items))
	require.Equal(t, int64(2), result.Total)
	require.Equal(t, []int64{3}, accounts.excludeAccountIDs)
}

func TestAccountMaintenanceOverallReportFiltersByLatestProbeStatus(t *testing.T) {
	svc, repo, accounts, _ := newAccountMaintenanceProbeStatusService()

	result, err := svc.OverallReport(context.Background(), AccountMaintenanceListParams{Page: 1, PageSize: 20, ProbeStatus: AccountMaintenanceStatusFailed})

	require.NoError(t, err)
	require.Equal(t, []int64{4}, accounts.onlyAccountIDs)
	require.Equal(t, []string{AccountMaintenanceStatusFailed}, repo.latestProbeStatuses)
	require.Equal(t, int64(1), result.Total)
	require.Len(t, result.Items, 1)
	require.Equal(t, int64(4), result.Items[0].AccountID)
}
