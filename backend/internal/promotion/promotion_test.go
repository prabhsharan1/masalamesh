package promotion

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/prabhsharan1/masalamesh/backend/internal/cache"
	"github.com/prabhsharan1/masalamesh/backend/internal/model"
	"github.com/prabhsharan1/masalamesh/backend/internal/store"
)

func TestDistinctIPPromoteLua_SameIPAndThresholdCap(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer func() { _ = rdb.Close() }()

	tracker := NewTracker(rdb, 30)
	ctx := context.Background()

	candidate := model.FAQEntry{
		ClusterID:      "cl_hours",
		CanonicalHash:  "hash_hours",
		CanonicalQuery: "What are your Sunday hours?",
		Answer:         "Sunday 12:00 PM - 9:30 PM",
		SourceChunkIDs: []string{"policy:hours"},
		CorpusVersion:  1,
	}

	// Same IP hitting 35 times MUST count as 1 distinct IP (never promotes!).
	for i := 0; i < 35; i++ {
		p, err := tracker.Record(ctx, RecordOptions{
			ClientHMAC:    "same_hmac",
			ClusterID:     "cl_hours",
			CanonicalHash: "hash_hours",
			CorpusVersion: 1,
			Threshold:     30,
			Cap:           31,
			Candidate:     candidate,
		})
		if err != nil {
			t.Fatalf("Record same IP iter %d: %v", i, err)
		}
		if p.Current != 1 || p.Promoted || p.JustEnqueued {
			t.Fatalf("iter %d expected current=1 promoted=false, got %+v", i, p)
		}
	}

	// Now send 29 more distinct IPs (total 30) -> EXACTLY ONE stream enqueue at #30.
	enqueuedCount := 0
	for i := 2; i <= 35; i++ {
		p, err := tracker.Record(ctx, RecordOptions{
			ClientHMAC:    fmt.Sprintf("hmac_%d", i),
			ClusterID:     "cl_hours",
			CanonicalHash: "hash_hours",
			CorpusVersion: 1,
			Threshold:     30,
			Cap:           31,
			Candidate:     candidate,
		})
		if err != nil {
			t.Fatalf("Record distinct IP %d: %v", i, err)
		}
		if p.JustEnqueued {
			enqueuedCount++
		}
		if i == 30 && (!p.Promoted || !p.JustEnqueued || p.Current != 30) {
			t.Fatalf("expected promotion on #30, got %+v", p)
		}
		if p.Current > 31 {
			t.Fatalf("set cardinality exceeded cap 31: got %d", p.Current)
		}
	}
	if enqueuedCount != 1 {
		t.Fatalf("expected exactly 1 XADD enqueue, got %d", enqueuedCount)
	}

	// Verify per-key salt key exists with matching TTL window.
	saltTTL := mr.TTL("salt:q:cl_hours:v1")
	ipsetTTL := mr.TTL("ipset:q:cl_hours:v1")
	if saltTTL <= 0 || ipsetTTL <= 0 {
		t.Fatalf("expected positive TTL on salt & ipset, got salt=%v ipset=%v", saltTTL, ipsetTTL)
	}
	if streamLen, _ := rdb.XLen(ctx, DefaultStreamName).Result(); streamLen != 1 {
		t.Fatalf("expected promo:stream length 1, got %d", streamLen)
	}
}

func TestWorker_CrashBeforeXACKReplaysSafely(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer func() { _ = rdb.Close() }()

	mem := store.NewMemoryStore(1)
	l1 := cache.NewL1Cache(1, 100, 100)
	gate := cache.NewRedisGate(rdb, 20, 1)
	tracker := NewTracker(rdb, 3)
	ctx := context.Background()

	candidate := model.FAQEntry{
		ClusterID:      "cl_replay",
		CanonicalHash:  "hash_replay",
		CanonicalQuery: "Are you halal?",
		Answer:         "All chicken and lamb are 100% Zabiha Halal.",
		SourceChunkIDs: []string{"policy:halal_certification"},
		CorpusVersion:  1,
	}
	for i := 1; i <= 3; i++ {
		if _, err := tracker.Record(ctx, RecordOptions{
			ClientHMAC:    fmt.Sprintf("ip_%d", i),
			ClusterID:     "cl_replay",
			CanonicalHash: "hash_replay",
			CorpusVersion: 1,
			Threshold:     3,
			Cap:           4,
			Candidate:     candidate,
		}); err != nil {
			t.Fatalf("Record %d: %v", i, err)
		}
	}

	// Force Postgres failure on first attempt: message MUST NOT be ACKed.
	mem.SetFailNextUpsert(true)
	worker := NewWorker(rdb, mem, l1, gate, "worker-1", nil, nil)
	if count, err := worker.ProcessOnce(ctx, 10*time.Millisecond); err == nil || count != 0 {
		t.Fatalf("expected failure and 0 processed on DB outage, got count=%d err=%v", count, err)
	}
	if mem.FAQCount() != 0 {
		t.Fatal("expected 0 DB rows after failed upsert")
	}
	pending, err := rdb.XPending(ctx, DefaultStreamName, DefaultConsumerGroup).Result()
	if err != nil || pending.Count != 1 {
		t.Fatalf("expected 1 pending un-ACKed message, got %+v err=%v", pending, err)
	}

	// Second attempt succeeds: message replayed from PEL, persisted, warmed in L1, ACKed.
	if count, err := worker.ProcessOnce(ctx, 10*time.Millisecond); err != nil || count != 1 {
		t.Fatalf("expected 1 processed on replay, got count=%d err=%v", count, err)
	}
	if mem.FAQCount() != 1 {
		t.Fatalf("expected 1 DB row after replay, got %d", mem.FAQCount())
	}
	if hit, ok := l1.LookupExact("hash_replay"); !ok || !hit.Promoted {
		t.Fatalf("expected promoted FAQ warmed in L1, got ok=%v hit=%+v", ok, hit)
	}
	pending, err = rdb.XPending(ctx, DefaultStreamName, DefaultConsumerGroup).Result()
	if err != nil || pending.Count != 0 {
		t.Fatalf("expected 0 pending after XACK, got %+v err=%v", pending, err)
	}
}

// Regression: after an admin corpus invalidation (v1 -> v2) the SAME question must be able to
// re-earn promotion. Previously the unversioned queued:q key (24h TTL) and a DO NOTHING upsert
// on cluster_id silently dropped every v2 promotion.
func TestRePromotionAfterCorpusVersionBump(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer func() { _ = rdb.Close() }()

	tracker := NewTracker(rdb, 3)
	mem := store.NewMemoryStore(1)
	ctx := context.Background()

	promoteAt := func(ver int64, ipPrefix string) Progress {
		var last Progress
		for i := 1; i <= 3; i++ {
			p, err := tracker.Record(ctx, RecordOptions{
				ClientHMAC:    fmt.Sprintf("%s_%d", ipPrefix, i),
				ClusterID:     "cl_reprom",
				CanonicalHash: "hash_reprom",
				CorpusVersion: ver,
				Threshold:     3,
				Cap:           4,
				Candidate: model.FAQEntry{
					Answer:         fmt.Sprintf("answer for v%d", ver),
					SourceChunkIDs: []string{"policy:hours"},
				},
			})
			if err != nil {
				t.Fatalf("Record v%d: %v", ver, err)
			}
			last = p
		}
		return last
	}

	if p := promoteAt(1, "a"); !p.Promoted || p.Current != 3 {
		t.Fatalf("v1 promotion expected, got %+v", p)
	}
	if p := promoteAt(2, "b"); !p.Promoted || p.Current != 3 {
		t.Fatalf("v2 must re-promote independently (version-scoped keys), got %+v", p)
	}
	if n, _ := rdb.XLen(ctx, DefaultStreamName).Result(); n != 2 {
		t.Fatalf("expected one stream event per version (2), got %d", n)
	}

	// Store layer: same version is idempotent, newer version supersedes.
	e1 := model.FAQEntry{ClusterID: "cl_reprom", CanonicalHash: "hash_reprom", Answer: "v1", CorpusVersion: 1, SourceChunkIDs: []string{"x"}}
	e2 := e1
	e2.Answer, e2.CorpusVersion = "v2", 2
	if ins, _ := mem.UpsertPromotedFAQ(ctx, e1); !ins {
		t.Fatal("first v1 upsert should insert")
	}
	if ins, _ := mem.UpsertPromotedFAQ(ctx, e1); ins {
		t.Fatal("duplicate v1 upsert must be a no-op")
	}
	if ins, _ := mem.UpsertPromotedFAQ(ctx, e2); !ins {
		t.Fatal("v2 upsert must supersede v1")
	}
	got, _ := mem.ListPromotedByVersion(ctx, 2)
	if len(got) != 1 || got[0].Answer != "v2" {
		t.Fatalf("expected superseded v2 row, got %+v", got)
	}
}
