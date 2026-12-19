//go:build integration

package repository

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// activityIngestedMarkerIDs 返回当前所有标记的 usage_log_id（升序）。
func activityIngestedMarkerIDs(t *testing.T, ctx context.Context, db *sql.DB) []int64 {
	t.Helper()
	rows, err := db.QueryContext(ctx, `SELECT usage_log_id FROM activity_usage_ingested ORDER BY usage_log_id`)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var ids []int64
	for rows.Next() {
		var id int64
		require.NoError(t, rows.Scan(&id))
		ids = append(ids, id)
	}
	require.NoError(t, rows.Err())
	return ids
}

// activityPendingUsageLogIDs 复现 activitystore 入账查询的判定：usage_logs 中尚未标记的记录。
func activityPendingUsageLogIDs(t *testing.T, ctx context.Context, db *sql.DB) []int64 {
	t.Helper()
	rows, err := db.QueryContext(ctx, `
		SELECT u.id FROM usage_logs u
		WHERE NOT EXISTS (SELECT 1 FROM activity_usage_ingested i WHERE i.usage_log_id = u.id)
		ORDER BY u.id
	`)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var ids []int64
	for rows.Next() {
		var id int64
		require.NoError(t, rows.Scan(&id))
		ids = append(ids, id)
	}
	require.NoError(t, rows.Err())
	return ids
}

// 保留期清理后：过期记录的标记被删除，保留期内记录的标记全部还在，
// 因此活动入账不会把保留期内已处理的记录当成新记录重复处理。
func TestCleanupUsageLogsRemovesOrphanActivityIngestedMarkers(t *testing.T) {
	for _, partitioned := range []bool{false, true} {
		name := "plain"
		if partitioned {
			name = "partitioned"
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			useGroupUsageRepositoryTestTimezone(t, "Asia/Shanghai")
			schema := createGroupUsageRollupTriggerTestSchema(t, ctx, partitioned)
			db := openGroupUsageRollupSchemaDB(t, schema, "Asia/Shanghai")
			shanghai, err := time.LoadLocation("Asia/Shanghai")
			require.NoError(t, err)
			now := time.Date(2026, 8, 14, 10, 0, 0, 0, shanghai)

			execGroupUsageRollupSQL(t, ctx, db, `
				INSERT INTO groups (id) VALUES (10);
				INSERT INTO users (id) VALUES (1);
				INSERT INTO usage_logs (id, user_id, group_id, actual_cost, created_at) VALUES
					(1, 1, 10, 1, TIMESTAMPTZ '2026-08-01 10:00:00+08'),
					(2, 1, 10, 1, TIMESTAMPTZ '2026-08-02 10:00:00+08'),
					(3, 1, 10, 1, TIMESTAMPTZ '2026-08-03 10:00:00+08'),
					(6, 1, 10, 1, TIMESTAMPTZ '2026-08-12 10:00:00+08'),
					(7, 1, 10, 1, TIMESTAMPTZ '2026-08-13 10:00:00+08'),
					(8, 1, 10, 1, TIMESTAMPTZ '2026-08-14 09:00:00+08');
				-- 已处理的标记：1-3 属于将被清理的记录；4-5 对应早已不存在的记录；6-8 在保留期内；
				-- 12 是尚未写入 usage_logs 的更大 id（不应被动到）。
				INSERT INTO activity_usage_ingested (usage_log_id) VALUES (1), (2), (3), (4), (5), (6), (7), (8), (12);
			`)
			require.Empty(t, activityPendingUsageLogIDs(t, ctx, db))

			repo := newDashboardAggregationRepositoryWithSQL(db)
			repo.clock = func() time.Time { return now }
			cutoff := time.Date(2026, 8, 10, 12, 0, 0, 0, shanghai)
			require.NoError(t, repo.CleanupUsageLogs(ctx, cutoff))

			// 记录 1-3 已被删除，保留期内的 6-8 仍在。
			var remaining []int64
			rows, err := db.QueryContext(ctx, `SELECT id FROM usage_logs ORDER BY id`)
			require.NoError(t, err)
			for rows.Next() {
				var id int64
				require.NoError(t, rows.Scan(&id))
				remaining = append(remaining, id)
			}
			require.NoError(t, rows.Err())
			require.NoError(t, rows.Close())
			require.Equal(t, []int64{6, 7, 8}, remaining)

			// 小于当前最小 id（6）的标记被清理；保留期内的标记与更大 id 的标记全部保留。
			require.Equal(t, []int64{6, 7, 8, 12}, activityIngestedMarkerIDs(t, ctx, db))
			// 保留期内的记录仍然被视为“已处理”，不会被重复入账。
			require.Empty(t, activityPendingUsageLogIDs(t, ctx, db))

			// 重复清理幂等。
			require.NoError(t, repo.CleanupUsageLogs(ctx, cutoff))
			require.Equal(t, []int64{6, 7, 8, 12}, activityIngestedMarkerIDs(t, ctx, db))
		})
	}
}

// usage_logs 为空时无法判断边界，不删除任何标记。
func TestCleanupActivityUsageIngestedKeepsMarkersWhenUsageLogsEmpty(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	useGroupUsageRepositoryTestTimezone(t, "Asia/Shanghai")
	schema := createGroupUsageRollupTriggerTestSchema(t, ctx, false)
	db := openGroupUsageRollupSchemaDB(t, schema, "Asia/Shanghai")

	execGroupUsageRollupSQL(t, ctx, db, `INSERT INTO activity_usage_ingested (usage_log_id) VALUES (1), (2), (3)`)
	repo := newDashboardAggregationRepositoryWithSQL(db)
	require.NoError(t, repo.cleanupActivityUsageIngested(ctx))
	require.Equal(t, []int64{1, 2, 3}, activityIngestedMarkerIDs(t, ctx, db))
}

// 标记量超过单批上限时分批删完，且边界两侧的标记不受影响；负数 id 不会被动到。
func TestCleanupActivityUsageIngestedDeletesAllOrphansInBatches(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	useGroupUsageRepositoryTestTimezone(t, "Asia/Shanghai")
	schema := createGroupUsageRollupTriggerTestSchema(t, ctx, false)
	db := openGroupUsageRollupSchemaDB(t, schema, "Asia/Shanghai")

	const orphanCount = activityUsageIngestedCleanupBatchSize*2 + 123
	execGroupUsageRollupSQL(t, ctx, db, `
		INSERT INTO groups (id) VALUES (10);
		INSERT INTO users (id) VALUES (1);
		INSERT INTO usage_logs (id, user_id, group_id, actual_cost, created_at) VALUES
			(100000, 1, 10, 1, NOW()), (100001, 1, 10, 1, NOW());
		INSERT INTO activity_usage_ingested (usage_log_id) VALUES (-5), (100000), (100001), (100002);
	`)
	_, err := db.ExecContext(ctx,
		`INSERT INTO activity_usage_ingested (usage_log_id) SELECT g FROM generate_series(1, $1::int) AS g`, orphanCount)
	require.NoError(t, err)

	repo := newDashboardAggregationRepositoryWithSQL(db)
	require.NoError(t, repo.cleanupActivityUsageIngested(ctx))
	require.Equal(t, []int64{-5, 100000, 100001, 100002}, activityIngestedMarkerIDs(t, ctx, db))
}
