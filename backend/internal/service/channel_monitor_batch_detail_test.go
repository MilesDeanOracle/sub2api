//go:build unit

package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// batchDetailRepoStub 用同一份内存数据同时实现“逐个”和“批量”查询，并统计调用次数。
type batchDetailRepoStub struct {
	ChannelMonitorRepository
	monitors     map[int64]*ChannelMonitor
	latest       map[int64][]*ChannelMonitorLatest
	availability map[int]map[int64][]*ChannelMonitorAvailability // window -> monitor -> rows

	failBatchLatest       error
	failBatchAvailability error

	singleCalls int
	batchCalls  int
}

func (r *batchDetailRepoStub) GetByID(_ context.Context, id int64) (*ChannelMonitor, error) {
	r.singleCalls++
	m, ok := r.monitors[id]
	if !ok {
		return nil, ErrChannelMonitorNotFound
	}
	clone := *m
	return &clone, nil
}

func (r *batchDetailRepoStub) ListEnabled(_ context.Context) ([]*ChannelMonitor, error) {
	r.batchCalls++
	var out []*ChannelMonitor
	for id := int64(1); id <= int64(len(r.monitors))+5; id++ { // 稳定顺序
		if m, ok := r.monitors[id]; ok && m.Enabled {
			clone := *m
			out = append(out, &clone)
		}
	}
	return out, nil
}

func (r *batchDetailRepoStub) ListLatestPerModel(_ context.Context, monitorID int64) ([]*ChannelMonitorLatest, error) {
	r.singleCalls++
	return r.latest[monitorID], nil
}

func (r *batchDetailRepoStub) ComputeAvailability(_ context.Context, monitorID int64, windowDays int) ([]*ChannelMonitorAvailability, error) {
	r.singleCalls++
	return r.availability[windowDays][monitorID], nil
}

func (r *batchDetailRepoStub) ListLatestForMonitorIDs(_ context.Context, ids []int64) (map[int64][]*ChannelMonitorLatest, error) {
	r.batchCalls++
	if r.failBatchLatest != nil {
		return nil, r.failBatchLatest
	}
	out := make(map[int64][]*ChannelMonitorLatest)
	for _, id := range ids {
		if rows, ok := r.latest[id]; ok {
			out[id] = rows
		}
	}
	return out, nil
}

func (r *batchDetailRepoStub) ComputeAvailabilityForMonitors(_ context.Context, ids []int64, windowDays int) (map[int64][]*ChannelMonitorAvailability, error) {
	r.batchCalls++
	if r.failBatchAvailability != nil {
		return nil, r.failBatchAvailability
	}
	out := make(map[int64][]*ChannelMonitorAvailability)
	for _, id := range ids {
		if rows, ok := r.availability[windowDays][id]; ok {
			out[id] = rows
		}
	}
	return out, nil
}

func newBatchDetailRepoStub() *batchDetailRepoStub {
	now := time.Now()
	avail := func(model string, window, total, ok int, avg int) *ChannelMonitorAvailability {
		pct := 0.0
		if total > 0 {
			pct = float64(ok) * 100 / float64(total)
		}
		return &ChannelMonitorAvailability{
			Model: model, WindowDays: window, TotalChecks: total, OperationalChecks: ok,
			AvailabilityPct: pct, AvgLatencyMs: intPtr(avg),
		}
	}
	return &batchDetailRepoStub{
		monitors: map[int64]*ChannelMonitor{
			1: {ID: 1, Name: "A", Provider: "openai", GroupName: "g1", PrimaryModel: "m1", ExtraModels: []string{"m2", "m3"}, Enabled: true},
			2: {ID: 2, Name: "B", Provider: "anthropic", GroupName: "g2", PrimaryModel: "p", Enabled: true},
			3: {ID: 3, Name: "C", Provider: "gemini", GroupName: "g3", PrimaryModel: "x", ExtraModels: []string{"y"}, Enabled: true}, // 没有任何历史
			4: {ID: 4, Name: "D(disabled)", Provider: "openai", PrimaryModel: "z", Enabled: false},
		},
		latest: map[int64][]*ChannelMonitorLatest{
			1: {
				{Model: "m1", Status: MonitorStatusOperational, LatencyMs: intPtr(120), CheckedAt: now},
				{Model: "m2", Status: MonitorStatusDegraded, LatencyMs: intPtr(900), CheckedAt: now},
			},
			2: {{Model: "p", Status: MonitorStatusOperational, CheckedAt: now}},
			4: {{Model: "z", Status: MonitorStatusOperational, CheckedAt: now}},
		},
		availability: map[int]map[int64][]*ChannelMonitorAvailability{
			monitorAvailability7Days: {
				1: {avail("m1", 7, 100, 99, 130), avail("m2", 7, 50, 40, 800)},
				2: {avail("p", 7, 10, 10, 50)},
			},
			monitorAvailability15Days: {
				1: {avail("m1", 15, 200, 190, 140)},
				2: {avail("p", 15, 20, 19, 55)},
			},
			monitorAvailability30Days: {
				1: {avail("m1", 30, 400, 300, 150), avail("m3", 30, 5, 5, 10)},
			},
		},
	}
}

func TestGetUserDetailsMatchesPerMonitorDetails(t *testing.T) {
	repo := newBatchDetailRepoStub()
	svc := NewChannelMonitorService(repo, nil)
	ctx := context.Background()

	batch, err := svc.GetUserDetails(ctx, []int64{1, 2, 3})
	require.NoError(t, err)
	require.Len(t, batch, 3)

	for _, id := range []int64{1, 2, 3} {
		single, err := svc.GetUserDetail(ctx, id)
		require.NoError(t, err)
		require.Equal(t, single, batch[id], "monitor %d", id)
	}
}

func TestGetUserDetailsSkipsDisabledAndMissingMonitors(t *testing.T) {
	repo := newBatchDetailRepoStub()
	svc := NewChannelMonitorService(repo, nil)
	ctx := context.Background()

	batch, err := svc.GetUserDetails(ctx, []int64{1, 4, 999})
	require.NoError(t, err)
	require.Len(t, batch, 1)
	require.Contains(t, batch, int64(1))

	// 与 GetUserDetail 的行为一致：停用 / 不存在都是 ErrChannelMonitorNotFound。
	_, err = svc.GetUserDetail(ctx, 4)
	require.ErrorIs(t, err, ErrChannelMonitorNotFound)
	_, err = svc.GetUserDetail(ctx, 999)
	require.ErrorIs(t, err, ErrChannelMonitorNotFound)
}

func TestGetUserDetailsUsesFixedNumberOfQueries(t *testing.T) {
	repo := newBatchDetailRepoStub()
	svc := NewChannelMonitorService(repo, nil)

	_, err := svc.GetUserDetails(context.Background(), []int64{1, 2, 3})
	require.NoError(t, err)
	// enabled 1 次 + latest 1 次 + 7/15/30 天三个窗口各 1 次。
	require.Equal(t, 5, repo.batchCalls)
	require.Zero(t, repo.singleCalls)
}

func TestGetUserDetailsEmptyAndAllDisabledDoNotQueryHistories(t *testing.T) {
	repo := newBatchDetailRepoStub()
	svc := NewChannelMonitorService(repo, nil)

	out, err := svc.GetUserDetails(context.Background(), nil)
	require.NoError(t, err)
	require.Empty(t, out)
	require.Zero(t, repo.batchCalls)

	out, err = svc.GetUserDetails(context.Background(), []int64{4})
	require.NoError(t, err)
	require.Empty(t, out)
	require.Equal(t, 1, repo.batchCalls) // 只查了 enabled 列表，没有再查历史
}

func TestGetUserDetailsPropagatesQueryErrors(t *testing.T) {
	boom := errors.New("boom")

	repo := newBatchDetailRepoStub()
	repo.failBatchLatest = boom
	_, err := NewChannelMonitorService(repo, nil).GetUserDetails(context.Background(), []int64{1})
	require.ErrorIs(t, err, boom)

	repo = newBatchDetailRepoStub()
	repo.failBatchAvailability = boom
	_, err = NewChannelMonitorService(repo, nil).GetUserDetails(context.Background(), []int64{1})
	require.ErrorIs(t, err, boom)
}
