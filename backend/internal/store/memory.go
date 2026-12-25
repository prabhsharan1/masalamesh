package store

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/prabhsharan1/masalamesh/backend/internal/model"
)

// MemoryStore is a concurrency-safe in-memory implementation of model.FAQStore
// and model.ReservationStore used for unit/race tests and DB-less dev mode.
type MemoryStore struct {
	mu            sync.RWMutex
	corpusVersion int64
	faqs          map[string]model.FAQEntry
	reservations  map[string]model.Reservation
	failNextUp    bool
}

// NewMemoryStore initializes a MemoryStore pinned to initialVersion.
func NewMemoryStore(initialVersion int64) *MemoryStore {
	if initialVersion < 1 {
		initialVersion = 1
	}
	return &MemoryStore{
		corpusVersion: initialVersion,
		faqs:          make(map[string]model.FAQEntry),
		reservations:  make(map[string]model.Reservation),
	}
}

// SetFailNextUpsert forces the next UpsertPromotedFAQ call to fail (for replay tests).
func (m *MemoryStore) SetFailNextUpsert(fail bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.failNextUp = fail
}

func (m *MemoryStore) GetCorpusVersion(_ context.Context) (int64, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.corpusVersion, nil
}

func (m *MemoryStore) BumpCorpusVersion(_ context.Context) (int64, int64, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	prev := m.corpusVersion
	next := prev + 1
	m.corpusVersion = next
	var invalidated int64
	for _, f := range m.faqs {
		if f.CorpusVersion == prev {
			invalidated++
		}
	}
	return prev, next, invalidated, nil
}

func (m *MemoryStore) ListPromotedByVersion(_ context.Context, version int64) ([]model.FAQEntry, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]model.FAQEntry, 0, len(m.faqs))
	for _, f := range m.faqs {
		if f.CorpusVersion == version {
			out = append(out, f)
		}
	}
	return out, nil
}

func (m *MemoryStore) UpsertPromotedFAQ(_ context.Context, entry model.FAQEntry) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failNextUp {
		m.failNextUp = false
		return false, context.DeadlineExceeded
	}
	if existing, exists := m.faqs[entry.ClusterID]; exists {
		// Same version: idempotent no-op. Newer corpus_version: supersede (mirrors the Postgres
		// ON CONFLICT DO UPDATE ... WHERE old.corpus_version < new.corpus_version).
		if existing.CorpusVersion >= entry.CorpusVersion {
			return false, nil
		}
	}
	entry.Promoted = true
	if entry.PromotedAt.IsZero() {
		entry.PromotedAt = time.Now().UTC()
	}
	m.faqs[entry.ClusterID] = entry
	return true, nil
}

func (m *MemoryStore) IncrementHitCount(_ context.Context, clusterID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if f, ok := m.faqs[clusterID]; ok {
		f.HitCount++
		m.faqs[clusterID] = f
	}
	return nil
}

func (m *MemoryStore) CreateOrReplayReservation(
	_ context.Context,
	key, guestName string,
	partySize int,
	slotTS time.Time,
	dietaryNotes string,
) (model.Reservation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if existing, ok := m.reservations[key]; ok {
		existing.Replayed = true
		return existing, nil
	}
	res := model.Reservation{
		ReservationID:  uuid.NewString(),
		IdempotencyKey: key,
		Replayed:       false,
		Status:         "CONFIRMED",
		GuestName:      guestName,
		PartySize:      partySize,
		SlotTS:         slotTS.UTC(),
		DietaryNotes:   dietaryNotes,
		CreatedAt:      time.Now().UTC(),
	}
	m.reservations[key] = res
	return res, nil
}

// FAQCount returns total promoted FAQs stored (for assertions in tests).
func (m *MemoryStore) FAQCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.faqs)
}

// ReservationCount returns total unique reservations stored (for idempotency tests).
func (m *MemoryStore) ReservationCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.reservations)
}
