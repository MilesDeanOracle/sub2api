//go:build unit

package repository

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
	"golang.org/x/sync/singleflight"
)

var groupUsageSummaryColumns = []string{
	"group_id", "total_cost", "today_cost", "yesterday_cost",
	"total_input_tokens", "total_cache_creation_tokens", "total_cache_read_tokens",
	"today_input_tokens", "today_cache_creation_tokens", "today_cache_read_tokens",
	"last_24h_input_tokens", "last_24h_cache_creation_tokens", "last_24h_cache_read_tokens",
	"last_7d_input_tokens", "last_7d_cache_creation_tokens", "last_7d_cache_read_tokens",
}

const (
	groupSnapshotQuery = `(?s)COUNT\(\*\).*MAX\(expired_before\).*usage_group_hourly_token_rollups.*FROM usage_group_rollup_state.*WHERE id = 1`
	groupSummaryQuery  = `(?s)usage_group_daily_rollups.*FROM usage_logs ul\s+WHERE ul\.created_at >= \$7.*usage_group_hourly_token_rollups.*FROM usage_logs hd`
)

func groupSnapshotRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"count", "closed_before", "retained_from", "timezone_name", "expired_before", "hourly_min"})
}

func TestUsageLogRepositoryGetAllGroupUsageSummaryUsesRollupTail(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := newUsageLogRepositoryWithSQL(nil, db)
	useGroupUsageRepositoryTestTimezone(t, "America/New_York")
	todayStart := time.Date(2026, 3, 9, 4, 0, 0, 0, time.UTC)
	yesterdayStart := time.Date(2026, 3, 8, 5, 0, 0, 0, time.UTC)
	since24h := time.Date(2026, 3, 8, 4, 0, 0, 0, time.UTC)
	since7d := time.Date(2026, 3, 2, 4, 0, 0, 0, time.UTC)
	epoch := time.Unix(0, 0).UTC()

	// 水位有效：closed_before = 2026-03-07（≤ today），时区与配置一致，小时汇总最早到 02-24。
	mock.ExpectQuery(groupSnapshotQuery).
		WillReturnRows(groupSnapshotRows().
			AddRow(1, "2026-03-07", time.Date(2026, 2, 1, 5, 0, 0, 0, time.UTC), "America/New_York", time.Unix(0, 0).UTC(),
				time.Date(2026, 2, 24, 5, 0, 0, 0, time.UTC)))

	// 尾段起点必须以参数形式进 WHERE —— 这正是把 usage_logs 全表扫换回
	// idx_usage_logs_created_at 索引扫的那一步；费用和 token 共用同一次尾段扫描。
	tailStart := time.Date(2026, 3, 7, 5, 0, 0, 0, time.UTC) // closed_before 在配置时区的零点
	mock.ExpectQuery(groupSummaryQuery).
		WithArgs(
			todayStart,
			yesterdayStart,
			"2026-03-08", // yesterdayDate
			true,         // 水位有效
			"2026-02-01", // retained_from 在配置时区内的日期
			"2026-03-07", // closed_before
			tailStart,
			since24h,
			since7d,
			// 24h 窗口起点已在尾段内：小时汇总与头部都是空区间。
			epoch, epoch,
			// 7d 窗口起点正好在整点上：头部为空，小时汇总读 [since7d, 尾段起点)。
			since7d, tailStart,
			epoch, epoch,
			since7d, since7d,
		).
		WillReturnRows(sqlmock.NewRows(groupUsageSummaryColumns).AddRow(
			int64(7), 12.5, 1.25, 2.5,
			int64(1000), int64(200), int64(800),
			int64(100), int64(20), int64(80),
			int64(400), int64(80), int64(320),
			int64(900), int64(180), int64(720),
		))

	result, err := repo.GetAllGroupUsageSummary(context.Background(), todayStart, since24h, since7d)
	require.NoError(t, err)
	require.Len(t, result, 1)
	require.Equal(t, int64(7), result[0].GroupID)
	require.InDelta(t, 12.5, result[0].TotalCost, 0.0000001)
	require.InDelta(t, 1.25, result[0].TodayCost, 0.0000001)
	require.InDelta(t, 2.5, result[0].YesterdayCost, 0.0000001)
	require.Equal(t, int64(1000), result[0].TotalInputTokens)
	require.Equal(t, int64(200), result[0].TotalCacheCreationTokens)
	require.Equal(t, int64(800), result[0].TotalCacheReadTokens)
	require.InDelta(t, 800.0/2000.0*100, result[0].TotalCacheHitRate, 0.0000001)
	require.Equal(t, int64(100), result[0].TodayInputTokens)
	require.Equal(t, int64(80), result[0].TodayCacheReadTokens)
	require.Equal(t, int64(400), result[0].Last24hInputTokens)
	require.Equal(t, int64(80), result[0].Last24hCacheCreationTokens)
	require.Equal(t, int64(320), result[0].Last24hCacheReadTokens)
	require.Equal(t, int64(900), result[0].Last7dInputTokens)
	require.Equal(t, int64(720), result[0].Last7dCacheReadTokens)
	require.NoError(t, mock.ExpectationsWereMet())
}

// 窗口起点不在整点上时，头部只读 [起点, 向上取整的整点)，中间走小时汇总。
func TestUsageLogRepositoryGetAllGroupUsageSummaryReadsPartialHourFromUsageLogs(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := newUsageLogRepositoryWithSQL(nil, db)
	useGroupUsageRepositoryTestTimezone(t, "America/New_York")
	todayStart := time.Date(2026, 3, 9, 4, 0, 0, 0, time.UTC)
	yesterdayStart := time.Date(2026, 3, 8, 5, 0, 0, 0, time.UTC)
	since24h := time.Date(2026, 3, 8, 4, 17, 30, 0, time.UTC)
	since7d := time.Date(2026, 3, 2, 4, 45, 0, 0, time.UTC)
	tailStart := time.Date(2026, 3, 9, 4, 0, 0, 0, time.UTC) // 水位等于今日

	mock.ExpectQuery(groupSnapshotQuery).
		WillReturnRows(groupSnapshotRows().
			AddRow(1, "2026-03-09", time.Date(2026, 2, 1, 5, 0, 0, 0, time.UTC), "America/New_York", time.Unix(0, 0).UTC(),
				time.Date(2026, 3, 1, 5, 0, 0, 0, time.UTC)))
	mock.ExpectQuery(groupSummaryQuery).
		WithArgs(
			todayStart, yesterdayStart, "2026-03-08", true, "2026-02-01", "2026-03-09", tailStart,
			since24h, since7d,
			time.Date(2026, 3, 8, 5, 0, 0, 0, time.UTC), tailStart, // 24h：小时汇总 [05:00, 今日零点)
			time.Date(2026, 3, 2, 5, 0, 0, 0, time.UTC), tailStart, // 7d：小时汇总 [05:00, 今日零点)
			since24h, time.Date(2026, 3, 8, 5, 0, 0, 0, time.UTC), // 24h 头部 [04:17:30, 05:00)
			since7d, time.Date(2026, 3, 2, 5, 0, 0, 0, time.UTC), // 7d 头部 [04:45, 05:00)
		).
		WillReturnRows(sqlmock.NewRows(groupUsageSummaryColumns))

	result, err := repo.GetAllGroupUsageSummary(context.Background(), todayStart, since24h, since7d)
	require.NoError(t, err)
	require.Empty(t, result)
	require.NoError(t, mock.ExpectationsWereMet())
}

// 小时汇总覆盖不到窗口起点（回填未完成、窗口超过 8 天保留期）时，该窗口整段退回 usage_logs。
func TestUsageLogRepositoryGetAllGroupUsageSummaryFallsBackWhenHourlyRollupsDoNotCoverWindow(t *testing.T) {
	cases := []struct {
		name      string
		hourlyMin any
	}{
		{name: "小时汇总为空", hourlyMin: nil},
		{name: "小时汇总最早整点晚于窗口起点", hourlyMin: time.Date(2026, 3, 5, 5, 0, 0, 0, time.UTC)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := newSQLMock(t)
			repo := newUsageLogRepositoryWithSQL(nil, db)
			useGroupUsageRepositoryTestTimezone(t, "America/New_York")
			todayStart := time.Date(2026, 3, 9, 4, 0, 0, 0, time.UTC)
			yesterdayStart := time.Date(2026, 3, 8, 5, 0, 0, 0, time.UTC)
			since24h := time.Date(2026, 3, 8, 4, 0, 0, 0, time.UTC)
			since7d := time.Date(2026, 3, 2, 4, 0, 0, 0, time.UTC)
			tailStart := time.Date(2026, 3, 7, 5, 0, 0, 0, time.UTC)
			epoch := time.Unix(0, 0).UTC()

			mock.ExpectQuery(groupSnapshotQuery).
				WillReturnRows(groupSnapshotRows().
					AddRow(1, "2026-03-07", time.Date(2026, 2, 1, 5, 0, 0, 0, time.UTC), "America/New_York", time.Unix(0, 0).UTC(), tc.hourlyMin))
			mock.ExpectQuery(groupSummaryQuery).
				WithArgs(
					todayStart, yesterdayStart, "2026-03-08", true, "2026-02-01", "2026-03-07", tailStart,
					since24h, since7d,
					epoch, epoch, // 24h 小时汇总：空
					epoch, epoch, // 7d 小时汇总：空
					epoch, epoch, // 24h 头部：窗口起点在尾段内
					since7d, tailStart, // 7d 整段查 usage_logs
				).
				WillReturnRows(sqlmock.NewRows(groupUsageSummaryColumns))

			_, err := repo.GetAllGroupUsageSummary(context.Background(), todayStart, since24h, since7d)
			require.NoError(t, err)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// 水位无效（时区变了 / 水位在未来 / 行缺失）时必须退化成"从 epoch 起全量重算"，
// 与改动前 SQL 里 CASE WHEN valid 的 ELSE 分支逐字对应：
// 历史日桶整段不参与，小时汇总不参与，尾段起点回到 1970-01-01。
func TestUsageLogRepositoryGetAllGroupUsageSummaryFallsBackWhenWatermarkInvalid(t *testing.T) {
	epoch := time.Unix(0, 0).UTC()
	todayStart := time.Date(2026, 3, 9, 4, 0, 0, 0, time.UTC)
	yesterdayStart := time.Date(2026, 3, 8, 5, 0, 0, 0, time.UTC)
	hourlyMin := time.Date(2026, 3, 1, 5, 0, 0, 0, time.UTC)

	cases := []struct {
		name string
		rows *sqlmock.Rows
	}{
		{
			name: "水位行缺失",
			rows: groupSnapshotRows().AddRow(0, nil, nil, nil, nil, hourlyMin),
		},
		{
			name: "时区与当前配置不一致",
			rows: groupSnapshotRows().
				AddRow(1, "2026-03-07", time.Date(2026, 2, 1, 5, 0, 0, 0, time.UTC), "Asia/Shanghai", time.Unix(0, 0).UTC(), hourlyMin),
		},
		{
			name: "水位位于未来",
			rows: groupSnapshotRows().
				AddRow(1, "2026-03-10", time.Date(2026, 2, 1, 5, 0, 0, 0, time.UTC), "America/New_York", time.Unix(0, 0).UTC(), hourlyMin),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := newSQLMock(t)
			repo := newUsageLogRepositoryWithSQL(nil, db)
			useGroupUsageRepositoryTestTimezone(t, "America/New_York")

			mock.ExpectQuery(groupSnapshotQuery).WillReturnRows(tc.rows)
			// 尾段起点是 epoch：所有窗口起点都在尾段内，不需要头部与小时汇总。
			mock.ExpectQuery(groupSummaryQuery).
				WithArgs(
					todayStart, yesterdayStart, "2026-03-08", false, "1970-01-01", "1970-01-01", epoch,
					todayStart.Add(-24*time.Hour), todayStart.Add(-7*24*time.Hour),
					epoch, epoch, epoch, epoch, epoch, epoch, epoch, epoch,
				).
				WillReturnRows(sqlmock.NewRows(groupUsageSummaryColumns))

			_, err := repo.GetAllGroupUsageSummary(context.Background(), todayStart, todayStart.Add(-24*time.Hour), todayStart.Add(-7*24*time.Hour))
			require.NoError(t, err)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// 尾段不早于保留下界：水位落后于保留下界时（例如清理已推进下界而重建尚未完成），
// 尚未删除的过期记录也不计入。
func TestUsageLogRepositoryGetAllGroupUsageSummaryTailStartsAtExpiredBefore(t *testing.T) {
	todayStart := time.Date(2026, 3, 9, 4, 0, 0, 0, time.UTC)
	yesterdayStart := time.Date(2026, 3, 8, 5, 0, 0, 0, time.UTC)
	expiredBefore := time.Date(2026, 2, 10, 5, 0, 0, 0, time.UTC)
	since24h := todayStart.Add(-24 * time.Hour)
	since7d := todayStart.Add(-7 * 24 * time.Hour)
	epoch := time.Unix(0, 0).UTC()

	cases := []struct {
		name      string
		rows      *sqlmock.Rows
		valid     bool
		retained  string
		closed    string
		tailStart time.Time
		// 7 天窗口的头部区间；24h 窗口起点总在尾段内。
		head7dFrom, head7dTo time.Time
	}{
		{
			name: "水位有效但早于保留下界",
			rows: groupSnapshotRows().
				AddRow(1, "2026-02-01", expiredBefore, "America/New_York", expiredBefore, nil),
			valid:      true,
			retained:   "2026-02-10",
			closed:     "2026-02-01",
			tailStart:  expiredBefore,
			head7dFrom: epoch, head7dTo: epoch,
		},
		{
			name: "retained_from 早于保留下界",
			rows: groupSnapshotRows().
				AddRow(1, "2026-03-07", time.Date(2026, 1, 20, 5, 0, 0, 0, time.UTC), "America/New_York", expiredBefore, nil),
			valid:      true,
			retained:   "2026-02-10",
			closed:     "2026-03-07",
			tailStart:  time.Date(2026, 3, 7, 5, 0, 0, 0, time.UTC),
			head7dFrom: since7d, head7dTo: time.Date(2026, 3, 7, 5, 0, 0, 0, time.UTC),
		},
		{
			name: "水位无效",
			rows: groupSnapshotRows().
				AddRow(1, "2026-03-07", expiredBefore, "Asia/Shanghai", expiredBefore, nil),
			valid:      false,
			retained:   "1970-01-01",
			closed:     "1970-01-01",
			tailStart:  expiredBefore,
			head7dFrom: epoch, head7dTo: epoch,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := newSQLMock(t)
			repo := newUsageLogRepositoryWithSQL(nil, db)
			useGroupUsageRepositoryTestTimezone(t, "America/New_York")

			mock.ExpectQuery(groupSnapshotQuery).WillReturnRows(tc.rows)
			mock.ExpectQuery(groupSummaryQuery).
				WithArgs(
					todayStart, yesterdayStart, "2026-03-08", tc.valid, tc.retained, tc.closed, tc.tailStart,
					since24h, since7d,
					epoch, epoch, epoch, epoch,
					epoch, epoch, tc.head7dFrom, tc.head7dTo,
				).
				WillReturnRows(sqlmock.NewRows(groupUsageSummaryColumns))

			_, err := repo.GetAllGroupUsageSummary(context.Background(), todayStart, since24h, since7d)
			require.NoError(t, err)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// 公开快照用的 GetGroupCacheUsageSummary 与管理端共用同一套读取逻辑，没有用量的分组也要返回。
func TestUsageLogRepositoryGetGroupCacheUsageSummaryUsesRollups(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := newUsageLogRepositoryWithSQL(nil, db)
	useGroupUsageRepositoryTestTimezone(t, "Asia/Shanghai")
	todayStart := time.Date(2026, 3, 8, 16, 0, 0, 0, time.UTC) // 2026-03-09 00:00 +08
	since24h := time.Date(2026, 3, 8, 8, 0, 0, 0, time.UTC)
	since7d := time.Date(2026, 3, 2, 8, 0, 0, 0, time.UTC)
	tailStart := todayStart

	mock.ExpectQuery(groupSnapshotQuery).
		WillReturnRows(groupSnapshotRows().
			AddRow(1, "2026-03-09", time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), "Asia/Shanghai", time.Unix(0, 0).UTC(),
				time.Date(2026, 3, 1, 16, 0, 0, 0, time.UTC)))
	mock.ExpectQuery(groupSummaryQuery).
		WithArgs(
			todayStart, time.Date(2026, 3, 7, 16, 0, 0, 0, time.UTC), "2026-03-08", true, "2026-02-01", "2026-03-09", tailStart,
			since24h, since7d,
			since24h, tailStart,
			since7d, tailStart,
			since24h, since24h,
			since7d, since7d,
		).
		WillReturnRows(sqlmock.NewRows(groupUsageSummaryColumns).
			AddRow(int64(3), 0.0, 0.0, 0.0,
				int64(1000), int64(200), int64(800),
				int64(0), int64(0), int64(0),
				int64(400), int64(80), int64(320),
				int64(900), int64(180), int64(720)).
			AddRow(int64(4), 0.0, 0.0, 0.0,
				int64(0), int64(0), int64(0),
				int64(0), int64(0), int64(0),
				int64(0), int64(0), int64(0),
				int64(0), int64(0), int64(0)))

	result, err := repo.GetGroupCacheUsageSummary(context.Background(), since24h, since7d)
	require.NoError(t, err)
	require.Len(t, result, 2)
	require.Equal(t, int64(3), result[0].GroupID)
	require.Equal(t, int64(400), result[0].Last24h.InputTokens)
	require.Equal(t, int64(80), result[0].Last24h.CacheCreationTokens)
	require.Equal(t, int64(320), result[0].Last24h.CacheReadTokens)
	require.InDelta(t, 320.0/800.0*100, result[0].Last24h.CacheHitRate, 0.0000001)
	require.Equal(t, int64(900), result[0].Last7d.InputTokens)
	require.Equal(t, int64(1000), result[0].Total.InputTokens)
	require.InDelta(t, 800.0/2000.0*100, result[0].Total.CacheHitRate, 0.0000001)
	// 没有用量的分组保留，数值为 0。
	require.Equal(t, int64(4), result[1].GroupID)
	require.Zero(t, result[1].Total.InputTokens)
	require.Zero(t, result[1].Last24h.CacheHitRate)
	require.NoError(t, mock.ExpectationsWereMet())
}

// 并发的相同查询只触发一次底层查询：mock 只登记了一组期望，多余的查询会让其余调用失败。
func TestUsageLogRepositoryGroupUsageSummaryCoalescesConcurrentCalls(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := newUsageLogRepositoryWithSQL(nil, db)
	useGroupUsageRepositoryTestTimezone(t, "Asia/Shanghai")
	todayStart := time.Date(2026, 3, 8, 16, 0, 0, 0, time.UTC)
	since24h := time.Date(2026, 3, 8, 8, 0, 0, 0, time.UTC)
	since7d := time.Date(2026, 3, 2, 8, 0, 0, 0, time.UTC)

	mock.ExpectQuery(groupSnapshotQuery).
		WillDelayFor(300 * time.Millisecond).
		WillReturnRows(groupSnapshotRows().
			AddRow(1, "2026-03-09", time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), "Asia/Shanghai", time.Unix(0, 0).UTC(), nil))
	mock.ExpectQuery(groupSummaryQuery).
		WillReturnRows(sqlmock.NewRows(groupUsageSummaryColumns).
			AddRow(int64(3), 1.0, 0.0, 0.0,
				int64(10), int64(2), int64(8),
				int64(0), int64(0), int64(0),
				int64(4), int64(1), int64(3),
				int64(9), int64(1), int64(7)))

	const callers = 8
	results := make([][]int64, callers)
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rows, err := repo.GetAllGroupUsageSummary(context.Background(), todayStart, since24h, since7d)
			errs[i] = err
			for _, row := range rows {
				results[i] = append(results[i], row.GroupID, row.TotalInputTokens)
			}
		}()
	}
	wg.Wait()

	for i := range callers {
		require.NoError(t, errs[i])
		require.Equal(t, []int64{3, 10}, results[i])
	}
	require.NoError(t, mock.ExpectationsWereMet())
}

// 底层查询出错时，所有被合并的调用方都拿到错误，而不是只有一个。
func TestUsageLogRepositoryGroupCacheUsageSummaryPropagatesErrorToAllCallers(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := newUsageLogRepositoryWithSQL(nil, db)
	useGroupUsageRepositoryTestTimezone(t, "Asia/Shanghai")
	since24h := time.Date(2026, 3, 8, 8, 0, 0, 0, time.UTC)
	since7d := time.Date(2026, 3, 2, 8, 0, 0, 0, time.UTC)
	queryErr := errors.New("db down")

	mock.ExpectQuery(groupSnapshotQuery).
		WillDelayFor(300 * time.Millisecond).
		WillReturnError(queryErr)

	const callers = 8
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = repo.GetGroupCacheUsageSummary(context.Background(), since24h, since7d)
		}()
	}
	wg.Wait()

	for i := range callers {
		require.ErrorIs(t, errs[i], queryErr)
	}
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDoGroupUsageFlightRunsLoadOnceAndSharesError(t *testing.T) {
	const callers = 16
	var group singleflight.Group

	t.Run("成功时只执行一次且各自拿到副本", func(t *testing.T) {
		var calls atomic.Int32
		release := make(chan struct{})
		load := func(context.Context) ([]int, error) {
			calls.Add(1)
			<-release
			return []int{1, 2, 3}, nil
		}

		results := make([][]int, callers)
		var started, done sync.WaitGroup
		started.Add(callers)
		for i := range callers {
			done.Add(1)
			go func() {
				defer done.Done()
				started.Done()
				rows, err := doGroupUsageFlight(context.Background(), &group, "k", load)
				require.NoError(t, err)
				results[i] = rows
			}()
		}
		started.Wait()
		time.Sleep(100 * time.Millisecond) // 让所有调用方都挂到同一个 flight 上
		close(release)
		done.Wait()

		require.EqualValues(t, 1, calls.Load())
		// 调用方修改自己的结果不影响其他调用方。
		results[0][0] = 99
		for i := 1; i < callers; i++ {
			require.Equal(t, []int{1, 2, 3}, results[i])
		}
	})

	t.Run("出错时所有调用方都拿到错误", func(t *testing.T) {
		var calls atomic.Int32
		release := make(chan struct{})
		boom := errors.New("boom")
		load := func(context.Context) ([]int, error) {
			calls.Add(1)
			<-release
			return nil, boom
		}

		errs := make([]error, callers)
		var started, done sync.WaitGroup
		started.Add(callers)
		for i := range callers {
			done.Add(1)
			go func() {
				defer done.Done()
				started.Done()
				_, errs[i] = doGroupUsageFlight(context.Background(), &group, "err", load)
			}()
		}
		started.Wait()
		time.Sleep(100 * time.Millisecond)
		close(release)
		done.Wait()

		require.EqualValues(t, 1, calls.Load())
		for i := range callers {
			require.ErrorIs(t, errs[i], boom)
		}
	})

	t.Run("不同 key 互不合并，结束后下一次重新查询", func(t *testing.T) {
		var calls atomic.Int32
		load := func(context.Context) ([]int, error) {
			calls.Add(1)
			return []int{int(calls.Load())}, nil
		}
		_, err := doGroupUsageFlight(context.Background(), &group, "a", load)
		require.NoError(t, err)
		_, err = doGroupUsageFlight(context.Background(), &group, "b", load)
		require.NoError(t, err)
		_, err = doGroupUsageFlight(context.Background(), &group, "a", load)
		require.NoError(t, err)
		require.EqualValues(t, 3, calls.Load())
	})

	t.Run("调用方取消只影响自己", func(t *testing.T) {
		release := make(chan struct{})
		load := func(context.Context) ([]int, error) {
			<-release
			return []int{7}, nil
		}
		ctx, cancel := context.WithCancel(context.Background())
		canceledErr := make(chan error, 1)
		go func() {
			_, err := doGroupUsageFlight(ctx, &group, "cancel", load)
			canceledErr <- err
		}()
		time.Sleep(50 * time.Millisecond)

		other := make(chan []int, 1)
		go func() {
			rows, _ := doGroupUsageFlight(context.Background(), &group, "cancel", load)
			other <- rows
		}()
		time.Sleep(50 * time.Millisecond)

		cancel()
		require.ErrorIs(t, <-canceledErr, context.Canceled)
		close(release)
		require.Equal(t, []int{7}, <-other)
	})
}

func TestPlanGroupTokenWindow(t *testing.T) {
	epoch := time.Unix(0, 0).UTC()
	tailStart := time.Date(2026, 3, 9, 4, 0, 0, 0, time.UTC)
	state := groupUsageRollupSnapshot{
		valid:           true,
		tailStart:       tailStart,
		hourlyUsable:    true,
		hourlyCoverFrom: time.Date(2026, 3, 1, 5, 0, 0, 0, time.UTC),
	}

	t.Run("America/New_York 起点在整点上：头部为空", func(t *testing.T) {
		useGroupUsageRepositoryTestTimezone(t, "America/New_York")
		since := time.Date(2026, 3, 5, 10, 0, 0, 0, time.UTC)
		plan := planGroupTokenWindow(since, state)
		require.Equal(t, groupTokenWindowPlan{headFrom: since, headTo: since, hourlyFrom: since, hourlyTo: tailStart}, plan)
	})

	t.Run("America/New_York 起点不在整点上：头部读到下一个整点", func(t *testing.T) {
		useGroupUsageRepositoryTestTimezone(t, "America/New_York")
		since := time.Date(2026, 3, 5, 10, 20, 30, 0, time.UTC)
		boundary := time.Date(2026, 3, 5, 11, 0, 0, 0, time.UTC)
		plan := planGroupTokenWindow(since, state)
		require.Equal(t, groupTokenWindowPlan{headFrom: since, headTo: boundary, hourlyFrom: boundary, hourlyTo: tailStart}, plan)
	})

	t.Run("半小时偏移时区的整点落在 :30（UTC）", func(t *testing.T) {
		useGroupUsageRepositoryTestTimezone(t, "Asia/Kolkata")
		since := time.Date(2026, 3, 5, 10, 10, 0, 0, time.UTC) // 本地 15:40
		boundary := time.Date(2026, 3, 5, 10, 30, 0, 0, time.UTC)
		plan := planGroupTokenWindow(since, state)
		require.Equal(t, groupTokenWindowPlan{headFrom: since, headTo: boundary, hourlyFrom: boundary, hourlyTo: tailStart}, plan)

		onHour := time.Date(2026, 3, 5, 10, 30, 0, 0, time.UTC)
		plan = planGroupTokenWindow(onHour, state)
		require.Equal(t, groupTokenWindowPlan{headFrom: onHour, headTo: onHour, hourlyFrom: onHour, hourlyTo: tailStart}, plan)
	})

	t.Run("起点落在尾段内：全部为空区间", func(t *testing.T) {
		useGroupUsageRepositoryTestTimezone(t, "America/New_York")
		plan := planGroupTokenWindow(tailStart.Add(time.Minute), state)
		require.Equal(t, groupTokenWindowPlan{headFrom: epoch, headTo: epoch, hourlyFrom: epoch, hourlyTo: epoch}, plan)
	})

	t.Run("尾段起点前不足一小时：头部读到尾段起点，不读小时汇总", func(t *testing.T) {
		useGroupUsageRepositoryTestTimezone(t, "America/New_York")
		since := tailStart.Add(-20 * time.Minute)
		plan := planGroupTokenWindow(since, state)
		require.Equal(t, groupTokenWindowPlan{headFrom: since, headTo: tailStart, hourlyFrom: tailStart, hourlyTo: tailStart}, plan)
	})

	t.Run("小时汇总覆盖不到起点：整段读 usage_logs", func(t *testing.T) {
		useGroupUsageRepositoryTestTimezone(t, "America/New_York")
		since := time.Date(2026, 2, 20, 10, 0, 0, 0, time.UTC)
		plan := planGroupTokenWindow(since, state)
		require.Equal(t, groupTokenWindowPlan{headFrom: since, headTo: tailStart, hourlyFrom: epoch, hourlyTo: epoch}, plan)
	})

	t.Run("水位无效：整段读 usage_logs", func(t *testing.T) {
		useGroupUsageRepositoryTestTimezone(t, "America/New_York")
		invalid := groupUsageRollupSnapshot{tailStart: tailStart}
		since := time.Date(2026, 3, 5, 10, 0, 0, 0, time.UTC)
		plan := planGroupTokenWindow(since, invalid)
		require.Equal(t, groupTokenWindowPlan{headFrom: since, headTo: tailStart, hourlyFrom: epoch, hourlyTo: epoch}, plan)
	})
}
