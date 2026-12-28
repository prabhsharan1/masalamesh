package model

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var (
	ErrReservationNotFound = errors.New("ErrReservationNotFound")
	ErrPhoneMismatch       = errors.New("ErrPhoneMismatch")
	ErrWaitlistNotReady    = errors.New("ErrWaitlistNotReady")
)

// SlotFullError is returned when a booking or modification exceeds per-slot seat capacity.
type SlotFullError struct {
	Capacity       int
	BookedSeats    int
	AvailableSeats int
}

func (e *SlotFullError) Error() string {
	return fmt.Sprintf("this seating time is full (%d/%d seats booked, %d available); join the waitlist to be notified when a table opens", e.BookedSeats, e.Capacity, e.AvailableSeats)
}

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

// Reservation represents an idempotent, phone-verified table booking.
type Reservation struct {
	ReservationID    string    `json:"reservation_id"`
	IdempotencyKey   string    `json:"idempotency_key"`
	VerificationCode string    `json:"verification_code"`
	Replayed         bool      `json:"replayed"`
	Status           string    `json:"status"`
	GuestName        string    `json:"guest_name"`
	PhoneNumber      string    `json:"phone_number"`
	PartySize        int       `json:"party_size"`
	SlotTS           time.Time `json:"slot_ts"`
	DietaryNotes     string    `json:"dietary_notes"`
	CreatedAt        time.Time `json:"created_at,omitempty"`
}

// WaitlistEntry represents a queued guest waiting for a seat to open in a full slot.
type WaitlistEntry struct {
	WaitlistID       string     `json:"waitlist_id"`
	VerificationCode string     `json:"verification_code"`
	GuestName        string     `json:"guest_name"`
	PhoneNumber      string     `json:"phone_number"`
	PartySize        int        `json:"party_size"`
	SlotTS           time.Time  `json:"slot_ts"`
	DietaryNotes     string     `json:"dietary_notes"`
	Status           string     `json:"status"` // WAITING | NOTIFIED | CLAIMED | CANCELLED
	Position         int        `json:"position"`
	NotifiedAt       *time.Time `json:"notified_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
}

// SMSNotification represents a verification or waitlist-availability message.
type SMSNotification struct {
	NotificationID   string    `json:"notification_id"`
	PhoneNumber      string    `json:"phone_number"`
	VerificationCode string    `json:"verification_code"`
	Kind             string    `json:"kind"` // RESERVATION_CONFIRMED | RESERVATION_MODIFIED | RESERVATION_CANCELLED | WAITLIST_JOINED | WAITLIST_AVAILABLE | WAITLIST_CLAIMED
	Message          string    `json:"message"`
	DeliveryMode     string    `json:"delivery_mode"` // IN_APP_SIMULATED | TWILIO_SMS
	CreatedAt        time.Time `json:"created_at"`
}

// SlotAvailability reports real-time seat capacity and waitlist depth for a seating slot.
type SlotAvailability struct {
	SlotTS         time.Time `json:"slot_ts"`
	Capacity       int       `json:"capacity"`
	BookedSeats    int       `json:"booked_seats"`
	AvailableSeats int       `json:"available_seats"`
	WaitlistCount  int       `json:"waitlist_count"`
	IsFull         bool      `json:"is_full"`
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
	CreateOrReplayReservation(ctx context.Context, key, guestName, phoneNumber string, partySize int, slotTS time.Time, dietaryNotes string, maxCapacity int) (Reservation, error)
	GetSlotAvailability(ctx context.Context, slotTS time.Time, maxCapacity int) (SlotAvailability, error)
	CancelReservation(ctx context.Context, verificationCode, phoneNumber string, maxCapacity int) (cancelled Reservation, promoted []WaitlistEntry, notifications []SMSNotification, err error)
	ModifyReservation(ctx context.Context, verificationCode, phoneNumber string, newSlotTS *time.Time, newPartySize *int, newDietaryNotes *string, maxCapacity int) (updated Reservation, promoted []WaitlistEntry, notifications []SMSNotification, err error)
	JoinWaitlist(ctx context.Context, guestName, phoneNumber string, partySize int, slotTS time.Time, dietaryNotes string) (WaitlistEntry, SMSNotification, error)
	ClaimWaitlist(ctx context.Context, verificationCode, phoneNumber string, maxCapacity int) (Reservation, SMSNotification, error)
	LookupByPhone(ctx context.Context, phoneNumber, verificationCode string) ([]Reservation, []WaitlistEntry, []SMSNotification, error)
}
