package cache

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/prabhsharan1/masalamesh/backend/internal/model"
)

func makeUnitVec(dim, hotIdx int) []float32 {
	v := make([]float32, dim)
	v[hotIdx] = 1.0
	return v
}

func TestL1_VersionIsolationAndWriteAfterInvalidate(t *testing.T) {
	l1 := NewL1Cache(1, 2, 10)
	e1 := model.FAQEntry{ClusterID: "c1", CanonicalHash: "h1", Answer: "v1-answer", CorpusVersion: 1}
	if !l1.Put(e1) {
		t.Fatal("expected Put for v1 to succeed")
	}
	if got, ok := l1.LookupExact("h1"); !ok || got.Answer != "v1-answer" {
		t.Fatalf("expected v1 hit, got ok=%v entry=%+v", ok, got)
	}

	// Simulate admin bump to corpus_version=2 while an older v1 request finishes late.
	l1.SetCorpusVersion(2)
	if _, ok := l1.LookupExact("h1"); ok {
		t.Fatal("expected v1 entry purged after version bump")
	}
	if l1.Put(e1) {
		t.Fatal("stale v1 write-after-invalidate MUST be rejected")
	}

	// Verify LRU capacity bound of 2.
	l1.Put(model.FAQEntry{ClusterID: "c2", CanonicalHash: "h2", Answer: "a2", CorpusVersion: 2})
	l1.Put(model.FAQEntry{ClusterID: "c3", CanonicalHash: "h3", Answer: "a3", CorpusVersion: 2})
	l1.LookupExact("h2") // touch h2 so h3 becomes LRU
	l1.Put(model.FAQEntry{ClusterID: "c4", CanonicalHash: "h4", Answer: "a4", CorpusVersion: 2})
	if _, ok := l1.LookupExact("h3"); ok {
		t.Fatal("expected h3 evicted by LRU")
	}
	if _, ok := l1.LookupExact("h2"); !ok {
		t.Fatal("expected h2 retained after touch")
	}
}

func TestL1_SemanticDietaryCollisionEvalSuite(t *testing.T) {
	l1 := NewL1Cache(1, 100, 100)
	vec := makeUnitVec(384, 7)

	// Seed a promoted FAQ specifically for nut-free Paneer Tikka.
	l1.Put(model.FAQEntry{
		ClusterID:      "cl_paneer_nuts",
		CanonicalHash:  "hash_nuts",
		CanonicalQuery: "Does paneer tikka contain nuts?",
		Answer:         "No, Paneer Tikka is nut-free.",
		DietaryFacets:  []string{"allergen:nuts"},
		DishIDs:        []string{"paneer_tikka"},
		SourceChunkIDs: []string{"dish:paneer_tikka"},
		CorpusVersion:  1,
		Embedding:      vec,
		Promoted:       true,
	})

	// Exact same embedding (cosine=1.0) MUST be blocked when dietary facet differs!
	collisionCases := []struct {
		name   string
		facets []string
		dishes []string
	}{
		{"nuts vs dairy", []string{"allergen:dairy"}, []string{"paneer_tikka"}},
		{"jain vs vegan", []string{"diet:vegan"}, []string{"paneer_tikka"}},
		{"gluten vs nuts", []string{"allergen:gluten"}, []string{"paneer_tikka"}},
		{"same facet different dish", []string{"allergen:nuts"}, []string{"malai_kofta"}},
		{"missing facet", []string{}, []string{"paneer_tikka"}},
	}
	for _, tc := range collisionCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, score, hit, blocked := l1.LookupSemantic(vec, tc.facets, tc.dishes); hit || !blocked || score < 0.99 {
				t.Fatalf("expected collision blocked! got hit=%v blocked=%v score=%v", hit, blocked, score)
			}
		})
	}

	// Matching symbolic sets MUST hit.
	hitEntry, score, hit, blocked := l1.LookupSemantic(vec, []string{"allergen:nuts"}, []string{"paneer_tikka"})
	if !hit || blocked || score < 0.99 || hitEntry.ClusterID != "cl_paneer_nuts" {
		t.Fatalf("expected semantic hit, got hit=%v blocked=%v score=%v entry=%+v", hit, blocked, score, hitEntry)
	}
}

func TestRedisGate_TokenBucketAndCacheLua(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer func() { _ = rdb.Close() }()

	gate := NewRedisGate(rdb, 2, 1.0)
	now := time.Unix(1700000000, 0)
	gate.SetClock(func() time.Time { return now })
	ctx := context.Background()

	// Seed v1 L2 cache entry.
	seed := model.FAQEntry{
		ClusterID:     "cl_1",
		CanonicalHash: "h_sun",
		Answer:        "Sunday 12:00 PM - 9:30 PM",
		CorpusVersion: 1,
		Promoted:      true,
	}
	if err := gate.SetL2(ctx, seed, time.Hour); err != nil {
		t.Fatalf("SetL2: %v", err)
	}

	// Request 1: allowed + L2 HIT.
	allowed, rem, hit, err := gate.AllowAndLookupL2(ctx, "hmac_a", 1, "h_sun")
	if err != nil || !allowed || rem != 1 || hit == nil || hit.Answer != seed.Answer {
		t.Fatalf("req1 unexpected: allowed=%v rem=%d hit=%+v err=%v", allowed, rem, hit, err)
	}
	// Request 2: version 2 misses v1 entry!
	allowed, rem, hit, err = gate.AllowAndLookupL2(ctx, "hmac_a", 2, "h_sun")
	if err != nil || !allowed || rem != 0 || hit != nil {
		t.Fatalf("req2 unexpected: allowed=%v rem=%d hit=%+v err=%v", allowed, rem, hit, err)
	}
	// Request 3: bucket exhausted -> denied with retryAfterMS > 0.
	allowed, retryMS, _, err := gate.AllowAndLookupL2(ctx, "hmac_a", 1, "h_sun")
	if err != nil || allowed || retryMS <= 0 {
		t.Fatalf("req3 expected rate limit: allowed=%v retryMS=%d err=%v", allowed, retryMS, err)
	}
	// Advance clock by 2 seconds -> refills and allows again.
	now = now.Add(2 * time.Second)
	allowed, _, _, err = gate.AllowAndLookupL2(ctx, "hmac_a", 1, "h_sun")
	if err != nil || !allowed {
		t.Fatalf("req4 expected refill allow: allowed=%v err=%v", allowed, err)
	}
}

func TestRedisGate_LockReleasePreventsStealing(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer func() { _ = rdb.Close() }()

	gate := NewRedisGate(rdb, 10, 1.0)
	ctx := context.Background()

	ownerA, ok, err := gate.AcquireLock(ctx, "h_lock", 5*time.Second)
	if err != nil || !ok {
		t.Fatalf("acquire A failed: ok=%v err=%v", ok, err)
	}
	// Wrong owner cannot delete A's lock.
	released, err := gate.ReleaseLock(ctx, "h_lock", "wrong-owner-uuid")
	if err != nil || released {
		t.Fatalf("expected wrong owner release=false, got released=%v err=%v", released, err)
	}
	// Real owner succeeds.
	released, err = gate.ReleaseLock(ctx, "h_lock", ownerA)
	if err != nil || !released {
		t.Fatalf("expected real owner release=true, got released=%v err=%v", released, err)
	}
}

func TestCoalescer_50GoroutinesExecuteOnce(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer func() { _ = rdb.Close() }()

	gate := NewRedisGate(rdb, 100, 10)
	c := NewCoalescer(gate, 5*time.Second)

	var calls atomic.Int32
	var sharedCount atomic.Int32
	var wg sync.WaitGroup
	const workers = 50
	start := make(chan struct{})

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			<-start
			val, shared, err := c.Do(context.Background(), 1, "hot-key", func(_ context.Context) (any, error) {
				calls.Add(1)
				time.Sleep(40 * time.Millisecond)
				return "single-result", nil
			})
			if err != nil || val.(string) != "single-result" {
				t.Errorf("worker %d unexpected val=%v err=%v", id, val, err)
			}
			if shared {
				sharedCount.Add(1)
			}
		}(i)
	}
	close(start)
	wg.Wait()

	if got := calls.Load(); got != 1 {
		t.Fatalf("expected exactly 1 underlying call across %d goroutines, got %d", workers, got)
	}
	if sharedCount.Load() == 0 {
		t.Fatal("expected at least one caller to receive shared=true")
	}
	// Confirm lock was released cleanly via lock_release.lua.
	exists, _ := rdb.Exists(context.Background(), fmt.Sprintf("lock:sf:v1:hot-key")).Result()
	if exists != 0 {
		t.Fatal("expected distributed lock released after completion")
	}
}

func TestCoalescer_FirstCallerCancelDoesNotAbortWaiters(t *testing.T) {
	c := NewCoalescer(nil, 5*time.Second)
	ctx1, cancel1 := context.WithCancel(context.Background())

	errCh := make(chan error, 2)
	started := make(chan struct{})

	go func() {
		_, _, err := c.Do(ctx1, 1, "cancel-key", func(execCtx context.Context) (any, error) {
			close(started)
			time.Sleep(40 * time.Millisecond)
			if execCtx.Err() != nil {
				return nil, execCtx.Err()
			}
			return "ok", nil
		})
		errCh <- err
	}()

	<-started
	cancel1() // Caller #1 disconnects mid-flight!

	go func() {
		val, _, err := c.Do(context.Background(), 1, "cancel-key", func(_ context.Context) (any, error) {
			return "should-not-run", nil
		})
		if err == nil && val.(string) != "ok" {
			err = fmt.Errorf("unexpected val %v", val)
		}
		errCh <- err
	}()

	for i := 0; i < 2; i++ {
		if err := <-errCh; err != nil {
			t.Fatalf("expected detached coalescer execution to succeed, got err=%v", err)
		}
	}
}
