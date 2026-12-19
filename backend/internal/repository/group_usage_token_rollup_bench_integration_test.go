//go:build integration

package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

// groupCacheUsageOldSQL 是改造前 GetGroupCacheUsageSummary 的查询：每次都扫描 usage_logs 全表。
// 保留在这里作为耗时对照基准。
const groupCacheUsageOldSQL = `
	SELECT
		g.id AS group_id,
		COALESCE(SUM(CASE WHEN ul.created_at >= $1 THEN ul.input_tokens ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN ul.created_at >= $1 THEN ul.cache_creation_tokens ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN ul.created_at >= $1 THEN ul.cache_read_tokens ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN ul.created_at >= $2 THEN ul.input_tokens ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN ul.created_at >= $2 THEN ul.cache_creation_tokens ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN ul.created_at >= $2 THEN ul.cache_read_tokens ELSE 0 END), 0),
		COALESCE(SUM(ul.input_tokens), 0),
		COALESCE(SUM(ul.cache_creation_tokens), 0),
		COALESCE(SUM(ul.cache_read_tokens), 0)
	FROM groups g
	LEFT JOIN usage_logs ul ON ul.group_id = g.id
	GROUP BY g.id
	ORDER BY g.id
`

func medianDuration(samples []time.Duration) time.Duration {
	sorted := append([]time.Duration(nil), samples...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	return sorted[len(sorted)/2]
}

// explainBufferTotals 返回 EXPLAIN (ANALYZE, BUFFERS) 的执行时间与共享缓冲区命中 / 读取块数。
func explainBufferTotals(t *testing.T, ctx context.Context, db *sql.DB, query string, args ...any) (execMs float64, hit, read int64) {
	t.Helper()
	var raw []byte
	require.NoError(t, db.QueryRowContext(ctx, "EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) "+query, args...).Scan(&raw))
	var plan []map[string]any
	require.NoError(t, json.Unmarshal(raw, &plan))
	root := plan[0]
	execMs, _ = root["Execution Time"].(float64)
	if top, ok := root["Plan"].(map[string]any); ok {
		if v, ok := top["Shared Hit Blocks"].(float64); ok {
			hit = int64(v)
		}
		if v, ok := top["Shared Read Blocks"].(float64); ok {
			read = int64(v)
		}
	}
	return execMs, hit, read
}

// 近生产数据量的新旧查询耗时对比（默认跳过）。
//
//	SUB2API_BENCH_USAGE_ROWS=2000000 go test -tags integration ./internal/repository/ -run TestBenchGroupUsageTokenSummary -v -timeout 30m
//
// 造数时关闭 usage_logs 的用户触发器（只为加速造数），随后用真实的同步流程回填汇总表。
func TestBenchGroupUsageTokenSummary(t *testing.T) {
	rowsEnv := os.Getenv("SUB2API_BENCH_USAGE_ROWS")
	if rowsEnv == "" {
		t.Skip("设置 SUB2API_BENCH_USAGE_ROWS（如 2000000）后运行")
	}
	totalRows, err := strconv.Atoi(rowsEnv)
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	useGroupUsageRepositoryTestTimezone(t, "Asia/Shanghai")
	schema := createGroupUsageRollupTriggerTestSchema(t, ctx, false)
	db := openGroupUsageRollupSchemaDB(t, schema, "Asia/Shanghai")
	loc, err := time.LoadLocation("Asia/Shanghai")
	require.NoError(t, err)
	now := time.Now().In(loc)
	todayStart := service.GroupUsageTodayStart(now)

	// usage_logs 真实表有几十列；加一列填充让行宽更接近生产，避免低估全表扫描的代价。
	execGroupUsageRollupSQL(t, ctx, db, `
		ALTER TABLE usage_logs ADD COLUMN pad TEXT;
		CREATE INDEX idx_usage_logs_created_at ON usage_logs (created_at);
		INSERT INTO users (id) VALUES (1);
		INSERT INTO groups (id) SELECT g FROM generate_series(1, 40) g;
		ALTER TABLE usage_logs DISABLE TRIGGER USER;
	`)
	loadStart := time.Now()
	_, err = db.ExecContext(ctx, `
		INSERT INTO usage_logs (id, user_id, group_id, actual_cost, input_tokens, cache_creation_tokens, cache_read_tokens, created_at, pad)
		SELECT
			g,
			1,
			CASE WHEN g % 50 = 0 THEN NULL ELSE 1 + (g::bigint * 7919) % 40 END,
			(g % 1000) / 1000.0,
			100 + g % 5000,
			g % 700,
			g % 3000,
			$1::timestamptz - (g::double precision / $2::int * interval '30 days'),
			repeat('x', 300)
		FROM generate_series(1, $2::int) g
	`, now, totalRows)
	require.NoError(t, err)
	execGroupUsageRollupSQL(t, ctx, db, `ALTER TABLE usage_logs ENABLE TRIGGER USER; ANALYZE usage_logs`)
	t.Logf("造数 %d 行耗时 %s", totalRows, time.Since(loadStart).Round(time.Millisecond))

	// 首次回填（一次性成本）。
	syncRepo := newDashboardAggregationRepositoryWithSQL(db)
	syncRepo.clock = func() time.Time { return now }
	syncStart := time.Now()
	require.NoError(t, syncRepo.SyncGroupUsageRollups(ctx, todayStart))
	t.Logf("首次全量回填耗时 %s", time.Since(syncStart).Round(time.Millisecond))
	execGroupUsageRollupSQL(t, ctx, db, `ANALYZE`)

	since24h := now.Add(-24 * time.Hour)
	since7d := now.Add(-7 * 24 * time.Hour)
	repo := newUsageLogRepositoryWithSQL(nil, db)

	const runs = 5
	var oldSamples, newSamples []time.Duration
	for range runs {
		start := time.Now()
		rows, err := db.QueryContext(ctx, groupCacheUsageOldSQL, since24h, since7d)
		require.NoError(t, err)
		for rows.Next() {
		}
		require.NoError(t, rows.Err())
		require.NoError(t, rows.Close())
		oldSamples = append(oldSamples, time.Since(start))

		start = time.Now()
		_, err = repo.GetGroupCacheUsageSummary(ctx, since24h, since7d)
		require.NoError(t, err)
		newSamples = append(newSamples, time.Since(start))
	}
	oldMedian, newMedian := medianDuration(oldSamples), medianDuration(newSamples)
	t.Logf("GetGroupCacheUsageSummary 中位耗时：旧 %s / 新 %s（%.1fx）", oldMedian.Round(time.Microsecond), newMedian.Round(time.Microsecond),
		float64(oldMedian)/float64(newMedian))

	// 两者结果一致。
	expected := referenceGroupUsageSummaries(t, ctx, db, todayStart, since24h, since7d)
	actual, err := repo.GetGroupCacheUsageSummary(ctx, since24h, since7d)
	require.NoError(t, err)
	require.Len(t, actual, len(expected))
	for _, row := range actual {
		want := expected[row.GroupID]
		require.Equal(t, want.tokens.last24h.inputTokens, row.Last24h.InputTokens)
		require.Equal(t, want.tokens.last7d.cacheReadTokens, row.Last7d.CacheReadTokens)
		require.Equal(t, want.tokens.total.cacheCreationTokens, row.Total.CacheCreationTokens)
	}

	// 缓冲区读取量：新查询只应碰最近一天的 usage_logs。
	_, oldHit, oldRead := explainBufferTotals(t, ctx, db, groupCacheUsageOldSQL, since24h, since7d)
	t.Logf("旧查询 buffers: shared hit=%d read=%d", oldHit, oldRead)

	// 主查询的参数由仓储生成；这里用记录器取出同一条 SQL 再做 EXPLAIN ANALYZE。
	recorder := &recordingGroupUsageExecutor{sqlExecutor: db}
	recRepo := newUsageLogRepositoryWithSQL(nil, recorder)
	_, err = recRepo.queryGroupUsageSummaries(ctx, todayStart, since24h, since7d)
	require.NoError(t, err)
	newMs, newHit, newRead := explainBufferTotals(t, ctx, db, recorder.query, recorder.args...)
	t.Logf("新查询 EXPLAIN ANALYZE: %.1f ms, buffers: shared hit=%d read=%d", newMs, newHit, newRead)
	require.Less(t, newHit+newRead, oldHit+oldRead, "新查询读取的缓冲区块数应明显少于旧查询")
}
