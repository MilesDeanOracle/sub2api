//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

type accountMaintenanceBlacklistFixture struct {
	agroup, bgroup        *service.Group
	ahidden, akept, bkept *service.Account
	uhidden, ukept        *service.Account
}

// seedAccountMaintenanceBlacklist binds ahidden to both groups so that a group
// blacklist and an account blacklist can overlap on the same account.
func (s *AccountRepoSuite) seedAccountMaintenanceBlacklist() accountMaintenanceBlacklistFixture {
	t := s.T()
	agroup := mustCreateGroup(t, s.client, &service.Group{Name: "agroup"})
	bgroup := mustCreateGroup(t, s.client, &service.Group{Name: "bgroup"})
	ahidden := mustCreateAccount(t, s.client, &service.Account{Name: "ahidden"})
	akept := mustCreateAccount(t, s.client, &service.Account{Name: "akept"})
	bkept := mustCreateAccount(t, s.client, &service.Account{Name: "bkept"})
	uhidden := mustCreateAccount(t, s.client, &service.Account{Name: "uhidden"})
	ukept := mustCreateAccount(t, s.client, &service.Account{Name: "ukept"})
	mustBindAccountToGroup(t, s.client, ahidden.ID, agroup.ID, 1)
	mustBindAccountToGroup(t, s.client, akept.ID, agroup.ID, 1)
	mustBindAccountToGroup(t, s.client, ahidden.ID, bgroup.ID, 1)
	mustBindAccountToGroup(t, s.client, bkept.ID, bgroup.ID, 1)
	return accountMaintenanceBlacklistFixture{
		agroup: agroup, bgroup: bgroup,
		ahidden: ahidden, akept: akept, bkept: bkept,
		uhidden: uhidden, ukept: ukept,
	}
}

func accountMaintenanceNames(accounts []service.Account) []string {
	names := make([]string, 0, len(accounts))
	for _, account := range accounts {
		names = append(names, account.Name)
	}
	return names
}

func blacklistOptionNames(accounts []service.AccountMaintenanceBlacklistAccount) []string {
	names := make([]string, 0, len(accounts))
	for _, account := range accounts {
		names = append(names, account.Name)
	}
	return names
}

func (s *AccountRepoSuite) TestListForMaintenance_ExcludesBlacklist() {
	f := s.seedAccountMaintenanceBlacklist()
	page := pagination.PaginationParams{Page: 1, PageSize: 10, SortBy: "name", SortOrder: "asc"}

	accounts, total, err := s.repo.ListForMaintenance(s.ctx, page, "", "", 0, nil, nil, nil)
	s.Require().NoError(err)
	s.Require().Equal(int64(5), total)
	s.Require().Equal([]string{"ahidden", "akept", "bkept", "uhidden", "ukept"}, accountMaintenanceNames(accounts))

	// Blacklisting bgroup hides bkept and ahidden; non-positive and duplicate IDs are ignored.
	accounts, total, err = s.repo.ListForMaintenance(s.ctx, page, "", "", 0, nil,
		[]int64{0, -1, f.uhidden.ID, f.uhidden.ID}, []int64{f.bgroup.ID})
	s.Require().NoError(err)
	s.Require().Equal(int64(2), total)
	s.Require().Equal([]string{"akept", "ukept"}, accountMaintenanceNames(accounts))

	// The count behind pagination shrinks with the blacklist.
	secondRow := pagination.PaginationParams{Page: 2, PageSize: 1, SortBy: "name", SortOrder: "asc"}
	accounts, total, err = s.repo.ListForMaintenance(s.ctx, secondRow, "", "", 0, nil, nil, nil)
	s.Require().NoError(err)
	s.Require().Equal(int64(5), total)
	s.Require().Equal([]string{"akept"}, accountMaintenanceNames(accounts))

	accounts, total, err = s.repo.ListForMaintenance(s.ctx, secondRow, "", "", 0, nil, []int64{f.akept.ID}, nil)
	s.Require().NoError(err)
	s.Require().Equal(int64(4), total)
	s.Require().Equal([]string{"bkept"}, accountMaintenanceNames(accounts))
}

func (s *AccountRepoSuite) TestListForMaintenance_OnlyAccountIDs() {
	f := s.seedAccountMaintenanceBlacklist()
	page := pagination.PaginationParams{Page: 1, PageSize: 10, SortBy: "name", SortOrder: "asc"}

	// An empty allow list is an empty page, not "no restriction".
	accounts, total, err := s.repo.ListForMaintenance(s.ctx, page, "", "", 0, []int64{}, nil, nil)
	s.Require().NoError(err)
	s.Require().Equal(int64(0), total)
	s.Require().Empty(accountMaintenanceNames(accounts))

	accounts, total, err = s.repo.ListForMaintenance(s.ctx, page, "", "", 0, []int64{f.ukept.ID, f.ahidden.ID, 1 << 40}, nil, nil)
	s.Require().NoError(err)
	s.Require().Equal(int64(2), total)
	s.Require().Equal([]string{"ahidden", "ukept"}, accountMaintenanceNames(accounts))

	// The allow list narrows the other filters instead of replacing them.
	accounts, total, err = s.repo.ListForMaintenance(s.ctx, page, "", "b", 0, []int64{f.ahidden.ID, f.akept.ID, f.bkept.ID}, nil, nil)
	s.Require().NoError(err)
	s.Require().Equal(int64(1), total)
	s.Require().Equal([]string{"bkept"}, accountMaintenanceNames(accounts))

	accounts, total, err = s.repo.ListForMaintenance(s.ctx, page, "", "b", f.bgroup.ID, []int64{f.ahidden.ID, f.akept.ID, f.bkept.ID}, nil, nil)
	s.Require().NoError(err)
	s.Require().Equal(int64(1), total)
	s.Require().Equal([]string{"bkept"}, accountMaintenanceNames(accounts))

	accounts, total, err = s.repo.ListForMaintenance(s.ctx, page, "", "", 0,
		[]int64{f.ahidden.ID, f.akept.ID, f.ukept.ID}, []int64{f.akept.ID}, []int64{f.bgroup.ID})
	s.Require().NoError(err)
	s.Require().Equal(int64(1), total)
	s.Require().Equal([]string{"ukept"}, accountMaintenanceNames(accounts))
}

// The table edits priority and schedulable in place, so the list has to load
// both columns with their stored values.
func (s *AccountRepoSuite) TestListForMaintenance_LoadsPriorityAndSchedulable() {
	paused := mustCreateAccount(s.T(), s.client, &service.Account{Name: "prio-paused", Priority: 7})
	s.Require().NoError(s.client.Account.UpdateOneID(paused.ID).SetSchedulable(false).Exec(s.ctx))
	mustCreateAccount(s.T(), s.client, &service.Account{Name: "prio-active", Priority: 1})
	page := pagination.PaginationParams{Page: 1, PageSize: 10, SortBy: "name", SortOrder: "asc"}

	accounts, total, err := s.repo.ListForMaintenance(s.ctx, page, "", "prio-", 0, nil, nil, nil)

	s.Require().NoError(err)
	s.Require().Equal(int64(2), total)
	s.Require().Equal([]string{"prio-active", "prio-paused"}, accountMaintenanceNames(accounts))
	s.Require().Equal(1, accounts[0].Priority)
	s.Require().True(accounts[0].Schedulable)
	s.Require().Equal(7, accounts[1].Priority)
	s.Require().False(accounts[1].Schedulable)
}

func mustInsertMaintenanceRun(t *testing.T, db sqlExecutor, accountID int64, kind, status string, createdAt time.Time) int64 {
	t.Helper()
	rows, err := db.QueryContext(context.Background(), `
		INSERT INTO account_maintenance_runs (account_id, kind, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, NOW())
		RETURNING id
	`, accountID, kind, status, createdAt)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	require.True(t, rows.Next())
	var id int64
	require.NoError(t, rows.Scan(&id))
	return id
}

func TestAccountMaintenanceLatestProbeStatusIDs(t *testing.T) {
	tx := testEntTx(t)
	ctx := context.Background()
	probe, pull := service.AccountMaintenanceKindProbe, service.AccountMaintenanceKindPull
	newAccount := func(name string) *service.Account {
		return mustCreateAccount(t, tx.Client(), &service.Account{Name: name})
	}
	older := time.Now().Add(-2 * time.Hour)
	newer := time.Now().Add(-time.Hour)

	recovered := newAccount("recovered")    // failed, then success
	degraded := newAccount("degraded")      // success, then partial
	brokenTie := newAccount("broken-tie")   // success, then failed sharing the same created_at
	broken := newAccount("broken")          // failed only
	pullFailed := newAccount("pull-failed") // probe success, then a newer failed pull
	reprobing := newAccount("reprobing")    // probe failed, then a newer queued probe
	_ = newAccount("never-probed")
	deleted := newAccount("deleted-after-probe")

	mustInsertMaintenanceRun(t, tx, recovered.ID, probe, service.AccountMaintenanceStatusFailed, older)
	mustInsertMaintenanceRun(t, tx, recovered.ID, probe, service.AccountMaintenanceStatusSuccess, newer)
	mustInsertMaintenanceRun(t, tx, degraded.ID, probe, service.AccountMaintenanceStatusSuccess, older)
	mustInsertMaintenanceRun(t, tx, degraded.ID, probe, service.AccountMaintenanceStatusPartial, newer)
	mustInsertMaintenanceRun(t, tx, brokenTie.ID, probe, service.AccountMaintenanceStatusSuccess, newer)
	mustInsertMaintenanceRun(t, tx, brokenTie.ID, probe, service.AccountMaintenanceStatusFailed, newer)
	mustInsertMaintenanceRun(t, tx, broken.ID, probe, service.AccountMaintenanceStatusFailed, newer)
	mustInsertMaintenanceRun(t, tx, pullFailed.ID, probe, service.AccountMaintenanceStatusSuccess, older)
	mustInsertMaintenanceRun(t, tx, pullFailed.ID, pull, service.AccountMaintenanceStatusFailed, newer)
	mustInsertMaintenanceRun(t, tx, reprobing.ID, probe, service.AccountMaintenanceStatusFailed, older)
	mustInsertMaintenanceRun(t, tx, reprobing.ID, probe, service.AccountMaintenanceStatusQueued, newer)
	mustInsertMaintenanceRun(t, tx, deleted.ID, probe, service.AccountMaintenanceStatusSuccess, newer)
	require.NoError(t, tx.Account.DeleteOneID(deleted.ID).Exec(ctx))

	ids, err := accountMaintenanceLatestProbeStatusIDs(ctx, tx, service.AccountMaintenanceStatusSuccess)
	require.NoError(t, err)
	// Runs outlive their account (the table has no foreign key); such IDs are returned
	// as-is and simply match nothing once the account list applies them.
	require.ElementsMatch(t, []int64{pullFailed.ID, recovered.ID, deleted.ID}, ids)

	ids, err = accountMaintenanceLatestProbeStatusIDs(ctx, tx, service.AccountMaintenanceStatusPartial)
	require.NoError(t, err)
	require.ElementsMatch(t, []int64{degraded.ID}, ids)

	ids, err = accountMaintenanceLatestProbeStatusIDs(ctx, tx, service.AccountMaintenanceStatusFailed)
	require.NoError(t, err)
	require.ElementsMatch(t, []int64{brokenTie.ID, broken.ID}, ids)

	// A latest probe that has not finished yet is only reported by its own status.
	ids, err = accountMaintenanceLatestProbeStatusIDs(ctx, tx, service.AccountMaintenanceStatusQueued)
	require.NoError(t, err)
	require.ElementsMatch(t, []int64{reprobing.ID}, ids)

	ids, err = accountMaintenanceLatestProbeStatusIDs(ctx, tx, service.AccountMaintenanceStatusRunning)
	require.NoError(t, err)
	require.Empty(t, ids)
}

func TestListForMaintenance_OnlyAccountIDsMatchesLatestProbeFilter(t *testing.T) {
	tx := testEntTx(t)
	ctx := context.Background()
	client := tx.Client()
	normal := mustCreateAccount(t, client, &service.Account{Name: "filter-normal"})
	failed := mustCreateAccount(t, client, &service.Account{Name: "filter-failed"})
	repo := newAccountRepositoryWithSQL(client, tx, nil)
	now := time.Now()
	mustInsertMaintenanceRun(t, tx, normal.ID, service.AccountMaintenanceKindProbe, service.AccountMaintenanceStatusSuccess, now)
	mustInsertMaintenanceRun(t, tx, failed.ID, service.AccountMaintenanceKindProbe, service.AccountMaintenanceStatusFailed, now)

	ids, err := accountMaintenanceLatestProbeStatusIDs(ctx, tx, service.AccountMaintenanceStatusFailed)
	require.NoError(t, err)

	accounts, total, err := repo.ListForMaintenance(ctx, pagination.PaginationParams{Page: 1, PageSize: 10, SortBy: "name", SortOrder: "asc"}, "", "", 0, ids, nil, nil)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Equal(t, []string{"filter-failed"}, accountMaintenanceNames(accounts))
}

func (s *AccountRepoSuite) TestListForMaintenance_KeepsListFilters() {
	f := s.seedAccountMaintenanceBlacklist()
	page := pagination.PaginationParams{Page: 1, PageSize: 10, SortBy: "name", SortOrder: "asc"}

	accounts, total, err := s.repo.ListForMaintenance(s.ctx, page, "", "a", 0, nil, []int64{f.ahidden.ID}, nil)
	s.Require().NoError(err)
	s.Require().Equal(int64(1), total)
	s.Require().Equal([]string{"akept"}, accountMaintenanceNames(accounts))

	accounts, total, err = s.repo.ListForMaintenance(s.ctx, page, "", "", f.bgroup.ID, nil, []int64{f.bkept.ID}, nil)
	s.Require().NoError(err)
	s.Require().Equal(int64(1), total)
	s.Require().Equal([]string{"ahidden"}, accountMaintenanceNames(accounts))

	accounts, total, err = s.repo.ListForMaintenance(s.ctx, page, "", "", service.AccountListGroupUngrouped, nil, []int64{f.uhidden.ID}, nil)
	s.Require().NoError(err)
	s.Require().Equal(int64(1), total)
	s.Require().Equal([]string{"ukept"}, accountMaintenanceNames(accounts))
}

func (s *AccountRepoSuite) TestListMaintenanceBlacklistOptions() {
	f := s.seedAccountMaintenanceBlacklist()
	// A group without accounts stays selectable, and a soft-deleted account drops out.
	mustCreateGroup(s.T(), s.client, &service.Group{Name: "cempty"})
	s.Require().NoError(s.client.Account.DeleteOneID(f.bkept.ID).Exec(s.ctx))

	options, err := s.repo.ListMaintenanceBlacklistOptions(s.ctx)

	s.Require().NoError(err)
	// The migrated schema seeds its own empty groups, so look the fixture groups up by name.
	byName := make(map[string]service.AccountMaintenanceBlacklistGroup, len(options.Groups))
	names := make([]string, 0, len(options.Groups))
	for _, group := range options.Groups {
		byName[group.Name] = group
		names = append(names, group.Name)
	}
	s.Require().IsNonDecreasing(names)

	agroup := byName["agroup"]
	s.Require().Equal(f.agroup.ID, agroup.ID)
	s.Require().Equal(service.PlatformAnthropic, agroup.Platform)
	s.Require().Equal([]string{"ahidden", "akept"}, blacklistOptionNames(agroup.Accounts))
	s.Require().Equal(f.ahidden.ID, agroup.Accounts[0].ID)
	s.Require().Equal(service.PlatformAnthropic, agroup.Accounts[0].Platform)
	s.Require().Equal([]string{"ahidden"}, blacklistOptionNames(byName["bgroup"].Accounts))
	s.Require().Empty(byName["cempty"].Accounts)
	s.Require().Equal([]string{"uhidden", "ukept"}, blacklistOptionNames(options.UngroupedAccounts))
}

// A probe pulls the account's models first while the probe itself is the account's
// active run, so that pull has to be recorded without taking the single active slot.
func TestAccountMaintenanceInsertFinishedRun(t *testing.T) {
	tx := testEntTx(t)
	ctx := context.Background()
	account := mustCreateAccount(t, tx.Client(), &service.Account{Name: "finished-run"})
	probe, pull := service.AccountMaintenanceKindProbe, service.AccountMaintenanceKindPull
	mustInsertMaintenanceRun(t, tx, account.ID, probe, service.AccountMaintenanceStatusRunning, time.Now())

	startedAt := time.Now().Add(-time.Minute).Truncate(time.Microsecond)
	finishedAt := time.Now().Truncate(time.Microsecond)
	success := &service.AccountMaintenanceRun{
		AccountID:    account.ID,
		Kind:         pull,
		Status:       service.AccountMaintenanceStatusSuccess,
		ModelCount:   3,
		SuccessCount: 3,
		StartedAt:    &startedAt,
		FinishedAt:   &finishedAt,
	}
	require.NoError(t, accountMaintenanceInsertFinishedRun(ctx, tx, success))
	// Several finished pulls may coexist with the active probe run.
	failed := &service.AccountMaintenanceRun{
		AccountID:    account.ID,
		Kind:         pull,
		Status:       service.AccountMaintenanceStatusFailed,
		ErrorMessage: "拉取上游模型失败：upstream down",
	}
	require.NoError(t, accountMaintenanceInsertFinishedRun(ctx, tx, failed))

	var stored int
	rows, err := tx.QueryContext(ctx, `
		SELECT COUNT(*)
		FROM account_maintenance_runs
		WHERE account_id = $1
		  AND kind = $2
		  AND status = 'success'
		  AND model_count = 3
		  AND success_count = 3
		  AND started_at = $3
		  AND finished_at = $4
	`, account.ID, pull, startedAt, finishedAt)
	require.NoError(t, err)
	require.True(t, rows.Next())
	require.NoError(t, rows.Scan(&stored))
	require.NoError(t, rows.Close())
	require.Equal(t, 1, stored, "the finished pull must be stored with its own counts and times")

	// The probe run keeps the active slot: another active run is still refused.
	_, err = tx.ExecContext(ctx, `
		INSERT INTO account_maintenance_runs (account_id, kind, status, created_at, updated_at)
		VALUES ($1, $2, 'queued', NOW(), NOW())
	`, account.ID, pull)
	require.Error(t, err, "an account may only have one active run")

	// Only finished runs may be recorded this way.
	err = accountMaintenanceInsertFinishedRun(ctx, tx, &service.AccountMaintenanceRun{
		AccountID: account.ID,
		Kind:      pull,
		Status:    service.AccountMaintenanceStatusRunning,
	})
	require.Error(t, err)
	require.Error(t, accountMaintenanceInsertFinishedRun(ctx, tx, nil))
}
