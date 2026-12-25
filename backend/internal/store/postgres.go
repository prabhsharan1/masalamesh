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
	return &PostgresStore{pool: pool}, nil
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

// CreateOrReplayReservation enforces atomic idempotency via UNIQUE(idempotency_key).
// Zero TOCTOU race: concurrent duplicates hit ON CONFLICT DO NOTHING and replay the original row.
func (s *PostgresStore) CreateOrReplayReservation(
	ctx context.Context,
	key, guestName string,
	partySize int,
	slotTS time.Time,
	dietaryNotes string,
) (model.Reservation, error) {
	var r model.Reservation
	err := s.pool.QueryRow(ctx, `
		INSERT INTO reservations (idempotency_key, guest_name, party_size, slot_ts, dietary_notes)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (idempotency_key) DO NOTHING
		RETURNING id::text, idempotency_key, status, guest_name, party_size, slot_ts, dietary_notes, created_at
	`, key, guestName, partySize, slotTS, dietaryNotes).Scan(
		&r.ReservationID, &r.IdempotencyKey, &r.Status, &r.GuestName, &r.PartySize, &r.SlotTS, &r.DietaryNotes, &r.CreatedAt,
	)
	if err == nil {
		r.Replayed = false
		return r, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return model.Reservation{}, fmt.Errorf("postgres: insert reservation: %w", err)
	}

	// Duplicate idempotency key: fetch and return existing row.
	err = s.pool.QueryRow(ctx, `
		SELECT id::text, idempotency_key, status, guest_name, party_size, slot_ts, dietary_notes, created_at
		FROM reservations
		WHERE idempotency_key = $1
	`, key).Scan(
		&r.ReservationID, &r.IdempotencyKey, &r.Status, &r.GuestName, &r.PartySize, &r.SlotTS, &r.DietaryNotes, &r.CreatedAt,
	)
	if err != nil {
		return model.Reservation{}, fmt.Errorf("postgres: replay reservation: %w", err)
	}
	r.Replayed = true
	return r, nil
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
