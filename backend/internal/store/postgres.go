package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/prabhsharan1/masalamesh/backend/internal/corpus"
	"github.com/prabhsharan1/masalamesh/backend/internal/model"
	"github.com/prabhsharan1/masalamesh/backend/internal/rag"
)

// PostgresStore implements model.FAQStore, model.ReservationStore, and rag.ChunkStore
// using 100% parameterized SQL via pgxpool.
type PostgresStore struct {
	pool *pgxpool.Pool
}

// NewPostgresStore connects to PostgreSQL with bounded pool settings sized for
// Neon free tier and Render 512 MB containers.
func NewPostgresStore(ctx context.Context, databaseURL string) (*PostgresStore, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("postgres: parse config: %w", err)
	}
	cfg.MaxConns = 8
	cfg.MinConns = 1
	cfg.MaxConnIdleTime = 3 * time.Minute
	cfg.ConnConfig.ConnectTimeout = 5 * time.Second

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("postgres: connect: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres: ping: %w", err)
	}
	s := &PostgresStore{pool: pool}
	if err := s.EnsureReservationSchema(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres: ensure reservation schema: %w", err)
	}
	return s, nil
}

// EnsureReservationSchema applies idempotent DDL for phone verification, per-slot capacity,
// waitlist, and in-app SMS notifications so Neon migrates automatically on boot.
func (s *PostgresStore) EnsureReservationSchema(ctx context.Context) error {
	stmts := []string{
		`ALTER TABLE reservations ADD COLUMN IF NOT EXISTS phone_number TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE reservations ADD COLUMN IF NOT EXISTS verification_code TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE reservations ADD COLUMN IF NOT EXISTS slot_bucket TEXT NOT NULL DEFAULT ''`,
		`UPDATE reservations SET slot_bucket = to_char(slot_ts AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI"Z"') WHERE slot_bucket = ''`,
		`CREATE INDEX IF NOT EXISTS idx_reservations_slot_bucket_status ON reservations (slot_bucket, status)`,
		`CREATE INDEX IF NOT EXISTS idx_reservations_verification_code ON reservations (verification_code)`,
		`CREATE INDEX IF NOT EXISTS idx_reservations_phone_number ON reservations (phone_number)`,
		`CREATE TABLE IF NOT EXISTS waitlist_entries (
			id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			verification_code TEXT NOT NULL UNIQUE,
			guest_name        TEXT NOT NULL CHECK (char_length(trim(guest_name)) BETWEEN 1 AND 120),
			phone_number      TEXT NOT NULL,
			party_size        INT NOT NULL CHECK (party_size BETWEEN 1 AND 20),
			slot_ts           TIMESTAMPTZ NOT NULL,
			slot_bucket       TEXT NOT NULL,
			dietary_notes     TEXT NOT NULL DEFAULT '',
			status            TEXT NOT NULL DEFAULT 'WAITING' CHECK (status IN ('WAITING', 'NOTIFIED', 'CLAIMED', 'CANCELLED')),
			notified_at       TIMESTAMPTZ,
			created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE INDEX IF NOT EXISTS idx_waitlist_slot_status_created ON waitlist_entries (slot_bucket, status, created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_waitlist_phone ON waitlist_entries (phone_number)`,
		`CREATE TABLE IF NOT EXISTS sms_notifications (
			id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			phone_number      TEXT NOT NULL,
			verification_code TEXT NOT NULL DEFAULT '',
			kind              TEXT NOT NULL,
			message           TEXT NOT NULL,
			delivery_mode     TEXT NOT NULL DEFAULT 'IN_APP_SIMULATED',
			created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE INDEX IF NOT EXISTS idx_sms_phone_created ON sms_notifications (phone_number, created_at DESC)`,
	}
	for _, stmt := range stmts {
		if _, err := s.pool.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

// Close releases the pool.
func (s *PostgresStore) Close() {
	if s.pool != nil {
		s.pool.Close()
	}
}

// Ping checks DB readiness.
func (s *PostgresStore) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

func (s *PostgresStore) GetCorpusVersion(ctx context.Context) (int64, error) {
	var ver int64
	err := s.pool.QueryRow(ctx, `SELECT corpus_version FROM corpus_meta WHERE id = 1`).Scan(&ver)
	if err != nil {
		return 0, fmt.Errorf("postgres: get corpus version: %w", err)
	}
	return ver, nil
}

func (s *PostgresStore) BumpCorpusVersion(ctx context.Context) (int64, int64, int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, 0, 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var prev int64
	if err := tx.QueryRow(ctx, `SELECT corpus_version FROM corpus_meta WHERE id = 1 FOR UPDATE`).Scan(&prev); err != nil {
		return 0, 0, 0, err
	}
	next := prev + 1
	if _, err := tx.Exec(ctx, `UPDATE corpus_meta SET corpus_version = $1, updated_at = NOW() WHERE id = 1`, next); err != nil {
		return 0, 0, 0, err
	}
	var invalidated int64
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM promoted_faqs WHERE corpus_version = $1`, prev).Scan(&invalidated); err != nil {
		return 0, 0, 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, 0, 0, err
	}
	return prev, next, invalidated, nil
}

func (s *PostgresStore) ListPromotedByVersion(ctx context.Context, version int64) ([]model.FAQEntry, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT cluster_id, canonical_hash, canonical_query, normalized_text, answer,
		       dietary_facets, dish_ids, source_chunk_ids, corpus_version,
		       embedding::text, distinct_ip_count, hit_count, promoted_at
		FROM promoted_faqs
		WHERE corpus_version = $1
		ORDER BY promoted_at DESC
		LIMIT 500
	`, version)
	if err != nil {
		return nil, fmt.Errorf("postgres: list promoted: %w", err)
	}
	defer rows.Close()

	var out []model.FAQEntry
	for rows.Next() {
		var e model.FAQEntry
		var embText *string
		if err := rows.Scan(
			&e.ClusterID, &e.CanonicalHash, &e.CanonicalQuery, &e.NormalizedText, &e.Answer,
			&e.DietaryFacets, &e.DishIDs, &e.SourceChunkIDs, &e.CorpusVersion,
			&embText, &e.DistinctIPCount, &e.HitCount, &e.PromotedAt,
		); err != nil {
			return nil, fmt.Errorf("postgres: scan promoted: %w", err)
		}
		if embText != nil {
			e.Embedding = parseVectorText(*embText)
		}
		e.Promoted = true
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *PostgresStore) UpsertPromotedFAQ(ctx context.Context, entry model.FAQEntry) (bool, error) {
	var embParam *string
	if len(entry.Embedding) > 0 {
		v := formatVectorText(entry.Embedding)
		embParam = &v
	}
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO promoted_faqs (
			cluster_id, canonical_hash, canonical_query, normalized_text, answer,
			dietary_facets, dish_ids, source_chunk_ids, corpus_version, embedding,
			distinct_ip_count
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::vector,$11)
		ON CONFLICT (cluster_id) DO UPDATE SET
			canonical_query   = EXCLUDED.canonical_query,
			normalized_text   = EXCLUDED.normalized_text,
			answer            = EXCLUDED.answer,
			dietary_facets    = EXCLUDED.dietary_facets,
			dish_ids          = EXCLUDED.dish_ids,
			source_chunk_ids  = EXCLUDED.source_chunk_ids,
			corpus_version    = EXCLUDED.corpus_version,
			embedding         = EXCLUDED.embedding,
			distinct_ip_count = EXCLUDED.distinct_ip_count,
			promoted_at       = NOW()
		WHERE promoted_faqs.corpus_version < EXCLUDED.corpus_version
	`,
		entry.ClusterID, entry.CanonicalHash, entry.CanonicalQuery, entry.NormalizedText, entry.Answer,
		nonNilSlice(entry.DietaryFacets), nonNilSlice(entry.DishIDs), nonNilSlice(entry.SourceChunkIDs),
		entry.CorpusVersion, embParam, maxInt(entry.DistinctIPCount, 1),
	)
	if err != nil {
		return false, fmt.Errorf("postgres: upsert promoted faq: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (s *PostgresStore) IncrementHitCount(ctx context.Context, clusterID string) error {
	_, err := s.pool.Exec(ctx, `UPDATE promoted_faqs SET hit_count = hit_count + 1 WHERE cluster_id = $1`, clusterID)
	return err
}

func (s *PostgresStore) insertSMSTx(ctx context.Context, tx pgx.Tx, phone, code, kind, msg string) (model.SMSNotification, error) {
	var n model.SMSNotification
	err := tx.QueryRow(ctx, `
		INSERT INTO sms_notifications (phone_number, verification_code, kind, message, delivery_mode)
		VALUES ($1, $2, $3, $4, 'IN_APP_SIMULATED')
		RETURNING id::text, phone_number, verification_code, kind, message, delivery_mode, created_at
	`, phone, code, kind, msg).Scan(
		&n.NotificationID, &n.PhoneNumber, &n.VerificationCode, &n.Kind, &n.Message, &n.DeliveryMode, &n.CreatedAt,
	)
	return n, err
}

func (s *PostgresStore) promoteWaitlistTx(ctx context.Context, tx pgx.Tx, bucket string, maxCapacity int) ([]model.WaitlistEntry, []model.SMSNotification, error) {
	var booked int
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(party_size), 0)
		FROM reservations
		WHERE status = 'CONFIRMED' AND slot_bucket = $1
	`, bucket).Scan(&booked); err != nil {
		return nil, nil, err
	}
	available := maxCapacity - booked
	if available <= 0 {
		return nil, nil, nil
	}

	rows, err := tx.Query(ctx, `
		SELECT id::text, verification_code, guest_name, phone_number, party_size, slot_ts, dietary_notes, status, created_at
		FROM waitlist_entries
		WHERE slot_bucket = $1 AND status = 'WAITING'
		ORDER BY created_at ASC
		FOR UPDATE
	`, bucket)
	if err != nil {
		return nil, nil, err
	}
	var candidates []model.WaitlistEntry
	for rows.Next() {
		var w model.WaitlistEntry
		if err := rows.Scan(&w.WaitlistID, &w.VerificationCode, &w.GuestName, &w.PhoneNumber, &w.PartySize, &w.SlotTS, &w.DietaryNotes, &w.Status, &w.CreatedAt); err != nil {
			rows.Close()
			return nil, nil, err
		}
		candidates = append(candidates, w)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	var promoted []model.WaitlistEntry
	var notifs []model.SMSNotification
	for _, w := range candidates {
		if w.PartySize > available {
			continue
		}
		var notifiedAt time.Time
		if err := tx.QueryRow(ctx, `
			UPDATE waitlist_entries
			SET status = 'NOTIFIED', notified_at = NOW()
			WHERE id = $1::uuid
			RETURNING notified_at
		`, w.WaitlistID).Scan(&notifiedAt); err != nil {
			return nil, nil, err
		}
		w.Status = "NOTIFIED"
		w.NotifiedAt = &notifiedAt
		w.Position = 0
		available -= w.PartySize
		promoted = append(promoted, w)
		msg := fmt.Sprintf("MasalaMesh Waitlist Alert: A table for %d just opened on %s! Open SMS Alerts or tell our host \"claim waitlist %s %s\" to confirm.", w.PartySize, FormatSlotHuman(w.SlotTS), w.VerificationCode, w.PhoneNumber)
		n, err := s.insertSMSTx(ctx, tx, w.PhoneNumber, w.VerificationCode, "WAITLIST_AVAILABLE", msg)
		if err != nil {
			return nil, nil, err
		}
		notifs = append(notifs, n)
	}
	return promoted, notifs, nil
}

// CreateOrReplayReservation enforces atomic idempotency AND transactional per-slot seat capacity
// via advisory lock on slot_bucket. Always replays existing idempotency keys before checking capacity.
func (s *PostgresStore) CreateOrReplayReservation(
	ctx context.Context,
	key, guestName, phoneNumber string,
	partySize int,
	slotTS time.Time,
	dietaryNotes string,
	maxCapacity int,
) (model.Reservation, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Reservation{}, fmt.Errorf("postgres: begin reservation tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// 1. Check idempotency replay FIRST (even if slot is now full).
	var existing model.Reservation
	err = tx.QueryRow(ctx, `
		SELECT id::text, idempotency_key, verification_code, status, guest_name, phone_number, party_size, slot_ts, dietary_notes, created_at
		FROM reservations
		WHERE idempotency_key = $1
	`, key).Scan(
		&existing.ReservationID, &existing.IdempotencyKey, &existing.VerificationCode, &existing.Status,
		&existing.GuestName, &existing.PhoneNumber, &existing.PartySize, &existing.SlotTS, &existing.DietaryNotes, &existing.CreatedAt,
	)
	if err == nil {
		existing.Replayed = true
		_ = tx.Commit(ctx)
		return existing, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return model.Reservation{}, fmt.Errorf("postgres: check idempotency: %w", err)
	}

	// 2. Lock slot_bucket and enforce seat capacity.
	bucket := SlotBucket(slotTS)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, bucket); err != nil {
		return model.Reservation{}, fmt.Errorf("postgres: lock slot: %w", err)
	}

	var booked int
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(party_size), 0)
		FROM reservations
		WHERE status = 'CONFIRMED' AND slot_bucket = $1
	`, bucket).Scan(&booked); err != nil {
		return model.Reservation{}, fmt.Errorf("postgres: count seats: %w", err)
	}
	if booked+partySize > maxCapacity {
		avail := maxCapacity - booked
		if avail < 0 {
			avail = 0
		}
		return model.Reservation{}, &model.SlotFullError{
			Capacity:       maxCapacity,
			BookedSeats:    booked,
			AvailableSeats: avail,
		}
	}

	// 3. Insert reservation + confirmation SMS atomically.
	code := GenerateVerificationCode("MM")
	var r model.Reservation
	err = tx.QueryRow(ctx, `
		INSERT INTO reservations (idempotency_key, guest_name, phone_number, verification_code, slot_bucket, party_size, slot_ts, dietary_notes)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (idempotency_key) DO NOTHING
		RETURNING id::text, idempotency_key, verification_code, status, guest_name, phone_number, party_size, slot_ts, dietary_notes, created_at
	`, key, guestName, phoneNumber, code, bucket, partySize, slotTS.UTC(), dietaryNotes).Scan(
		&r.ReservationID, &r.IdempotencyKey, &r.VerificationCode, &r.Status,
		&r.GuestName, &r.PhoneNumber, &r.PartySize, &r.SlotTS, &r.DietaryNotes, &r.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		// Lost race on identical idempotency key after capacity check.
		err = tx.QueryRow(ctx, `
			SELECT id::text, idempotency_key, verification_code, status, guest_name, phone_number, party_size, slot_ts, dietary_notes, created_at
			FROM reservations
			WHERE idempotency_key = $1
		`, key).Scan(
			&r.ReservationID, &r.IdempotencyKey, &r.VerificationCode, &r.Status,
			&r.GuestName, &r.PhoneNumber, &r.PartySize, &r.SlotTS, &r.DietaryNotes, &r.CreatedAt,
		)
		if err != nil {
			return model.Reservation{}, fmt.Errorf("postgres: replay reservation: %w", err)
		}
		r.Replayed = true
		_ = tx.Commit(ctx)
		return r, nil
	}
	if err != nil {
		return model.Reservation{}, fmt.Errorf("postgres: insert reservation: %w", err)
	}

	msg := fmt.Sprintf("MasalaMesh Confirmed! Table for %d (%s) on %s. Verification code: %s. Use this code + your phone to change or cancel.", partySize, guestName, FormatSlotHuman(slotTS), code)
	if _, err := s.insertSMSTx(ctx, tx, phoneNumber, code, "RESERVATION_CONFIRMED", msg); err != nil {
		return model.Reservation{}, fmt.Errorf("postgres: insert sms: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Reservation{}, fmt.Errorf("postgres: commit reservation: %w", err)
	}
	r.Replayed = false
	return r, nil
}

func (s *PostgresStore) GetSlotAvailability(ctx context.Context, slotTS time.Time, maxCapacity int) (model.SlotAvailability, error) {
	bucket := SlotBucket(slotTS)
	var booked, wlCount int
	if err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(party_size), 0)
		FROM reservations
		WHERE status = 'CONFIRMED' AND slot_bucket = $1
	`, bucket).Scan(&booked); err != nil {
		return model.SlotAvailability{}, err
	}
	if err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM waitlist_entries
		WHERE slot_bucket = $1 AND status IN ('WAITING', 'NOTIFIED')
	`, bucket).Scan(&wlCount); err != nil {
		return model.SlotAvailability{}, err
	}
	avail := maxCapacity - booked
	if avail < 0 {
		avail = 0
	}
	return model.SlotAvailability{
		SlotTS:         slotTS.UTC(),
		Capacity:       maxCapacity,
		BookedSeats:    booked,
		AvailableSeats: avail,
		WaitlistCount:  wlCount,
		IsFull:         avail == 0,
	}, nil
}

func (s *PostgresStore) CancelReservation(ctx context.Context, verificationCode, phoneNumber string, maxCapacity int) (model.Reservation, []model.WaitlistEntry, []model.SMSNotification, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Reservation{}, nil, nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var r model.Reservation
	var bucket string
	err = tx.QueryRow(ctx, `
		SELECT id::text, idempotency_key, verification_code, status, guest_name, phone_number, party_size, slot_ts, slot_bucket, dietary_notes, created_at
		FROM reservations
		WHERE UPPER(verification_code) = UPPER($1)
		FOR UPDATE
	`, strings.TrimSpace(verificationCode)).Scan(
		&r.ReservationID, &r.IdempotencyKey, &r.VerificationCode, &r.Status,
		&r.GuestName, &r.PhoneNumber, &r.PartySize, &r.SlotTS, &bucket, &r.DietaryNotes, &r.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Reservation{}, nil, nil, model.ErrReservationNotFound
	}
	if err != nil {
		return model.Reservation{}, nil, nil, err
	}
	if !PhonesMatch(r.PhoneNumber, phoneNumber) {
		return model.Reservation{}, nil, nil, model.ErrPhoneMismatch
	}
	if r.Status == "CANCELLED" {
		_ = tx.Commit(ctx)
		return r, nil, nil, nil
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, bucket); err != nil {
		return model.Reservation{}, nil, nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE reservations SET status = 'CANCELLED' WHERE id = $1::uuid`, r.ReservationID); err != nil {
		return model.Reservation{}, nil, nil, err
	}
	r.Status = "CANCELLED"
	cancelMsg := fmt.Sprintf("MasalaMesh Cancelled: Reservation %s for %d on %s has been cancelled.", r.VerificationCode, r.PartySize, FormatSlotHuman(r.SlotTS))
	cancelNotif, err := s.insertSMSTx(ctx, tx, r.PhoneNumber, r.VerificationCode, "RESERVATION_CANCELLED", cancelMsg)
	if err != nil {
		return model.Reservation{}, nil, nil, err
	}
	promoted, wlNotifs, err := s.promoteWaitlistTx(ctx, tx, bucket, maxCapacity)
	if err != nil {
		return model.Reservation{}, nil, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Reservation{}, nil, nil, err
	}
	notifs := append([]model.SMSNotification{cancelNotif}, wlNotifs...)
	return r, promoted, notifs, nil
}

func (s *PostgresStore) ModifyReservation(
	ctx context.Context,
	verificationCode, phoneNumber string,
	newSlotTS *time.Time,
	newPartySize *int,
	newDietaryNotes *string,
	maxCapacity int,
) (model.Reservation, []model.WaitlistEntry, []model.SMSNotification, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Reservation{}, nil, nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var r model.Reservation
	var oldBucket string
	err = tx.QueryRow(ctx, `
		SELECT id::text, idempotency_key, verification_code, status, guest_name, phone_number, party_size, slot_ts, slot_bucket, dietary_notes, created_at
		FROM reservations
		WHERE UPPER(verification_code) = UPPER($1)
		FOR UPDATE
	`, strings.TrimSpace(verificationCode)).Scan(
		&r.ReservationID, &r.IdempotencyKey, &r.VerificationCode, &r.Status,
		&r.GuestName, &r.PhoneNumber, &r.PartySize, &r.SlotTS, &oldBucket, &r.DietaryNotes, &r.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Reservation{}, nil, nil, model.ErrReservationNotFound
	}
	if err != nil {
		return model.Reservation{}, nil, nil, err
	}
	if !PhonesMatch(r.PhoneNumber, phoneNumber) {
		return model.Reservation{}, nil, nil, model.ErrPhoneMismatch
	}
	if r.Status != "CONFIRMED" {
		return model.Reservation{}, nil, nil, model.ErrReservationNotFound
	}

	targetSlot := r.SlotTS
	if newSlotTS != nil {
		targetSlot = newSlotTS.UTC()
	}
	targetParty := r.PartySize
	if newPartySize != nil {
		targetParty = *newPartySize
	}
	targetNotes := r.DietaryNotes
	if newDietaryNotes != nil {
		targetNotes = *newDietaryNotes
	}
	targetBucket := SlotBucket(targetSlot)

	// Deadlock-free lock ordering when moving between two slot buckets.
	first, second := oldBucket, targetBucket
	if second < first {
		first, second = second, first
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, first); err != nil {
		return model.Reservation{}, nil, nil, err
	}
	if second != first {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, second); err != nil {
			return model.Reservation{}, nil, nil, err
		}
	}

	var booked int
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(party_size), 0)
		FROM reservations
		WHERE status = 'CONFIRMED' AND slot_bucket = $1 AND id <> $2::uuid
	`, targetBucket, r.ReservationID).Scan(&booked); err != nil {
		return model.Reservation{}, nil, nil, err
	}
	if booked+targetParty > maxCapacity {
		avail := maxCapacity - booked
		if avail < 0 {
			avail = 0
		}
		return model.Reservation{}, nil, nil, &model.SlotFullError{
			Capacity:       maxCapacity,
			BookedSeats:    booked,
			AvailableSeats: avail,
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE reservations
		SET slot_ts = $1, slot_bucket = $2, party_size = $3, dietary_notes = $4
		WHERE id = $5::uuid
	`, targetSlot, targetBucket, targetParty, targetNotes, r.ReservationID); err != nil {
		return model.Reservation{}, nil, nil, err
	}
	r.SlotTS = targetSlot
	r.PartySize = targetParty
	r.DietaryNotes = targetNotes

	modMsg := fmt.Sprintf("MasalaMesh Updated: Reservation %s is now for %d on %s.", r.VerificationCode, r.PartySize, FormatSlotHuman(r.SlotTS))
	modNotif, err := s.insertSMSTx(ctx, tx, r.PhoneNumber, r.VerificationCode, "RESERVATION_MODIFIED", modMsg)
	if err != nil {
		return model.Reservation{}, nil, nil, err
	}
	promoted, wlNotifs, err := s.promoteWaitlistTx(ctx, tx, oldBucket, maxCapacity)
	if err != nil {
		return model.Reservation{}, nil, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Reservation{}, nil, nil, err
	}
	notifs := append([]model.SMSNotification{modNotif}, wlNotifs...)
	return r, promoted, notifs, nil
}

func (s *PostgresStore) JoinWaitlist(ctx context.Context, guestName, phoneNumber string, partySize int, slotTS time.Time, dietaryNotes string) (model.WaitlistEntry, model.SMSNotification, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.WaitlistEntry{}, model.SMSNotification{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	bucket := SlotBucket(slotTS)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, bucket); err != nil {
		return model.WaitlistEntry{}, model.SMSNotification{}, err
	}
	var pos int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*) + 1
		FROM waitlist_entries
		WHERE slot_bucket = $1 AND status IN ('WAITING', 'NOTIFIED')
	`, bucket).Scan(&pos); err != nil {
		return model.WaitlistEntry{}, model.SMSNotification{}, err
	}

	code := GenerateVerificationCode("WL")
	var w model.WaitlistEntry
	err = tx.QueryRow(ctx, `
		INSERT INTO waitlist_entries (verification_code, guest_name, phone_number, party_size, slot_ts, slot_bucket, dietary_notes)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id::text, verification_code, guest_name, phone_number, party_size, slot_ts, dietary_notes, status, created_at
	`, code, guestName, phoneNumber, partySize, slotTS.UTC(), bucket, dietaryNotes).Scan(
		&w.WaitlistID, &w.VerificationCode, &w.GuestName, &w.PhoneNumber, &w.PartySize, &w.SlotTS, &w.DietaryNotes, &w.Status, &w.CreatedAt,
	)
	if err != nil {
		return model.WaitlistEntry{}, model.SMSNotification{}, err
	}
	w.Position = pos

	msg := fmt.Sprintf("MasalaMesh Waitlist #%d: %s for %d on %s. Code: %s. We'll message this number as soon as a table opens!", pos, guestName, partySize, FormatSlotHuman(slotTS), code)
	notif, err := s.insertSMSTx(ctx, tx, phoneNumber, code, "WAITLIST_JOINED", msg)
	if err != nil {
		return model.WaitlistEntry{}, model.SMSNotification{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.WaitlistEntry{}, model.SMSNotification{}, err
	}
	return w, notif, nil
}

func (s *PostgresStore) ClaimWaitlist(ctx context.Context, verificationCode, phoneNumber string, maxCapacity int) (model.Reservation, model.SMSNotification, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Reservation{}, model.SMSNotification{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var w model.WaitlistEntry
	var bucket string
	err = tx.QueryRow(ctx, `
		SELECT id::text, verification_code, guest_name, phone_number, party_size, slot_ts, slot_bucket, dietary_notes, status
		FROM waitlist_entries
		WHERE UPPER(verification_code) = UPPER($1)
		FOR UPDATE
	`, strings.TrimSpace(verificationCode)).Scan(
		&w.WaitlistID, &w.VerificationCode, &w.GuestName, &w.PhoneNumber, &w.PartySize, &w.SlotTS, &bucket, &w.DietaryNotes, &w.Status,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Reservation{}, model.SMSNotification{}, model.ErrReservationNotFound
	}
	if err != nil {
		return model.Reservation{}, model.SMSNotification{}, err
	}
	if !PhonesMatch(w.PhoneNumber, phoneNumber) {
		return model.Reservation{}, model.SMSNotification{}, model.ErrPhoneMismatch
	}
	if w.Status != "NOTIFIED" {
		return model.Reservation{}, model.SMSNotification{}, model.ErrWaitlistNotReady
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, bucket); err != nil {
		return model.Reservation{}, model.SMSNotification{}, err
	}

	var booked int
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(party_size), 0)
		FROM reservations
		WHERE status = 'CONFIRMED' AND slot_bucket = $1
	`, bucket).Scan(&booked); err != nil {
		return model.Reservation{}, model.SMSNotification{}, err
	}
	if booked+w.PartySize > maxCapacity {
		avail := maxCapacity - booked
		if avail < 0 {
			avail = 0
		}
		return model.Reservation{}, model.SMSNotification{}, &model.SlotFullError{
			Capacity:       maxCapacity,
			BookedSeats:    booked,
			AvailableSeats: avail,
		}
	}

	if _, err := tx.Exec(ctx, `UPDATE waitlist_entries SET status = 'CLAIMED' WHERE id = $1::uuid`, w.WaitlistID); err != nil {
		return model.Reservation{}, model.SMSNotification{}, err
	}
	resCode := GenerateVerificationCode("MM")
	var r model.Reservation
	err = tx.QueryRow(ctx, `
		INSERT INTO reservations (idempotency_key, guest_name, phone_number, verification_code, slot_bucket, party_size, slot_ts, dietary_notes)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id::text, idempotency_key, verification_code, status, guest_name, phone_number, party_size, slot_ts, dietary_notes, created_at
	`, "wl_claim_"+w.WaitlistID, w.GuestName, w.PhoneNumber, resCode, bucket, w.PartySize, w.SlotTS, w.DietaryNotes).Scan(
		&r.ReservationID, &r.IdempotencyKey, &r.VerificationCode, &r.Status,
		&r.GuestName, &r.PhoneNumber, &r.PartySize, &r.SlotTS, &r.DietaryNotes, &r.CreatedAt,
	)
	if err != nil {
		return model.Reservation{}, model.SMSNotification{}, err
	}
	msg := fmt.Sprintf("MasalaMesh Waitlist Claimed! Table confirmed for %d (%s) on %s. New booking code: %s.", r.PartySize, r.GuestName, FormatSlotHuman(r.SlotTS), resCode)
	notif, err := s.insertSMSTx(ctx, tx, r.PhoneNumber, resCode, "WAITLIST_CLAIMED", msg)
	if err != nil {
		return model.Reservation{}, model.SMSNotification{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Reservation{}, model.SMSNotification{}, err
	}
	return r, notif, nil
}

func (s *PostgresStore) LookupByPhone(ctx context.Context, phoneNumber, verificationCode string) ([]model.Reservation, []model.WaitlistEntry, []model.SMSNotification, error) {
	code := strings.ToUpper(strings.TrimSpace(verificationCode))
	resRows, err := s.pool.Query(ctx, `
		SELECT id::text, idempotency_key, verification_code, status, guest_name, phone_number, party_size, slot_ts, dietary_notes, created_at
		FROM reservations
		WHERE phone_number = $1 AND ($2 = '' OR UPPER(verification_code) = $2)
		ORDER BY created_at DESC
		LIMIT 20
	`, phoneNumber, code)
	if err != nil {
		return nil, nil, nil, err
	}
	defer resRows.Close()
	resOut := make([]model.Reservation, 0)
	for resRows.Next() {
		var r model.Reservation
		if err := resRows.Scan(&r.ReservationID, &r.IdempotencyKey, &r.VerificationCode, &r.Status, &r.GuestName, &r.PhoneNumber, &r.PartySize, &r.SlotTS, &r.DietaryNotes, &r.CreatedAt); err != nil {
			return nil, nil, nil, err
		}
		resOut = append(resOut, r)
	}
	if err := resRows.Err(); err != nil {
		return nil, nil, nil, err
	}

	wlRows, err := s.pool.Query(ctx, `
		SELECT id::text, verification_code, guest_name, phone_number, party_size, slot_ts, dietary_notes, status, notified_at, created_at
		FROM waitlist_entries
		WHERE phone_number = $1 AND ($2 = '' OR UPPER(verification_code) = $2)
		ORDER BY created_at DESC
		LIMIT 20
	`, phoneNumber, code)
	if err != nil {
		return nil, nil, nil, err
	}
	defer wlRows.Close()
	wlOut := make([]model.WaitlistEntry, 0)
	for wlRows.Next() {
		var w model.WaitlistEntry
		if err := wlRows.Scan(&w.WaitlistID, &w.VerificationCode, &w.GuestName, &w.PhoneNumber, &w.PartySize, &w.SlotTS, &w.DietaryNotes, &w.Status, &w.NotifiedAt, &w.CreatedAt); err != nil {
			return nil, nil, nil, err
		}
		wlOut = append(wlOut, w)
	}
	if err := wlRows.Err(); err != nil {
		return nil, nil, nil, err
	}

	smsRows, err := s.pool.Query(ctx, `
		SELECT id::text, phone_number, verification_code, kind, message, delivery_mode, created_at
		FROM sms_notifications
		WHERE phone_number = $1
		ORDER BY created_at DESC
		LIMIT 30
	`, phoneNumber)
	if err != nil {
		return nil, nil, nil, err
	}
	defer smsRows.Close()
	smsOut := make([]model.SMSNotification, 0)
	for smsRows.Next() {
		var n model.SMSNotification
		if err := smsRows.Scan(&n.NotificationID, &n.PhoneNumber, &n.VerificationCode, &n.Kind, &n.Message, &n.DeliveryMode, &n.CreatedAt); err != nil {
			return nil, nil, nil, err
		}
		smsOut = append(smsOut, n)
	}
	return resOut, wlOut, smsOut, smsRows.Err()
}

// SeedChunks inserts or refreshes menu-corpus chunks inside Postgres.
func (s *PostgresStore) SeedChunks(ctx context.Context, chunks []corpus.Chunk, version int) error {
	for _, ch := range chunks {
		var embParam *string
		if len(ch.Embedding) > 0 {
			v := formatVectorText(ch.Embedding)
			embParam = &v
		}
		_, err := s.pool.Exec(ctx, `
			INSERT INTO knowledge_chunks (id, doc_key, category, title, content, dietary_facets, dish_ids, embedding, doc_version)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8::vector,$9)
			ON CONFLICT (id) DO UPDATE SET
				title = EXCLUDED.title,
				content = EXCLUDED.content,
				dietary_facets = EXCLUDED.dietary_facets,
				dish_ids = EXCLUDED.dish_ids,
				embedding = COALESCE(EXCLUDED.embedding, knowledge_chunks.embedding),
				doc_version = EXCLUDED.doc_version,
				updated_at = NOW()
		`, ch.ID, ch.DocKey, ch.Category, ch.Title, ch.Content,
			nonNilSlice(ch.DietaryFacets), nonNilSlice(ch.DishIDs), embParam, version)
		if err != nil {
			return fmt.Errorf("postgres: seed chunk %s: %w", ch.ID, err)
		}
	}
	return nil
}

func (s *PostgresStore) SearchBM25(ctx context.Context, query string, limit int) ([]rag.ScoredChunk, error) {
	if limit < 1 {
		limit = 12
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, doc_key, category, title, content, dietary_facets, dish_ids, embedding::text,
		       ts_rank_cd(tsv, plainto_tsquery('english', $1)) AS rank
		FROM knowledge_chunks
		WHERE tsv @@ plainto_tsquery('english', $1)
		ORDER BY rank DESC
		LIMIT $2
	`, query, limit)
	if err != nil {
		return nil, fmt.Errorf("postgres: bm25 search: %w", err)
	}
	defer rows.Close()

	var out []rag.ScoredChunk
	for rows.Next() {
		var ch corpus.Chunk
		var embText *string
		var rank float64
		if err := rows.Scan(&ch.ID, &ch.DocKey, &ch.Category, &ch.Title, &ch.Content, &ch.DietaryFacets, &ch.DishIDs, &embText, &rank); err != nil {
			return nil, err
		}
		if embText != nil {
			ch.Embedding = parseVectorText(*embText)
		}
		out = append(out, rag.ScoredChunk{Chunk: ch, BM25: rank})
	}
	return out, rows.Err()
}

func (s *PostgresStore) ListAllChunks(ctx context.Context) ([]corpus.Chunk, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, doc_key, category, title, content, dietary_facets, dish_ids, embedding::text
		FROM knowledge_chunks
	`)
	if err != nil {
		return nil, fmt.Errorf("postgres: list chunks: %w", err)
	}
	defer rows.Close()

	var out []corpus.Chunk
	for rows.Next() {
		var ch corpus.Chunk
		var embText *string
		if err := rows.Scan(&ch.ID, &ch.DocKey, &ch.Category, &ch.Title, &ch.Content, &ch.DietaryFacets, &ch.DishIDs, &embText); err != nil {
			return nil, err
		}
		if embText != nil {
			ch.Embedding = parseVectorText(*embText)
		}
		out = append(out, ch)
	}
	return out, rows.Err()
}

func formatVectorText(v []float32) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, x := range v {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, "%.6f", x)
	}
	b.WriteByte(']')
	return b.String()
}

func parseVectorText(s string) []float32 {
	trimmed := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(s), "["), "]"))
	if trimmed == "" {
		return nil
	}
	parts := strings.Split(trimmed, ",")
	out := make([]float32, 0, len(parts))
	for _, p := range parts {
		var val float32
		if _, err := fmt.Sscanf(strings.TrimSpace(p), "%f", &val); err == nil {
			out = append(out, val)
		}
	}
	return out
}

func nonNilSlice(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
