package model

import (
	"context"
	"time"
)

// CacheTier enumerates the exact response provenance values defined in docs/SPEC.md.
type CacheTier string

const (
	TierL1Exact          CacheTier = "L1_EXACT"
	TierL1Semantic       CacheTier = "L1_SEMANTIC"
	TierL2Redis          CacheTier = "L2_REDIS"
	TierGuardrailRefusal CacheTier = "GUARDRAIL_REFUSAL"
	TierLLMLive          CacheTier = "LLM_LIVE"
	TierCircuitFallback  CacheTier = "CIRCUIT_FALLBACK"
)

// AllCacheTiers lists every valid CacheTier value for metrics and tests.
var AllCacheTiers = []CacheTier{
	TierL1Exact,
	TierL1Semantic,
	TierL2Redis,
	TierGuardrailRefusal,
	TierLLMLive,
	TierCircuitFallback,
}

// FAQEntry represents a cached or promoted FAQ shared across L1, L2, and Postgres.
type FAQEntry struct {
	ClusterID       string    `json:"cluster_id"`
	CanonicalHash   string    `json:"canonical_hash"`
	CanonicalQuery  string    `json:"canonical_query"`
	NormalizedText  string    `json:"normalized_text"`
	Answer          string    `json:"answer"`
	DietaryFacets   []string  `json:"dietary_facets"`
	DishIDs         []string  `json:"dish_ids"`
	SourceChunkIDs  []string  `json:"source_chunk_ids"`
	CorpusVersion   int64     `json:"corpus_version"`
	Embedding       []float32 `json:"embedding,omitempty"`
	DistinctIPCount int       `json:"distinct_ip_count"`
	HitCount        int64     `json:"hit_count,omitempty"`
	Promoted        bool      `json:"promoted"`
	PromotedAt      time.Time `json:"promoted_at,omitempty"`
}

// Reservation represents an idempotent table booking.
type Reservation struct {
	ReservationID  string    `json:"reservation_id"`
	IdempotencyKey string    `json:"idempotency_key"`
	Replayed       bool      `json:"replayed"`
	Status         string    `json:"status"`
	GuestName      string    `json:"guest_name"`
	PartySize      int       `json:"party_size"`
	SlotTS         time.Time `json:"slot_ts"`
	DietaryNotes   string    `json:"dietary_notes"`
	CreatedAt      time.Time `json:"created_at,omitempty"`
}

// TelemetryEvent is streamed over GET /v1/telemetry/stream (SSE).
type TelemetryEvent struct {
	TS                  string    `json:"ts"`
	ReplicaID           string    `json:"replica_id"`
	Type                string    `json:"type"`
	CacheTier           CacheTier `json:"cache_tier,omitempty"`
	QueryLabel          string    `json:"query_label,omitempty"`
	LatencyMS           float64   `json:"latency_ms"`
	TokensSaved         int       `json:"tokens_saved"`
	DistinctIPCurrent   int       `json:"distinct_ip_current"`
	DistinctIPThreshold int       `json:"distinct_ip_threshold"`
	Promoted            bool      `json:"promoted"`
	Simulated           bool      `json:"simulated"`
}

// FAQStore is implemented by PostgresStore and MemoryStore.
type FAQStore interface {
	GetCorpusVersion(ctx context.Context) (int64, error)
	BumpCorpusVersion(ctx context.Context) (prev int64, next int64, invalidated int64, err error)
	ListPromotedByVersion(ctx context.Context, version int64) ([]FAQEntry, error)
	UpsertPromotedFAQ(ctx context.Context, entry FAQEntry) (inserted bool, err error)
	IncrementHitCount(ctx context.Context, clusterID string) error
}

// ReservationStore is implemented by PostgresStore and MemoryStore.
type ReservationStore interface {
	CreateOrReplayReservation(ctx context.Context, key, guestName string, partySize int, slotTS time.Time, dietaryNotes string) (Reservation, error)
}
