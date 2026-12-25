-- MasalaMesh PostgreSQL + pgvector Schema (Phase 1 Locked)
-- Requires image: pgvector/pgvector:pg16 (or Neon Postgres with vector extension enabled).
-- Note: HNSW indexes are intentionally omitted below 10,000 rows per gstack review
-- (exact scan avoids Neon free-tier cold-index memory/latency penalties).

CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- Singleton table holding the active corpus_version used to version cache keys.
CREATE TABLE IF NOT EXISTS corpus_meta (
    id             SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    corpus_version INT NOT NULL DEFAULT 1 CHECK (corpus_version >= 1),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO corpus_meta (id, corpus_version)
VALUES (1, 1)
ON CONFLICT (id) DO NOTHING;

-- Restaurant menu items & policies for Hybrid BM25 + raw-cosine vector retrieval.
CREATE TABLE IF NOT EXISTS knowledge_chunks (
    id             TEXT PRIMARY KEY,
    doc_key        TEXT NOT NULL,
    category       TEXT NOT NULL,
    title          TEXT NOT NULL,
    content        TEXT NOT NULL,
    dietary_facets TEXT[] NOT NULL DEFAULT '{}',
    dish_ids       TEXT[] NOT NULL DEFAULT '{}',
    tsv            TSVECTOR GENERATED ALWAYS AS (
        to_tsvector('english', coalesce(title, '') || ' ' || coalesce(content, ''))
    ) STORED,
    embedding      vector(384),
    doc_version    INT NOT NULL DEFAULT 1,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_knowledge_chunks_tsv
    ON knowledge_chunks USING GIN (tsv);

CREATE INDEX IF NOT EXISTS idx_knowledge_chunks_category
    ON knowledge_chunks (category);

CREATE INDEX IF NOT EXISTS idx_knowledge_chunks_facets
    ON knowledge_chunks USING GIN (dietary_facets);

-- Durable store for FAQs promoted after reaching >= 30 distinct salted IPs.
-- Hydrated into every Go replica's L1 RAM on startup and every 60 seconds.
CREATE TABLE IF NOT EXISTS promoted_faqs (
    cluster_id        TEXT PRIMARY KEY,
    canonical_hash    TEXT NOT NULL UNIQUE,
    canonical_query   TEXT NOT NULL,
    normalized_text   TEXT NOT NULL,
    answer            TEXT NOT NULL,
    dietary_facets    TEXT[] NOT NULL DEFAULT '{}',
    dish_ids          TEXT[] NOT NULL DEFAULT '{}',
    source_chunk_ids  TEXT[] NOT NULL DEFAULT '{}',
    corpus_version    INT NOT NULL CHECK (corpus_version >= 1),
    embedding         vector(384),
    distinct_ip_count INT NOT NULL CHECK (distinct_ip_count >= 1),
    hit_count         BIGINT NOT NULL DEFAULT 0,
    promoted_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_promoted_faqs_corpus_version
    ON promoted_faqs (corpus_version);

CREATE INDEX IF NOT EXISTS idx_promoted_faqs_source_chunks
    ON promoted_faqs USING GIN (source_chunk_ids);

-- Transactional reservations protected by unique idempotency_key.
CREATE TABLE IF NOT EXISTS reservations (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    idempotency_key TEXT NOT NULL UNIQUE,
    guest_name      TEXT NOT NULL CHECK (char_length(trim(guest_name)) BETWEEN 1 AND 120),
    party_size      INT NOT NULL CHECK (party_size BETWEEN 1 AND 20),
    slot_ts         TIMESTAMPTZ NOT NULL,
    dietary_notes   TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL DEFAULT 'CONFIRMED' CHECK (status IN ('CONFIRMED', 'CANCELLED')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_reservations_slot_ts
    ON reservations (slot_ts);
