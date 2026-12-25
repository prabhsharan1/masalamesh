package lua

import _ "embed"

// TokenBucketAndCacheScript atomically checks the token bucket and reads the
// versioned L2 exact cache key in a single Redis round trip.
//
//go:embed token_bucket_and_cache.lua
var TokenBucketAndCacheScript string

// DistinctIPPromoteScript tracks distinct salted client HMAC digests in a
// bounded Redis Set with a per-key CSPRNG salt and atomically enqueues a
// durable promotion event onto promo:stream once the threshold is reached.
//
//go:embed distinct_ip_promote.lua
var DistinctIPPromoteScript string

// LockReleaseScript performs a safe compare-and-delete release for owner-token
// Redis locks so an expired replica cannot delete another replica's lock.
//
//go:embed lock_release.lua
var LockReleaseScript string
