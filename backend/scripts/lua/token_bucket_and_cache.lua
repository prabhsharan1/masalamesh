-- Single-round-trip Token Bucket rate limiter + versioned L2 exact cache GET.
-- Minimizes Upstash Redis command burn (1 EVALSHA per L1 miss).
--
-- KEYS[1]: rl:<client_hmac>
-- KEYS[2]: v<corpus_version>:promoted:<canonical_hash>
--
-- ARGV[1]: now_ms (number)
-- ARGV[2]: capacity (number)
-- ARGV[3]: refill_per_sec (number)
-- ARGV[4]: cost (number)
-- ARGV[5]: rl_ttl_ms (number)
--
-- Returns:
--   Allowed:      { 1, remaining_tokens_int, cached_json_or_false }
--   Rate limited: { 0, retry_after_ms_int,   false }

local rl_key     = KEYS[1]
local cache_key  = KEYS[2]

local now_ms         = tonumber(ARGV[1])
local capacity       = tonumber(ARGV[2])
local refill_per_sec = tonumber(ARGV[3])
local cost           = tonumber(ARGV[4])
local rl_ttl_ms      = tonumber(ARGV[5])

local state = redis.call('HMGET', rl_key, 'tokens', 'ts')
local tokens = tonumber(state[1])
local last_ts = tonumber(state[2])

if tokens == nil or last_ts == nil then
    tokens = capacity
    last_ts = now_ms
else
    local elapsed_ms = math.max(0, now_ms - last_ts)
    local refill = (elapsed_ms / 1000.0) * refill_per_sec
    tokens = math.min(capacity, tokens + refill)
    last_ts = now_ms
end

if tokens < cost then
    local deficit = cost - tokens
    local retry_after_ms = rl_ttl_ms
    if refill_per_sec > 0 then
        retry_after_ms = math.ceil((deficit / refill_per_sec) * 1000.0)
    end
    redis.call('HSET', rl_key, 'tokens', tostring(tokens), 'ts', tostring(last_ts))
    redis.call('PEXPIRE', rl_key, rl_ttl_ms)
    return { 0, retry_after_ms, false }
end

tokens = tokens - cost
redis.call('HSET', rl_key, 'tokens', tostring(tokens), 'ts', tostring(last_ts))
redis.call('PEXPIRE', rl_key, rl_ttl_ms)

local cached = redis.call('GET', cache_key)
if not cached then
    cached = false
end

return { 1, math.floor(tokens), cached }
