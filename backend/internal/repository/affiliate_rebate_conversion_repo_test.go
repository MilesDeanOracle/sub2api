package repository

import (
	"context"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestAffiliateRebateConversionRepositorySQL(t *testing.T) {
	source, err := os.ReadFile("affiliate_rebate_conversion_repo.go")
	require.NoError(t, err)
	content := string(source)

	// Enabled-rule lookup only returns enabled rows for the specified inviter.
	require.Contains(t, content, "FROM affiliate_rebate_conversion_rules")
	require.Contains(t, content, "WHERE user_id = $1\n  AND enabled = true")
	// One rule per user: upsert overwrites the existing row.
	require.Contains(t, content, "ON CONFLICT (user_id) DO UPDATE SET")
	require.Contains(t, content, "updated_at = NOW()")
	// Rules list joins users and sorts by most recently updated.
	require.Contains(t, content, "JOIN users u ON u.id = r.user_id")
	require.Contains(t, content, "ORDER BY r.updated_at DESC, r.user_id DESC")
	// Logs list keeps all selected source types and supports filtering and paging.
	require.Contains(t, content, "FROM affiliate_rebate_conversion_logs l")
	require.Contains(t, content, "LEFT JOIN users invitee ON invitee.id = l.invitee_user_id")
	require.Contains(t, content, "l.source_type = $")
	require.Contains(t, content, "l.inviter_user_id = $")
	require.Contains(t, content, "LIMIT $")
	require.Contains(t, content, "OFFSET $")
}

func TestAffiliateAccrualWritesConversionLogInSameTransaction(t *testing.T) {
	affiliateSource, err := os.ReadFile("affiliate_repo.go")
	require.NoError(t, err)
	content := string(affiliateSource)

	start := strings.Index(content, "func (r *affiliateRepository) accrueQuota(")
	require.Positive(t, start)
	end := strings.Index(content[start:], "\nfunc (r *affiliateRepository) GetAccruedRebateFromInvitee(")
	require.Positive(t, end)
	accrue := content[start : start+end]

	// The ledger row returns its generated id and the conversion log uses it
	// inside the same withTx closure, so both commit or roll back together.
	require.Contains(t, accrue, "r.withTx(ctx, func(txCtx context.Context, txClient *dbent.Client) error")
	require.Contains(t, accrue, "INSERT INTO user_affiliate_ledger")
	require.Contains(t, accrue, "RETURNING id")
	require.Contains(t, accrue, "INSERT INTO affiliate_rebate_conversion_logs")
	require.Contains(t, accrue, "ledger_id,")
	require.Contains(t, accrue, "conversion.OriginalBaseAmount")
	require.Contains(t, accrue, "conversion.ConvertedBaseAmount")
	require.Contains(t, accrue, "conversion.ConversionPercent")
	require.Contains(t, accrue, "conversion.ProbabilityPercent")
	require.Contains(t, accrue, "conversion.RebateRatePercent")
	require.Contains(t, accrue, "amount,")
	require.Greater(t, strings.Index(accrue, "RETURNING id"), strings.Index(accrue, "INSERT INTO user_affiliate_ledger"))
	require.Greater(t, strings.Index(accrue, "INSERT INTO affiliate_rebate_conversion_logs"), strings.Index(accrue, "RETURNING id"))
}

func TestAffiliateRebateConversionMigrationOnlyAddsNewTables(t *testing.T) {
	source, err := os.ReadFile("../../migrations/278_affiliate_rebate_conversion.sql")
	require.NoError(t, err)
	content := string(source)

	require.Contains(t, content, "CREATE TABLE IF NOT EXISTS affiliate_rebate_conversion_rules")
	require.Contains(t, content, "CREATE TABLE IF NOT EXISTS affiliate_rebate_conversion_logs")
	require.Contains(t, content, "CREATE UNIQUE INDEX IF NOT EXISTS idx_affiliate_rebate_conversion_logs_ledger_id")
	require.Contains(t, content, "ON affiliate_rebate_conversion_logs (ledger_id)")
	require.Contains(t, content, "CHECK (conversion_percent >= 0 AND conversion_percent <= 100)")
	require.Contains(t, content, "CHECK (probability_percent >= 0 AND probability_percent <= 100)")
	require.NotContains(t, strings.ToUpper(content), "ALTER TABLE")
}

func newAffiliateConversionMockRepo(t *testing.T) (*affiliateRepository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	t.Cleanup(func() { _ = client.Close() })
	return &affiliateRepository{client: client}, mock
}

func TestAffiliateRepository_AccrueQuotaWithConversionCommitsLedgerAndLogTogether(t *testing.T) {
	repo, mock := newAffiliateConversionMockRepo(t)
	orderID := int64(55)
	snapshot := &service.AffiliateRebateConversionSnapshot{
		InviterUserID:       100,
		InviteeUserID:       200,
		OriginalBaseAmount:  23,
		ConvertedBaseAmount: 2,
		ConversionPercent:   10,
		ProbabilityPercent:  100,
		RebateRatePercent:   20,
		Source: service.AffiliateRebateSource{
			Type:    service.AffiliateRebateSourcePaymentOrder,
			OrderID: &orderID,
		},
	}

	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE user_affiliates SET aff_quota = aff_quota + $1")).
		WithArgs(0.4, int64(100)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`(?s)INSERT INTO user_affiliate_ledger.*RETURNING id`).
		WithArgs(int64(100), 0.4, int64(200), int64(55)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(77)))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO affiliate_rebate_conversion_logs")).
		WithArgs(int64(77), int64(100), int64(200), service.AffiliateRebateSourcePaymentOrder, int64(55), nil, 23.0, 2.0, 10.0, 100.0, 20.0, 0.4).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	applied, err := repo.AccrueQuotaWithConversion(context.Background(), 100, 200, 0.4, 0, &orderID, snapshot)
	require.NoError(t, err)
	require.True(t, applied)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestAffiliateRepository_AccrueQuotaWithConversionRollsBackOnLogFailure(t *testing.T) {
	repo, mock := newAffiliateConversionMockRepo(t)
	snapshot := &service.AffiliateRebateConversionSnapshot{
		OriginalBaseAmount:  23,
		ConvertedBaseAmount: 2,
		ConversionPercent:   10,
		ProbabilityPercent:  100,
		RebateRatePercent:   20,
		Source:              service.AffiliateRebateSource{Type: service.AffiliateRebateSourceAdminBalance},
	}

	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE user_affiliates SET aff_quota = aff_quota + $1")).
		WithArgs(0.4, int64(100)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`(?s)INSERT INTO user_affiliate_ledger.*RETURNING id`).
		WithArgs(int64(100), 0.4, int64(200), nil).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(77)))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO affiliate_rebate_conversion_logs")).
		WillReturnError(errors.New("log insert failed"))
	mock.ExpectRollback()

	applied, err := repo.AccrueQuotaWithConversion(context.Background(), 100, 200, 0.4, 0, nil, snapshot)
	require.ErrorContains(t, err, "insert affiliate conversion log")
	require.False(t, applied)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestAffiliateRepository_GetAffiliateRebateRatePercent(t *testing.T) {
	cases := []struct {
		name   string
		custom any
		global string
		want   float64
	}{
		{name: "custom rate overrides global", custom: 15.5, global: "30", want: 15.5},
		{name: "falls back to global setting", custom: nil, global: "30", want: 30},
		{name: "invalid global falls back to default", custom: nil, global: "not-a-number", want: service.AffiliateRebateRateDefault},
		{name: "missing global falls back to default", custom: nil, global: "", want: service.AffiliateRebateRateDefault},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			repo, mock := newAffiliateConversionMockRepo(t)
			mock.ExpectQuery(`(?s)SELECT ua\.aff_rebate_rate_percent.*FROM users u.*LEFT JOIN user_affiliates ua ON ua\.user_id = u\.id.*WHERE u\.id = \$1`).
				WithArgs(int64(42), service.SettingKeyAffiliateRebateRate).
				WillReturnRows(sqlmock.NewRows([]string{"custom_rate", "global_rate"}).AddRow(tc.custom, tc.global))
			rate, err := repo.GetAffiliateRebateRatePercent(context.Background(), 42)
			require.NoError(t, err)
			require.InDelta(t, tc.want, rate, 1e-9)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}

	repo, mock := newAffiliateConversionMockRepo(t)
	rate, err := repo.GetAffiliateRebateRatePercent(context.Background(), 0)
	require.NoError(t, err)
	require.InDelta(t, service.AffiliateRebateRateDefault, rate, 1e-9)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestAffiliateRepository_ListRebateConversionRulesIncludesRebateRate(t *testing.T) {
	repo, mock := newAffiliateConversionMockRepo(t)
	now := time.Now()
	mock.ExpectQuery(`(?s)SELECT COUNT\(\*\).*FROM affiliate_rebate_conversion_rules r.*LEFT JOIN user_affiliates ua ON ua\.user_id = r\.user_id.*LEFT JOIN settings s ON s\.key = 'affiliate_rebate_rate'`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(1)))
	mock.ExpectQuery(`(?s)SELECT r\.user_id,.*r\.threshold_amount::double precision.*ua\.aff_rebate_rate_percent::double precision.*COALESCE\(s\.value, ''\).*ORDER BY r\.updated_at DESC.*LIMIT \$1 OFFSET \$2`).
		WithArgs(20, 0).
		WillReturnRows(sqlmock.NewRows([]string{
			"user_id", "email", "username", "enabled", "conversion_percent", "probability_percent", "threshold_amount",
			"custom_rate", "global_rate", "created_at", "updated_at",
		}).AddRow(int64(42), "a@example.com", "alice", true, 10.0, 50.0, 25.0, nil, "30", now, now))

	items, total, err := repo.ListRebateConversionRules(context.Background(), service.AffiliateRebateConversionRuleFilter{})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, items, 1)
	require.Equal(t, int64(42), items[0].UserID)
	require.InDelta(t, 25, items[0].ThresholdAmount, 1e-9)
	require.InDelta(t, 30, items[0].RebateRatePercent, 1e-9)
	require.NoError(t, mock.ExpectationsWereMet())
}
