//go:build unit

package service

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

// snapshotCacheClock is a manually advanced clock.
type snapshotCacheClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *snapshotCacheClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *snapshotCacheClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// newSnapshotCacheService builds a service whose snapshot builder only counts calls
// and echoes the base URL, so the cache can be tested without any database.
func newSnapshotCacheService(repo *groupCacheSettingRepo) (*PublicTransitService, *atomic.Int32, *snapshotCacheClock) {
	calls := &atomic.Int32{}
	clock := &snapshotCacheClock{now: time.Date(2026, 12, 12, 8, 0, 0, 0, time.UTC)}
	groupRepo := &groupCacheGroupRepo{groups: []Group{{ID: 7, Name: "public", Platform: "anthropic", Status: StatusActive}}}
	s := NewPublicTransitService(nil, nil, &SettingService{settingRepo: repo}, nil, groupRepo, nil)
	s.snapshotClock = clock.Now
	s.snapshotBuilder = func(_ context.Context, baseURL string, runtime PublicTransitRuntime) (*PublicTransitSnapshot, error) {
		calls.Add(1)
		return &PublicTransitSnapshot{
			SchemaVersion: PublicTransitSchemaVersion,
			Station:       PublicTransitStation{HomepageURL: absoluteURL(baseURL, "/home")},
			Endpoints:     PublicTransitEndpoints{SnapshotURL: absoluteURL(baseURL, PublicTransitSnapshotPath)},
			Completeness:  PublicTransitCompleteness{HasMonitoring: runtime.PageEnabled},
		}, nil
	}
	return s, calls, clock
}

func TestSnapshot_ServesFromCacheWithinTTL(t *testing.T) {
	s, calls, clock := newSnapshotCacheService(&groupCacheSettingRepo{})

	first, err := s.Snapshot(context.Background(), "https://a.example")
	require.NoError(t, err)
	for range 5 {
		got, err := s.Snapshot(context.Background(), "https://a.example")
		require.NoError(t, err)
		require.Same(t, first, got)
	}
	require.EqualValues(t, 1, calls.Load())

	// Still inside the TTL one second before it ends ...
	clock.Advance(publicTransitSnapshotTTL - time.Second)
	_, err = s.Snapshot(context.Background(), "https://a.example")
	require.NoError(t, err)
	require.EqualValues(t, 1, calls.Load())

	// ... and rebuilt once it has passed.
	clock.Advance(2 * time.Second)
	refreshed, err := s.Snapshot(context.Background(), "https://a.example")
	require.NoError(t, err)
	require.NotSame(t, first, refreshed)
	require.EqualValues(t, 2, calls.Load())
}

func TestSnapshot_CachesEachBaseURLSeparately(t *testing.T) {
	s, calls, _ := newSnapshotCacheService(&groupCacheSettingRepo{})

	a, err := s.Snapshot(context.Background(), "https://a.example")
	require.NoError(t, err)
	b, err := s.Snapshot(context.Background(), "https://b.example")
	require.NoError(t, err)
	require.EqualValues(t, 2, calls.Load())
	require.Equal(t, "https://a.example/home", a.Station.HomepageURL)
	require.Equal(t, "https://b.example/home", b.Station.HomepageURL)

	a2, err := s.Snapshot(context.Background(), "https://a.example")
	require.NoError(t, err)
	b2, err := s.Snapshot(context.Background(), "https://b.example")
	require.NoError(t, err)
	require.Same(t, a, a2)
	require.Same(t, b, b2)
	require.EqualValues(t, 2, calls.Load())
}

func TestSnapshot_DoesNotCacheErrorsAndDisabledTakesEffectImmediately(t *testing.T) {
	// The page switch is pinned: with only the API switch present, "true" would imply the page too.
	repo := &groupCacheSettingRepo{values: map[string]string{SettingKeyPublicTransitPageEnabled: "false"}}
	s, calls, _ := newSnapshotCacheService(repo)

	_, err := s.Snapshot(context.Background(), "https://a.example")
	require.NoError(t, err)
	require.EqualValues(t, 1, calls.Load())

	// Switching the snapshot off wins over a warm cache right away and is not remembered.
	repo.values[SettingKeyPublicTransitEnabled] = "false"
	_, err = s.Snapshot(context.Background(), "https://a.example")
	require.Error(t, err)
	require.True(t, infraerrors.IsNotFound(err))
	require.Equal(t, "PUBLIC_TRANSIT_DISABLED", infraerrors.Reason(err))
	require.EqualValues(t, 1, calls.Load())

	// Switching it back on serves again straight away (the warm entry is still valid).
	repo.values[SettingKeyPublicTransitEnabled] = "true"
	_, err = s.Snapshot(context.Background(), "https://a.example")
	require.NoError(t, err)
	require.EqualValues(t, 1, calls.Load())

	// Builder failures are returned and retried, never cached.
	failing := errors.New("db down")
	var attempts atomic.Int32
	s.InvalidateSnapshotCache()
	s.snapshotBuilder = func(context.Context, string, PublicTransitRuntime) (*PublicTransitSnapshot, error) {
		if attempts.Add(1) == 1 {
			return nil, failing
		}
		return &PublicTransitSnapshot{}, nil
	}
	_, err = s.Snapshot(context.Background(), "https://a.example")
	require.ErrorIs(t, err, failing)
	_, err = s.Snapshot(context.Background(), "https://a.example")
	require.NoError(t, err)
	require.EqualValues(t, 2, attempts.Load())
}

func TestSnapshot_PageSwitchChangesCacheKey(t *testing.T) {
	repo := &groupCacheSettingRepo{values: map[string]string{SettingKeyPublicTransitPageEnabled: "false"}}
	s, calls, _ := newSnapshotCacheService(repo)

	off, err := s.Snapshot(context.Background(), "https://a.example")
	require.NoError(t, err)
	require.False(t, off.Completeness.HasMonitoring)

	repo.values[SettingKeyPublicTransitPageEnabled] = "true"
	on, err := s.Snapshot(context.Background(), "https://a.example")
	require.NoError(t, err)
	require.True(t, on.Completeness.HasMonitoring)
	require.EqualValues(t, 2, calls.Load())
}

func TestUpdateGroupCacheSetting_InvalidatesSnapshotCache(t *testing.T) {
	s, calls, _ := newSnapshotCacheService(&groupCacheSettingRepo{})

	_, err := s.Snapshot(context.Background(), "https://a.example")
	require.NoError(t, err)
	_, err = s.Snapshot(context.Background(), "https://a.example")
	require.NoError(t, err)
	require.EqualValues(t, 1, calls.Load())

	floor := 85.0
	_, err = s.UpdateGroupCacheSetting(context.Background(), 7, groupCacheFloor(true, &floor))
	require.NoError(t, err)

	_, err = s.Snapshot(context.Background(), "https://a.example")
	require.NoError(t, err)
	require.EqualValues(t, 2, calls.Load())

	// A rejected update changes nothing, so the cache is kept.
	bad := 100.0
	_, err = s.UpdateGroupCacheSetting(context.Background(), 7, groupCacheFloor(true, &bad))
	require.Error(t, err)
	_, err = s.Snapshot(context.Background(), "https://a.example")
	require.NoError(t, err)
	require.EqualValues(t, 2, calls.Load())
}

func TestSnapshot_CoalescesConcurrentMisses(t *testing.T) {
	s, _, _ := newSnapshotCacheService(&groupCacheSettingRepo{})
	var calls atomic.Int32
	release := make(chan struct{})
	s.snapshotBuilder = func(context.Context, string, PublicTransitRuntime) (*PublicTransitSnapshot, error) {
		calls.Add(1)
		<-release
		return &PublicTransitSnapshot{}, nil
	}

	const callers = 16
	results := make([]*PublicTransitSnapshot, callers)
	var started, done sync.WaitGroup
	started.Add(callers)
	for i := range callers {
		done.Add(1)
		go func() {
			defer done.Done()
			started.Done()
			got, err := s.Snapshot(context.Background(), "https://a.example")
			require.NoError(t, err)
			results[i] = got
		}()
	}
	started.Wait()
	time.Sleep(100 * time.Millisecond)
	close(release)
	done.Wait()

	require.EqualValues(t, 1, calls.Load())
	for i := 1; i < callers; i++ {
		require.Same(t, results[0], results[i])
	}
}

func TestSnapshotCache_InvalidationDuringBuildDropsStaleResult(t *testing.T) {
	s, _, _ := newSnapshotCacheService(&groupCacheSettingRepo{})
	var calls atomic.Int32
	entered := make(chan struct{})
	release := make(chan struct{})
	s.snapshotBuilder = func(context.Context, string, PublicTransitRuntime) (*PublicTransitSnapshot, error) {
		n := calls.Add(1)
		if n == 1 {
			close(entered)
			<-release
		}
		return &PublicTransitSnapshot{SchemaVersion: string(rune('0' + n))}, nil
	}

	first := make(chan *PublicTransitSnapshot, 1)
	go func() {
		got, _ := s.Snapshot(context.Background(), "https://a.example")
		first <- got
	}()
	<-entered
	s.InvalidateSnapshotCache() // operator changes a floor while the build is running
	close(release)
	require.Equal(t, "1", (<-first).SchemaVersion)

	// The stale build was not stored, so the next call rebuilds with fresh data.
	got, err := s.Snapshot(context.Background(), "https://a.example")
	require.NoError(t, err)
	require.Equal(t, "2", got.SchemaVersion)
	require.EqualValues(t, 2, calls.Load())
}

func TestSnapshotCache_BoundsEntries(t *testing.T) {
	var cache publicTransitSnapshotCache
	clock := &snapshotCacheClock{now: time.Date(2026, 12, 12, 8, 0, 0, 0, time.UTC)}
	var calls atomic.Int32
	build := func(context.Context) (*PublicTransitSnapshot, error) {
		calls.Add(1)
		return &PublicTransitSnapshot{}, nil
	}

	for i := range publicTransitSnapshotMaxEntries {
		_, err := cache.load(context.Background(), string(rune('a'+i)), clock.Now, build)
		require.NoError(t, err)
	}
	// Past the limit new keys are served but not stored.
	_, err := cache.load(context.Background(), "overflow", clock.Now, build)
	require.NoError(t, err)
	_, err = cache.load(context.Background(), "overflow", clock.Now, build)
	require.NoError(t, err)
	require.EqualValues(t, publicTransitSnapshotMaxEntries+2, calls.Load())

	// Once the old entries expire they make room again.
	clock.Advance(publicTransitSnapshotTTL + time.Second)
	_, err = cache.load(context.Background(), "overflow", clock.Now, build)
	require.NoError(t, err)
	_, err = cache.load(context.Background(), "overflow", clock.Now, build)
	require.NoError(t, err)
	require.EqualValues(t, publicTransitSnapshotMaxEntries+3, calls.Load())
}

// 本地压测：多个 goroutine 持续高频请求同一份公开快照，跨越 5 个 TTL 周期；
// 回源（即触发 token 聚合的那条路径）次数必须不超过 TTL 周期数，而不是随请求数增长。
func TestSnapshot_HighFrequencyRequestsBuildAtMostOncePerTTL(t *testing.T) {
	s, calls, clock := newSnapshotCacheService(&groupCacheSettingRepo{})

	const (
		workers         = 64
		requestsPerStep = 200
		ttlPeriods      = 5
	)
	var requests atomic.Int64
	for period := 0; period < ttlPeriods; period++ {
		// 每个周期内在 TTL 之内分几步推进时钟，期间持续高频请求。
		for step := 0; step < 4; step++ {
			var wg sync.WaitGroup
			for w := 0; w < workers; w++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for i := 0; i < requestsPerStep; i++ {
						_, err := s.Snapshot(context.Background(), "https://a.example")
						require.NoError(t, err)
						requests.Add(1)
					}
				}()
			}
			wg.Wait()
			clock.Advance(publicTransitSnapshotTTL / 4)
		}
		// 跨过本周期的 TTL 边界。
		clock.Advance(time.Second)
	}

	require.EqualValues(t, int64(workers*requestsPerStep*4*ttlPeriods), requests.Load())
	require.LessOrEqual(t, calls.Load(), int32(ttlPeriods+1),
		"%d 次请求只应触发不超过每个 TTL 周期一次回源，实际 %d 次", requests.Load(), calls.Load())
}
