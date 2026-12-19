//go:build integration

package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

// 分组用量的 token 指标改为“日汇总 + 小时汇总 + 头部 + 尾段”之后，
// 必须与直接扫描 usage_logs 的结果完全一致。这里以 usage_logs 明细为基准，
// 在多种时区、水位状态、数据变更下逐分组逐窗口对比。

// groupTokenSeedRow 是一条用于造数的 usage_logs 记录。
type groupTokenSeedRow struct {
	id        int64
	groupID   any // int64 或 nil（NULL group_id）
	cost      float64
	input     int64
	cacheCrt  int64
	cacheRead int64
	createdAt time.Time
}

// buildGroupTokenSeedRows 围绕 now 造一批跨越 12 天的记录，刻意覆盖：
// 窗口边界（恰好 24h / 7d 前、边界前后 1 分钟）、整点与半点、今日零点前后、保留期（8 天）之外的旧数据。
func buildGroupTokenSeedRows(now time.Time, loc *time.Location) []groupTokenSeedRow {
	groups := []any{int64(10), int64(20), nil}
	offsetsMinutes := []int{
		0, 1, 5, 30, 59, 60, 61, 90, 180, 600, 1000, 1380, 1439, 1440, 1441,
		2000, 2900, 4300, 7000, 10000, 10079, 10080, 10081, 10110, 10170, 10200,
		11520, 12000, 13000, 14400, 17000,
	}
	var rows []groupTokenSeedRow
	id := int64(0)
	add := func(group any, at time.Time) {
		id++
		rows = append(rows, groupTokenSeedRow{
			id:        id,
			groupID:   group,
			cost:      float64(id) * 0.25,
			input:     1 + id*3,
			cacheCrt:  id * 5 % 11,
			cacheRead: id * 7 % 13,
			createdAt: at,
		})
	}
	hourStart := now.In(loc).Truncate(time.Hour) // 仅用于造边界数据，不参与被测逻辑
	for gi, group := range groups {
		for oi, minutes := range offsetsMinutes {
			// 错开分组，避免所有分组落在完全相同的时刻。
			at := now.Add(-time.Duration(minutes)*time.Minute - time.Duration(gi*7+oi%3)*time.Second)
			add(group, at)
		}
		// 本地零点前后与整点边界。
		dayStart := time.Date(now.In(loc).Year(), now.In(loc).Month(), now.In(loc).Day(), 0, 0, 0, 0, loc)
		for _, at := range []time.Time{
			dayStart, dayStart.Add(-time.Second), dayStart.Add(time.Second),
			dayStart.AddDate(0, 0, -1), dayStart.AddDate(0, 0, -7), dayStart.AddDate(0, 0, -7).Add(-time.Second),
			hourStart.Add(-24 * time.Hour), hourStart.Add(-24*time.Hour - time.Second), hourStart.Add(-7 * 24 * time.Hour),
		} {
			add(group, at.Add(time.Duration(gi)*time.Millisecond))
		}
	}
	return rows
}

func seedGroupTokenRows(t *testing.T, ctx context.Context, db *sql.DB, rows []groupTokenSeedRow) {
	t.Helper()
	for _, row := range rows {
		_, err := db.ExecContext(ctx, `
			INSERT INTO usage_logs (id, user_id, group_id, actual_cost, input_tokens, cache_creation_tokens, cache_read_tokens, created_at)
			VALUES ($1, 1, $2, $3, $4, $5, $6, $7)
		`, row.id, row.groupID, row.cost, row.input, row.cacheCrt, row.cacheRead, row.createdAt)
		require.NoError(t, err)
	}
}

// referenceGroupUsageSummaries 直接扫描 usage_logs，作为期望值。
func referenceGroupUsageSummaries(t *testing.T, ctx context.Context, db *sql.DB, todayStart, since24h, since7d time.Time) map[int64]groupUsageSummaryRow {
	t.Helper()
	yesterdayStart := service.GroupUsageYesterdayStart(todayStart)
	rows, err := db.QueryContext(ctx, `
		SELECT
			g.id,
			COALESCE(SUM(ul.actual_cost), 0)::float8,
			COALESCE(SUM(ul.actual_cost) FILTER (WHERE ul.created_at >= $1), 0)::float8,
			COALESCE(SUM(ul.actual_cost) FILTER (WHERE ul.created_at >= $2 AND ul.created_at < $1), 0)::float8,
			COALESCE(SUM(ul.input_tokens), 0)::bigint,
			COALESCE(SUM(ul.cache_creation_tokens), 0)::bigint,
			COALESCE(SUM(ul.cache_read_tokens), 0)::bigint,
			COALESCE(SUM(ul.input_tokens) FILTER (WHERE ul.created_at >= $1), 0)::bigint,
			COALESCE(SUM(ul.cache_creation_tokens) FILTER (WHERE ul.created_at >= $1), 0)::bigint,
			COALESCE(SUM(ul.cache_read_tokens) FILTER (WHERE ul.created_at >= $1), 0)::bigint,
			COALESCE(SUM(ul.input_tokens) FILTER (WHERE ul.created_at >= $3), 0)::bigint,
			COALESCE(SUM(ul.cache_creation_tokens) FILTER (WHERE ul.created_at >= $3), 0)::bigint,
			COALESCE(SUM(ul.cache_read_tokens) FILTER (WHERE ul.created_at >= $3), 0)::bigint,
			COALESCE(SUM(ul.input_tokens) FILTER (WHERE ul.created_at >= $4), 0)::bigint,
			COALESCE(SUM(ul.cache_creation_tokens) FILTER (WHERE ul.created_at >= $4), 0)::bigint,
			COALESCE(SUM(ul.cache_read_tokens) FILTER (WHERE ul.created_at >= $4), 0)::bigint
		FROM groups g
		LEFT JOIN usage_logs ul ON ul.group_id = g.id
		GROUP BY g.id
		ORDER BY g.id
	`, todayStart, yesterdayStart, since24h, since7d)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()

	result := make(map[int64]groupUsageSummaryRow)
	for rows.Next() {
		var row groupUsageSummaryRow
		require.NoError(t, rows.Scan(
			&row.groupID, &row.totalCost, &row.todayCost, &row.yesterdayCost,
			&row.tokens.total.inputTokens, &row.tokens.total.cacheCreationTokens, &row.tokens.total.cacheReadTokens,
			&row.tokens.today.inputTokens, &row.tokens.today.cacheCreationTokens, &row.tokens.today.cacheReadTokens,
			&row.tokens.last24h.inputTokens, &row.tokens.last24h.cacheCreationTokens, &row.tokens.last24h.cacheReadTokens,
			&row.tokens.last7d.inputTokens, &row.tokens.last7d.cacheCreationTokens, &row.tokens.last7d.cacheReadTokens,
		))
		result[row.groupID] = row
	}
	require.NoError(t, rows.Err())
	return result
}

// requireGroupUsageSummariesMatchRaw 断言新查询（及两个对外方法）与基准一致。
func requireGroupUsageSummariesMatchRaw(t *testing.T, ctx context.Context, db *sql.DB, now time.Time, label string) {
	t.Helper()
	todayStart := service.GroupUsageTodayStart(now)
	since24h := now.Add(-24 * time.Hour)
	since7d := now.Add(-7 * 24 * time.Hour)
	expected := referenceGroupUsageSummaries(t, ctx, db, todayStart, since24h, since7d)
	require.NotEmpty(t, expected)

	repo := newUsageLogRepositoryWithSQL(nil, db)
	actualRows, err := repo.queryGroupUsageSummaries(ctx, todayStart, since24h, since7d)
	require.NoError(t, err, label)
	require.Len(t, actualRows, len(expected), label)
	for _, actual := range actualRows {
		want, ok := expected[actual.groupID]
		require.True(t, ok, "%s: 未知分组 %d", label, actual.groupID)
		require.InDelta(t, want.totalCost, actual.totalCost, 1e-6, "%s group=%d totalCost", label, actual.groupID)
		require.InDelta(t, want.todayCost, actual.todayCost, 1e-6, "%s group=%d todayCost", label, actual.groupID)
		require.InDelta(t, want.yesterdayCost, actual.yesterdayCost, 1e-6, "%s group=%d yesterdayCost", label, actual.groupID)
		require.Equal(t, want.tokens, actual.tokens, "%s group=%d tokens", label, actual.groupID)
	}

	summaries, err := repo.GetAllGroupUsageSummary(ctx, todayStart, since24h, since7d)
	require.NoError(t, err, label)
	require.Len(t, summaries, len(expected), label)
	for _, summary := range summaries {
		want := expected[summary.GroupID]
		require.Equal(t, want.tokens.today.inputTokens, summary.TodayInputTokens, "%s group=%d", label, summary.GroupID)
		require.Equal(t, want.tokens.today.cacheReadTokens, summary.TodayCacheReadTokens, "%s group=%d", label, summary.GroupID)
		require.Equal(t, want.tokens.last24h.inputTokens, summary.Last24hInputTokens, "%s group=%d", label, summary.GroupID)
		require.Equal(t, want.tokens.last24h.cacheCreationTokens, summary.Last24hCacheCreationTokens, "%s group=%d", label, summary.GroupID)
		require.Equal(t, want.tokens.last7d.inputTokens, summary.Last7dInputTokens, "%s group=%d", label, summary.GroupID)
		require.Equal(t, want.tokens.last7d.cacheReadTokens, summary.Last7dCacheReadTokens, "%s group=%d", label, summary.GroupID)
		require.Equal(t, want.tokens.total.inputTokens, summary.TotalInputTokens, "%s group=%d", label, summary.GroupID)
		require.Equal(t, want.tokens.total.cacheCreationTokens, summary.TotalCacheCreationTokens, "%s group=%d", label, summary.GroupID)
		require.InDelta(t, want.totalCost, summary.TotalCost, 1e-6, "%s group=%d", label, summary.GroupID)
	}

	cacheSummaries, err := repo.GetGroupCacheUsageSummary(ctx, since24h, since7d)
	require.NoError(t, err, label)
	require.Len(t, cacheSummaries, len(expected), label)
	for _, summary := range cacheSummaries {
		want := expected[summary.GroupID]
		require.Equal(t, want.tokens.last24h.inputTokens, summary.Last24h.InputTokens, "%s group=%d", label, summary.GroupID)
		require.Equal(t, want.tokens.last24h.cacheReadTokens, summary.Last24h.CacheReadTokens, "%s group=%d", label, summary.GroupID)
		require.Equal(t, want.tokens.last7d.inputTokens, summary.Last7d.InputTokens, "%s group=%d", label, summary.GroupID)
		require.Equal(t, want.tokens.last7d.cacheCreationTokens, summary.Last7d.CacheCreationTokens, "%s group=%d", label, summary.GroupID)
		require.Equal(t, want.tokens.total.cacheReadTokens, summary.Total.CacheReadTokens, "%s group=%d", label, summary.GroupID)
	}
}

type groupTokenScenario struct {
	name string
	tz   string
	// now 的本地时刻，决定窗口起点是否落在整点 / 半点 / 非整点。
	hour, minute, second int
	// year, month, day 默认 2026-08-14。
	year  int
	month time.Month
	day   int
	// syncDaysBefore > 0 表示用“更早的 todayStart”同步，制造落后的水位。
	syncDaysBefore int
	// mutate 在同步之后、对比之前运行。
	mutate func(t *testing.T, ctx context.Context, db *sql.DB, now time.Time, loc *time.Location)
	// check 在对比之后运行，用于断言水位 / 小时汇总的状态。
	check func(t *testing.T, ctx context.Context, db *sql.DB)
}

func runGroupTokenScenario(t *testing.T, sc groupTokenScenario) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	useGroupUsageRepositoryTestTimezone(t, sc.tz)
	loc, err := time.LoadLocation(sc.tz)
	require.NoError(t, err)
	year, month, day := sc.year, sc.month, sc.day
	if year == 0 {
		year, month, day = 2026, time.August, 14
	}
	now := time.Date(year, month, day, sc.hour, sc.minute, sc.second, 0, loc)
	todayStart := service.GroupUsageTodayStart(now)

	schema := createGroupUsageRollupTriggerTestSchema(t, ctx, false)
	db := openGroupUsageRollupSchemaDB(t, schema, sc.tz)
	execGroupUsageRollupSQL(t, ctx, db, `
		INSERT INTO groups (id) VALUES (10), (20), (30);
		INSERT INTO users (id) VALUES (1);
	`)
	seedGroupTokenRows(t, ctx, db, buildGroupTokenSeedRows(now, loc))

	repo := newDashboardAggregationRepositoryWithSQL(db)
	repo.clock = func() time.Time { return now }
	syncTarget := todayStart
	if sc.syncDaysBefore > 0 {
		syncTarget = service.GroupUsageDaysBefore(todayStart, sc.syncDaysBefore)
	}
	require.NoError(t, repo.SyncGroupUsageRollups(ctx, syncTarget))

	if sc.mutate != nil {
		sc.mutate(t, ctx, db, now, loc)
	}
	requireGroupUsageSummariesMatchRaw(t, ctx, db, now, sc.name)
	if sc.check != nil {
		sc.check(t, ctx, db)
	}
}

func TestGroupUsageTokenSummariesMatchRawUsageLogs(t *testing.T) {
	scenarios := []groupTokenScenario{
		// 不同时区 × 窗口起点位置（非整点 / 整点 / 半点）。
		{name: "shanghai off-hour", tz: "Asia/Shanghai", hour: 10, minute: 37, second: 21},
		{name: "shanghai on-hour", tz: "Asia/Shanghai", hour: 10},
		{name: "shanghai half-hour", tz: "Asia/Shanghai", hour: 10, minute: 30},
		{name: "shanghai just after midnight", tz: "Asia/Shanghai", hour: 0, minute: 0, second: 5},
		{name: "utc off-hour", tz: "UTC", hour: 15, minute: 12, second: 3},
		{name: "utc on-hour", tz: "UTC", hour: 15},
		{name: "kolkata half-hour offset", tz: "Asia/Kolkata", hour: 10, minute: 37, second: 21},
		{name: "kolkata on-hour", tz: "Asia/Kolkata", hour: 10},
		{name: "new-york off-hour", tz: "America/New_York", hour: 9, minute: 41, second: 7},
		// 跨夏令时回拨日：滚动 7 天窗口横跨 11 月 1 日的重复小时。
		{name: "new-york after dst fall-back", tz: "America/New_York", year: 2026, month: time.November, day: 3, hour: 9, minute: 41, second: 7},
		{name: "new-york after dst spring-forward", tz: "America/New_York", year: 2026, month: time.March, day: 12, hour: 9, minute: 41, second: 7},

		// 水位落后：只同步到 1 / 3 / 9 天前，尾段覆盖更长的区间。
		{name: "watermark lagging 1 day", tz: "Asia/Shanghai", hour: 10, minute: 37, second: 21, syncDaysBefore: 1},
		{name: "watermark lagging 3 days", tz: "Asia/Shanghai", hour: 10, minute: 37, second: 21, syncDaysBefore: 3},
		{name: "watermark lagging beyond hourly retention", tz: "Asia/Shanghai", hour: 10, minute: 37, second: 21, syncDaysBefore: 9},

		// 水位无效：时区不一致 / 水位在未来 / 状态行缺失，全部退回扫描 usage_logs。
		{
			name: "watermark invalid timezone", tz: "Asia/Shanghai", hour: 10, minute: 37, second: 21,
			mutate: func(t *testing.T, ctx context.Context, db *sql.DB, _ time.Time, _ *time.Location) {
				execGroupUsageRollupSQL(t, ctx, db, `UPDATE usage_group_rollup_state SET timezone_name = 'Mars/Base' WHERE id = 1`)
			},
		},
		{
			name: "watermark in the future", tz: "Asia/Shanghai", hour: 10, minute: 37, second: 21,
			mutate: func(t *testing.T, ctx context.Context, db *sql.DB, _ time.Time, _ *time.Location) {
				execGroupUsageRollupSQL(t, ctx, db, `UPDATE usage_group_rollup_state SET closed_before = DATE '2026-08-20' WHERE id = 1`)
			},
		},
		{
			name: "watermark row missing", tz: "Asia/Shanghai", hour: 10, minute: 37, second: 21,
			mutate: func(t *testing.T, ctx context.Context, db *sql.DB, _ time.Time, _ *time.Location) {
				execGroupUsageRollupSQL(t, ctx, db, `DELETE FROM usage_group_rollup_state`)
			},
		},
		{
			name: "never synced (fresh install)", tz: "Asia/Shanghai", hour: 10, minute: 37, second: 21,
			mutate: func(t *testing.T, ctx context.Context, db *sql.DB, _ time.Time, _ *time.Location) {
				execGroupUsageRollupSQL(t, ctx, db, `
					TRUNCATE usage_group_daily_rollups;
					TRUNCATE usage_group_hourly_token_rollups;
					UPDATE usage_group_rollup_state SET closed_before = DATE '1970-01-01' WHERE id = 1;
				`)
			},
		},

		// 回填未完成：迁移之后、首次重建之前，小时汇总为空 / 只有最近几小时。
		{
			name: "hourly rollups empty (backfill pending)", tz: "Asia/Shanghai", hour: 10, minute: 37, second: 21,
			mutate: func(t *testing.T, ctx context.Context, db *sql.DB, _ time.Time, _ *time.Location) {
				execGroupUsageRollupSQL(t, ctx, db, `TRUNCATE usage_group_hourly_token_rollups`)
			},
		},
		{
			name: "hourly rollups partially backfilled (only newest 2 days)", tz: "Asia/Shanghai", hour: 10, minute: 37, second: 21,
			mutate: func(t *testing.T, ctx context.Context, db *sql.DB, now time.Time, _ *time.Location) {
				_, err := db.ExecContext(ctx, `DELETE FROM usage_group_hourly_token_rollups WHERE bucket_start < $1`, now.Add(-2*24*time.Hour))
				require.NoError(t, err)
			},
		},

		// 同步之后的数据变化：迟到写入 / 删除 / 超出小时保留期的旧数据写入。
		{
			name: "late insert into yesterday after sync", tz: "Asia/Shanghai", hour: 10, minute: 37, second: 21,
			mutate: func(t *testing.T, ctx context.Context, db *sql.DB, now time.Time, _ *time.Location) {
				seedGroupTokenRows(t, ctx, db, []groupTokenSeedRow{
					{id: 9001, groupID: int64(10), cost: 3, input: 1000, cacheCrt: 200, cacheRead: 30, createdAt: now.Add(-30 * time.Hour)},
					{id: 9002, groupID: int64(30), cost: 4, input: 5000, cacheCrt: 600, cacheRead: 70, createdAt: now.Add(-2 * time.Hour)},
				})
			},
		},
		{
			name: "late insert older than hourly retention", tz: "Asia/Shanghai", hour: 10, minute: 37, second: 21,
			mutate: func(t *testing.T, ctx context.Context, db *sql.DB, now time.Time, _ *time.Location) {
				seedGroupTokenRows(t, ctx, db, []groupTokenSeedRow{
					{id: 9003, groupID: int64(20), cost: 5, input: 7000, cacheCrt: 800, cacheRead: 90, createdAt: now.Add(-9 * 24 * time.Hour)},
				})
			},
		},
		{
			name: "delete rows after sync", tz: "Asia/Shanghai", hour: 10, minute: 37, second: 21,
			mutate: func(t *testing.T, ctx context.Context, db *sql.DB, now time.Time, _ *time.Location) {
				_, err := db.ExecContext(ctx, `DELETE FROM usage_logs WHERE created_at >= $1 AND created_at < $2`, now.Add(-3*24*time.Hour), now.Add(-2*24*time.Hour))
				require.NoError(t, err)
				_, err = db.ExecContext(ctx, `DELETE FROM usage_logs WHERE id % 5 = 0`)
				require.NoError(t, err)
			},
		},
		{
			// 同步之后继续同步一次：增量重建只改写脏区间，结果仍然一致。
			name: "incremental resync after changes", tz: "Asia/Shanghai", hour: 10, minute: 37, second: 21, syncDaysBefore: 2,
			mutate: func(t *testing.T, ctx context.Context, db *sql.DB, now time.Time, _ *time.Location) {
				seedGroupTokenRows(t, ctx, db, []groupTokenSeedRow{
					{id: 9004, groupID: int64(10), cost: 6, input: 11000, cacheCrt: 1200, cacheRead: 130, createdAt: now.Add(-50 * time.Hour)},
				})
				repo := newDashboardAggregationRepositoryWithSQL(db)
				repo.clock = func() time.Time { return now }
				require.NoError(t, repo.SyncGroupUsageRollups(ctx, service.GroupUsageTodayStart(now)))
			},
		},

		// 保留期清理：CleanupUsageLogs 删除 5 天前的记录后，日桶 / 小时汇总 / 水位保持一致。
		{
			name: "after retention cleanup", tz: "Asia/Shanghai", hour: 10, minute: 37, second: 21,
			mutate: func(t *testing.T, ctx context.Context, db *sql.DB, now time.Time, loc *time.Location) {
				repo := newDashboardAggregationRepositoryWithSQL(db)
				repo.clock = func() time.Time { return now }
				localNow := now.In(loc)
				cutoff := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 12, 0, 0, 0, loc).AddDate(0, 0, -5)
				require.NoError(t, repo.CleanupUsageLogs(ctx, cutoff))
			},
		},
		{
			name: "after retention cleanup with 9 days kept", tz: "Asia/Shanghai", hour: 10, minute: 37, second: 21,
			mutate: func(t *testing.T, ctx context.Context, db *sql.DB, now time.Time, loc *time.Location) {
				repo := newDashboardAggregationRepositoryWithSQL(db)
				repo.clock = func() time.Time { return now }
				localNow := now.In(loc)
				cutoff := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 12, 0, 0, 0, loc).AddDate(0, 0, -9)
				require.NoError(t, repo.CleanupUsageLogs(ctx, cutoff))
			},
		},
	}

	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			runGroupTokenScenario(t, sc)
		})
	}
}

// 没有任何用量的分组与 NULL group_id 的记录：分组全 0，NULL 记录不计入任何分组。
func TestGroupUsageTokenSummariesGroupsWithoutUsage(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	useGroupUsageRepositoryTestTimezone(t, "Asia/Shanghai")
	schema := createGroupUsageRollupTriggerTestSchema(t, ctx, false)
	db := openGroupUsageRollupSchemaDB(t, schema, "Asia/Shanghai")
	loc, err := time.LoadLocation("Asia/Shanghai")
	require.NoError(t, err)
	now := time.Date(2026, 8, 14, 10, 37, 21, 0, loc)

	execGroupUsageRollupSQL(t, ctx, db, `
		INSERT INTO groups (id) VALUES (10), (20);
		INSERT INTO users (id) VALUES (1);
	`)
	seedGroupTokenRows(t, ctx, db, []groupTokenSeedRow{
		{id: 1, groupID: nil, cost: 9, input: 900, cacheCrt: 90, cacheRead: 9, createdAt: now.Add(-time.Hour)},
		{id: 2, groupID: nil, cost: 9, input: 900, cacheCrt: 90, cacheRead: 9, createdAt: now.Add(-3 * 24 * time.Hour)},
		{id: 3, groupID: int64(10), cost: 1, input: 10, cacheCrt: 20, cacheRead: 30, createdAt: now.Add(-2 * time.Hour)},
	})
	repo := newDashboardAggregationRepositoryWithSQL(db)
	repo.clock = func() time.Time { return now }
	require.NoError(t, repo.SyncGroupUsageRollups(ctx, service.GroupUsageTodayStart(now)))

	requireGroupUsageSummariesMatchRaw(t, ctx, db, now, "groups without usage")

	summaries, err := newUsageLogRepositoryWithSQL(nil, db).GetAllGroupUsageSummary(
		ctx, service.GroupUsageTodayStart(now), now.Add(-24*time.Hour), now.Add(-7*24*time.Hour))
	require.NoError(t, err)
	byGroup := make(map[int64]int64)
	for _, summary := range summaries {
		byGroup[summary.GroupID] = summary.Last24hInputTokens
	}
	require.Equal(t, map[int64]int64{10: 10, 20: 0}, byGroup)
}

// 小时汇总只保留 8 天，并且逐小时与 usage_logs 明细一致。
func TestGroupUsageHourlyTokenRollupsRetentionAndContent(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	for _, tz := range []string{"Asia/Shanghai", "Asia/Kolkata", "UTC"} {
		t.Run(tz, func(t *testing.T) {
			useGroupUsageRepositoryTestTimezone(t, tz)
			schema := createGroupUsageRollupTriggerTestSchema(t, ctx, false)
			db := openGroupUsageRollupSchemaDB(t, schema, tz)
			loc, err := time.LoadLocation(tz)
			require.NoError(t, err)
			now := time.Date(2026, 8, 14, 10, 37, 21, 0, loc)
			todayStart := service.GroupUsageTodayStart(now)

			execGroupUsageRollupSQL(t, ctx, db, `
				INSERT INTO groups (id) VALUES (10), (20);
				INSERT INTO users (id) VALUES (1);
			`)
			seedGroupTokenRows(t, ctx, db, buildGroupTokenSeedRows(now, loc))
			repo := newDashboardAggregationRepositoryWithSQL(db)
			repo.clock = func() time.Time { return now }
			require.NoError(t, repo.SyncGroupUsageRollups(ctx, todayStart))

			floor := service.GroupUsageDaysBefore(todayStart, groupUsageHourlyTokenRetentionDays)
			var minBucket, maxBucket time.Time
			require.NoError(t, db.QueryRowContext(ctx, `
				SELECT MIN(bucket_start), MAX(bucket_start) FROM usage_group_hourly_token_rollups
			`).Scan(&minBucket, &maxBucket))
			require.False(t, minBucket.Before(floor), "min bucket %s before floor %s", minBucket, floor)
			require.True(t, maxBucket.Before(todayStart), "max bucket %s should be before todayStart %s", maxBucket, todayStart)

			// 逐小时与 usage_logs 明细一致（只比较 [floor, todayStart)）。
			expected := collectGroupUsageHourlyTokens(t, ctx, db, `
				SELECT date_trunc('hour', created_at, $3::text)::text, group_id,
					SUM(input_tokens)::bigint, SUM(cache_creation_tokens)::bigint, SUM(cache_read_tokens)::bigint
				FROM usage_logs
				WHERE group_id IS NOT NULL AND created_at >= $1 AND created_at < $2
				GROUP BY 1, 2
			`, floor, todayStart, tz)
			actual := collectGroupUsageHourlyTokens(t, ctx, db, `
				SELECT bucket_start::text, group_id, input_tokens, cache_creation_tokens, cache_read_tokens
				FROM usage_group_hourly_token_rollups
				WHERE bucket_start >= $1 AND bucket_start < $2
			`, floor, todayStart)
			require.Equal(t, expected, actual)

			// 再次同步（无变化）后幂等，且不留下早于下界的小时桶。
			require.NoError(t, repo.SyncGroupUsageRollups(ctx, todayStart))
			var stale int
			require.NoError(t, db.QueryRowContext(ctx,
				`SELECT COUNT(*) FROM usage_group_hourly_token_rollups WHERE bucket_start < $1`, floor).Scan(&stale))
			require.Zero(t, stale)

			// 目标日推进一天：最老一天的小时桶被清理。
			nextToday := todayStart.AddDate(0, 0, 1)
			nextFloor := service.GroupUsageDaysBefore(service.GroupUsageTodayStart(nextToday), groupUsageHourlyTokenRetentionDays)
			require.NoError(t, repo.SyncGroupUsageRollups(ctx, service.GroupUsageTodayStart(nextToday)))
			require.NoError(t, db.QueryRowContext(ctx,
				`SELECT COUNT(*) FROM usage_group_hourly_token_rollups WHERE bucket_start < $1`, nextFloor).Scan(&stale))
			require.Zero(t, stale)
		})
	}
}

func collectGroupUsageHourlyTokens(t *testing.T, ctx context.Context, db *sql.DB, query string, args ...any) map[string][3]int64 {
	t.Helper()
	rows, err := db.QueryContext(ctx, query, args...)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	result := make(map[string][3]int64)
	for rows.Next() {
		var bucket string
		var groupID int64
		var tokens [3]int64
		require.NoError(t, rows.Scan(&bucket, &groupID, &tokens[0], &tokens[1], &tokens[2]))
		result[fmt.Sprintf("%s/%d", bucket, groupID)] = tokens
	}
	require.NoError(t, rows.Err())
	return result
}

// recordingGroupUsageExecutor 记录汇总主查询及其参数，供 EXPLAIN 使用。
type recordingGroupUsageExecutor struct {
	sqlExecutor
	mu    sync.Mutex
	query string
	args  []any
}

func (r *recordingGroupUsageExecutor) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	if strings.Contains(query, "usage_group_hourly_token_rollups") && strings.Contains(query, "WITH historical") {
		r.mu.Lock()
		r.query, r.args = query, append([]any(nil), args...)
		r.mu.Unlock()
	}
	return r.sqlExecutor.QueryContext(ctx, query, args...)
}

func collectSeqScanRelations(node any, out *[]string) {
	switch v := node.(type) {
	case map[string]any:
		if nodeType, _ := v["Node Type"].(string); nodeType == "Seq Scan" {
			relation, _ := v["Relation Name"].(string)
			*out = append(*out, relation)
		}
		for _, child := range v {
			collectSeqScanRelations(child, out)
		}
	case []any:
		for _, child := range v {
			collectSeqScanRelations(child, out)
		}
	}
}

// 汇总主查询不得对 usage_logs 做全表扫描：所有 created_at 下界都以参数形式给出，必须能用 created_at 索引。
// 测试表很小，planner 默认会选 Seq Scan，因此关闭 enable_seqscan 来验证“存在可用的索引路径”。
func TestGroupUsageSummaryQueryDoesNotSeqScanUsageLogs(t *testing.T) {
	for _, tz := range []string{"Asia/Shanghai", "UTC"} {
		for _, lagging := range []int{0, 2} {
			t.Run(fmt.Sprintf("%s lagging=%d", tz, lagging), func(t *testing.T) {
				ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
				defer cancel()
				useGroupUsageRepositoryTestTimezone(t, tz)
				schema := createGroupUsageRollupTriggerTestSchema(t, ctx, false)
				db := openGroupUsageRollupSchemaDB(t, schema, tz)
				loc, err := time.LoadLocation(tz)
				require.NoError(t, err)
				now := time.Date(2026, 8, 14, 10, 37, 21, 0, loc)
				todayStart := service.GroupUsageTodayStart(now)

				execGroupUsageRollupSQL(t, ctx, db, `
					INSERT INTO groups (id) VALUES (10), (20), (30);
					INSERT INTO users (id) VALUES (1);
					CREATE INDEX idx_usage_logs_created_at ON usage_logs (created_at);
				`)
				seedGroupTokenRows(t, ctx, db, buildGroupTokenSeedRows(now, loc))
				syncRepo := newDashboardAggregationRepositoryWithSQL(db)
				syncRepo.clock = func() time.Time { return now }
				require.NoError(t, syncRepo.SyncGroupUsageRollups(ctx, service.GroupUsageDaysBefore(todayStart, lagging)))
				execGroupUsageRollupSQL(t, ctx, db, `ANALYZE`)

				recorder := &recordingGroupUsageExecutor{sqlExecutor: db}
				repo := newUsageLogRepositoryWithSQL(nil, recorder)
				_, err = repo.queryGroupUsageSummaries(ctx, todayStart, now.Add(-24*time.Hour), now.Add(-7*24*time.Hour))
				require.NoError(t, err)
				require.NotEmpty(t, recorder.query, "未捕获到汇总主查询")

				tx, err := db.BeginTx(ctx, nil)
				require.NoError(t, err)
				defer func() { _ = tx.Rollback() }()
				_, err = tx.ExecContext(ctx, `SET LOCAL enable_seqscan = off`)
				require.NoError(t, err)
				var planJSON []byte
				require.NoError(t, tx.QueryRowContext(ctx, "EXPLAIN (FORMAT JSON) "+recorder.query, recorder.args...).Scan(&planJSON))

				var plan []map[string]any
				require.NoError(t, json.Unmarshal(planJSON, &plan))
				var seqScans []string
				collectSeqScanRelations(plan, &seqScans)
				require.NotContains(t, seqScans, "usage_logs", "plan: %s", string(planJSON))
			})
		}
	}
}
