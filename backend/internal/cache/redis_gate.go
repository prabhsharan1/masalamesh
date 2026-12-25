package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/prabhsharan1/masalamesh/backend/internal/model"
	"github.com/prabhsharan1/masalamesh/backend/scripts/lua"
)

const (
	CacheEventsChannel = "channel:cache_events"
	DefaultL2TTL       = 24 * time.Hour
	RateLimitWindowMS  = 60000
)

var (
	// ErrRedisUnavailable indicates Redis failed to respond to an operation.
	ErrRedisUnavailable = errors.New("ErrRedisUnavailable")
)

// RedisGate wraps single-round-trip Lua rate limit + L2 exact cache lookups
// and owner-token distributed locks.
type RedisGate struct {
	rdb        redis.UniversalClient
	rlCacheLua *redis.Script
	lockRelLua *redis.Script
	capacity   float64
	refillSec  float64
	nowFn      func() time.Time
}

// NewRedisGate constructs a RedisGate with embedded Phase 1 Lua scripts.
func NewRedisGate(rdb redis.UniversalClient, capacity, refillPerSec float64) *RedisGate {
	return &RedisGate{
		rdb:        rdb,
		rlCacheLua: redis.NewScript(lua.TokenBucketAndCacheScript),
		lockRelLua: redis.NewScript(lua.LockReleaseScript),
		capacity:   capacity,
		refillSec:  refillPerSec,
		nowFn:      time.Now,
	}
}

// SetClock overrides the clock (for deterministic unit tests).
func (g *RedisGate) SetClock(fn func() time.Time) {
	if fn != nil {
		g.nowFn = fn
	}
}

// L2Key builds the versioned Redis exact cache key to eliminate write-after-invalidate races.
func L2Key(corpusVersion int64, canonicalHash string) string {
	return fmt.Sprintf("v%d:promoted:%s", corpusVersion, canonicalHash)
}

// AllowAndLookupL2 executes token_bucket_and_cache.lua in one Redis round trip.
// Returns (allowed, remainingTokensOrRetryAfterMS, cachedEntryOrNil, err).
func (g *RedisGate) AllowAndLookupL2(ctx context.Context, clientHMAC string, corpusVersion int64, canonicalHash string) (bool, int64, *model.FAQEntry, error) {
	if g.rdb == nil {
		return true, int64(g.capacity), nil, ErrRedisUnavailable
	}
	rlKey := "rl:" + clientHMAC
	cacheKey := L2Key(corpusVersion, canonicalHash)
	nowMS := g.nowFn().UnixMilli()

	raw, err := g.rlCacheLua.Run(ctx, g.rdb, []string{rlKey, cacheKey}, nowMS, g.capacity, g.refillSec, 1, RateLimitWindowMS).Slice()
	if err != nil {
		return true, int64(g.capacity), nil, fmt.Errorf("%w: %v", ErrRedisUnavailable, err)
	}
	if len(raw) < 3 {
		return true, int64(g.capacity), nil, fmt.Errorf("%w: malformed lua reply length %d", ErrRedisUnavailable, len(raw))
	}

	allowedInt, ok := toInt64(raw[0])
	if !ok {
		return true, int64(g.capacity), nil, fmt.Errorf("%w: malformed allowed flag", ErrRedisUnavailable)
	}
	metricVal, _ := toInt64(raw[1])
	if allowedInt == 0 {
		return false, metricVal, nil, nil
	}

	if raw[2] == nil {
		return true, metricVal, nil, nil
	}
	payload, ok := raw[2].(string)
	if !ok || payload == "" {
		return true, metricVal, nil, nil
	}

	var entry model.FAQEntry
	if err := json.Unmarshal([]byte(payload), &entry); err != nil {
		// Treat corrupted cache payload as a miss so fresh data overwrites it.
		return true, metricVal, nil, nil
	}
	if entry.CorpusVersion != corpusVersion {
		return true, metricVal, nil, nil
	}
	return true, metricVal, &entry, nil
}

// SetL2 writes a versioned FAQEntry into Redis.
func (g *RedisGate) SetL2(ctx context.Context, entry model.FAQEntry, ttl time.Duration) error {
	if g.rdb == nil {
		return ErrRedisUnavailable
	}
	if ttl <= 0 {
		ttl = DefaultL2TTL
	}
	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	return g.rdb.Set(ctx, L2Key(entry.CorpusVersion, entry.CanonicalHash), data, ttl).Err()
}

// AcquireLock attempts to acquire a short-TTL owner-token lock for cross-replica coalescing.
func (g *RedisGate) AcquireLock(ctx context.Context, canonicalHash string, ttl time.Duration) (string, bool, error) {
	if g.rdb == nil {
		return "", false, ErrRedisUnavailable
	}
	owner := uuid.NewString()
	ok, err := g.rdb.SetNX(ctx, "lock:sf:"+canonicalHash, owner, ttl).Result()
	if err != nil {
		return "", false, fmt.Errorf("%w: %v", ErrRedisUnavailable, err)
	}
	if !ok {
		return "", false, nil
	}
	return owner, true, nil
}

// ReleaseLock releases the distributed lock only if ownerToken still matches.
func (g *RedisGate) ReleaseLock(ctx context.Context, canonicalHash, ownerToken string) (bool, error) {
	if g.rdb == nil {
		return false, ErrRedisUnavailable
	}
	if ownerToken == "" {
		return false, nil
	}
	res, err := g.lockRelLua.Run(ctx, g.rdb, []string{"lock:sf:" + canonicalHash}, ownerToken).Int64()
	if err != nil {
		return false, fmt.Errorf("%w: %v", ErrRedisUnavailable, err)
	}
	return res == 1, nil
}

// PublishCacheEvent emits a fast latency-hint message over Redis Pub/Sub.
// Durability is always backed by Postgres hydration, never Pub/Sub alone.
func (g *RedisGate) PublishCacheEvent(ctx context.Context, msg string) error {
	if g.rdb == nil {
		return ErrRedisUnavailable
	}
	return g.rdb.Publish(ctx, CacheEventsChannel, msg).Err()
}

// Ping verifies Redis connectivity.
func (g *RedisGate) Ping(ctx context.Context) error {
	if g.rdb == nil {
		return ErrRedisUnavailable
	}
	return g.rdb.Ping(ctx).Err()
}

func toInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case uint64:
		return int64(n), true
	case float64:
		return int64(n), true
	default:
		return 0, false
	}
}
