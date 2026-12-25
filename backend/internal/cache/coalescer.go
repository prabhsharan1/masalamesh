package cache

import (
	"context"
	"fmt"
	"time"

	"golang.org/x/sync/singleflight"
)

const DefaultLockTTL = 12 * time.Second

// Coalescer prevents thundering herds by coalescing concurrent in-process misses
// via singleflight.Group and guarding cross-replica executions with a short-TTL
// owner-token Redis lock released safely via lock_release.lua.
type Coalescer struct {
	group   singleflight.Group
	gate    *RedisGate
	lockTTL time.Duration
}

// NewCoalescer creates a Coalescer backed by an optional RedisGate (may be nil).
func NewCoalescer(gate *RedisGate, lockTTL time.Duration) *Coalescer {
	if lockTTL <= 0 {
		lockTTL = DefaultLockTTL
	}
	return &Coalescer{
		gate:    gate,
		lockTTL: lockTTL,
	}
}

// Do runs fn at most once per (corpusVersion, canonicalHash) among concurrent
// callers in the same replica. Uses a detached bounded context inside singleflight
// so Caller #1 cancelling cannot abort other waiting callers. Returns (value, shared, err).
func (c *Coalescer) Do(ctx context.Context, corpusVersion int64, canonicalHash string, fn func(context.Context) (any, error)) (any, bool, error) {
	key := fmt.Sprintf("v%d:%s", corpusVersion, canonicalHash)
	val, err, shared := c.group.Do(key, func() (any, error) {
		execCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()

		var owner string
		if c.gate != nil {
			// Best-effort cross-replica lock; fail open if Redis is unavailable or busy.
			lockKey := key
			token, ok, lockErr := c.gate.AcquireLock(execCtx, lockKey, c.lockTTL)
			if lockErr == nil && ok {
				owner = token
				defer func() {
					releaseCtx, relCancel := context.WithTimeout(context.Background(), 2*time.Second)
					defer relCancel()
					_, _ = c.gate.ReleaseLock(releaseCtx, lockKey, owner)
				}()
			}
		}
		return fn(execCtx)
	})
	return val, shared, err
}
