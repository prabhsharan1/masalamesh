-- Safe compare-and-delete release for owner-token Redis locks.
-- Prevents an expired slow replica from deleting another replica's newly acquired lock.
--
-- KEYS[1]: lock:sf:<canonical_hash>
-- ARGV[1]: owner_uuid
--
-- Returns: 1 if released by owner, 0 otherwise.

if redis.call('GET', KEYS[1]) == ARGV[1] then
    return redis.call('DEL', KEYS[1])
end
return 0
