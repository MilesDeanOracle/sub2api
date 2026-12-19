package service

import (
	"context"
	"fmt"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

const (
	// publicTransitSnapshotTTL matches `Cache-Control: public, max-age=60` of the
	// public snapshot endpoint: the response already promises 60 seconds of
	// freshness, the server side cache only enforces that promise.
	publicTransitSnapshotTTL = 60 * time.Second

	// publicTransitSnapshotMaxEntries bounds the cache. The key contains the base
	// URL, which comes from request headers, so it must not grow without limit.
	publicTransitSnapshotMaxEntries = 32

	// publicTransitSnapshotBuildTimeout bounds a coalesced build; it does not
	// follow the cancellation of the caller that happened to start it.
	publicTransitSnapshotBuildTimeout = 2 * time.Minute
)

type publicTransitSnapshotCacheEntry struct {
	snapshot  *PublicTransitSnapshot
	expiresAt time.Time
}

// publicTransitSnapshotCache is a small TTL cache with coalesced misses. The zero
// value is ready to use.
type publicTransitSnapshotCache struct {
	mu      sync.Mutex
	entries map[string]publicTransitSnapshotCacheEntry
	// epoch increments on every invalidation. A build that started before an
	// invalidation never stores its (possibly stale) result, and builds started
	// after it never join one from before.
	epoch  uint64
	flight singleflight.Group
}

// load returns the cached snapshot for key, or builds it. Only successful builds
// are cached; errors are returned to every coalesced caller and not remembered.
func (c *publicTransitSnapshotCache) load(
	ctx context.Context,
	key string,
	now func() time.Time,
	build func(ctx context.Context) (*PublicTransitSnapshot, error),
) (*PublicTransitSnapshot, error) {
	snapshot, epoch, ok := c.get(key, now())
	if ok {
		return snapshot, nil
	}
	return c.build(ctx, key, epoch, now, build)
}

func (c *publicTransitSnapshotCache) get(key string, now time.Time) (*PublicTransitSnapshot, uint64, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if entry, ok := c.entries[key]; ok {
		if now.Before(entry.expiresAt) {
			return entry.snapshot, c.epoch, true
		}
		delete(c.entries, key)
	}
	return nil, c.epoch, false
}

func (c *publicTransitSnapshotCache) build(
	ctx context.Context,
	key string,
	epoch uint64,
	now func() time.Time,
	build func(ctx context.Context) (*PublicTransitSnapshot, error),
) (*PublicTransitSnapshot, error) {
	flightKey := fmt.Sprintf("%d\x00%s", epoch, key)
	ch := c.flight.DoChan(flightKey, func() (any, error) {
		buildCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), publicTransitSnapshotBuildTimeout)
		defer cancel()
		snapshot, err := build(buildCtx)
		if err != nil {
			return nil, err
		}
		c.store(key, epoch, snapshot, now())
		return snapshot, nil
	})
	select {
	case res := <-ch:
		if res.Err != nil {
			return nil, res.Err
		}
		snapshot, _ := res.Val.(*PublicTransitSnapshot)
		return snapshot, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *publicTransitSnapshotCache) store(key string, epoch uint64, snapshot *PublicTransitSnapshot, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if epoch != c.epoch {
		return
	}
	if c.entries == nil {
		c.entries = make(map[string]publicTransitSnapshotCacheEntry)
	}
	if _, exists := c.entries[key]; !exists && len(c.entries) >= publicTransitSnapshotMaxEntries {
		for k, entry := range c.entries {
			if !now.Before(entry.expiresAt) {
				delete(c.entries, k)
			}
		}
		if len(c.entries) >= publicTransitSnapshotMaxEntries {
			// Full of live entries: serve this one uncached rather than evict.
			return
		}
	}
	c.entries[key] = publicTransitSnapshotCacheEntry{snapshot: snapshot, expiresAt: now.Add(publicTransitSnapshotTTL)}
}

func (c *publicTransitSnapshotCache) invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.epoch++
	c.entries = nil
}
