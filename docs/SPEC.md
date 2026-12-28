# MasalaMesh — Locked Technical Specification (v1.0)

This document freezes all HTTP API contracts, WWAW MVP Profile 0.3 schemas, Redis key layouts, and PostgreSQL table contracts implemented across the MasalaMesh Go gateway, flagship WWAW frontend, and cross-origin peer verifier.

---

## 1. Dual-Mode Execution Model

The browser agent runtime is the **single orchestrator** in both modes, exposed through one unified **LLM / Router** selector inside **Ask Our Host → BYOK / router settings**:

- **Managed Gateway (Mode A, default — zero keys):** Browser executes the `.network.json` graph and routes LLM inference calls to `POST /v1/agent/infer`. Backend handles rate limiting, prompt-injection defense, L1/L2 caching, 0-token off-topic guardrail, hybrid RAG, LLM failover (`Groq -> Gemini Flash -> deterministic menu card`), and 30-distinct-IP FAQ promotion.
- **Browser-Direct BYOK / Local (Mode B):** Browser executes the identical `.network.json` graph, grounds facts from static public `/data/menu-corpus.json` (client-side BM25 + dietary facet filter), and calls the visitor's chosen LLM endpoint directly (**OpenAI / Custom Router**, **Mozilla Otari**, **OpenRouter**, **Google Gemini**, **Groq Cloud**, or **Local Ollama**). API keys live strictly in browser memory / `sessionStorage` and are **never** transmitted to our backend or cross-origin peers (`sly_data_policy`).

---

## 2. Backend HTTP API Contracts

Base URL (local cluster): `http://localhost:8080` (Nginx LB -> `api-1:8080`, `api-2:8080`).

### 2.1 `POST /v1/agent/infer`

Managed Mode A inference, caching, guardrail, and promotion gateway.

**Request:**
```json
{
  "query": "Is the Paneer Tikka safe for a nut-allergic Jain guest?",
  "session_id": "sess_optional_client_uuid",
  "agent_name": "masala_concierge",
  "include_trace": true
}
```
- `query` (string, required): 1–500 trimmed UTF-8 chars. Empty/nil/oversized -> HTTP `400` (`ErrInvalidRequest`).
- `agent_name` (string, optional): Defaults to `"masala_concierge"`.

**Response (`200 OK`):**
```json
{
  "request_id": "req_01J...",
  "replica_id": "api-1",
  "answer": "Paneer Tikka is vegetarian, nut-free, and gluten-free, and can be prepared Jain-style (no onion, garlic, or root vegetables) on request.",
  "cache_tier": "L1_EXACT",
  "provider": "cache",
  "degraded": false,
  "corpus_version": 1,
  "tokens_prompt": 0,
  "tokens_completion": 0,
  "tokens_saved": 420,
  "latency_ms": 1.4,
  "cluster_id": "cl_9f3a...",
  "dietary_facets": ["jain_available", "nut_free"],
  "dish_ids": ["paneer_tikka"],
  "distinct_ip_progress": {
    "current": 30,
    "threshold": 30,
    "promoted": true
  },
  "citations": ["dish:paneer_tikka", "policy:jain_prep_policy"]
}
```

**Allowed `cache_tier` enum values:**
- `L1_EXACT` — In-process LRU / promoted canonical hash hit (<2 ms, 0 tokens).
- `L1_SEMANTIC` — In-process cosine `>= 0.96` AND exact `dietary_facets` + `dish_ids` match (<5 ms, 0 tokens).
- `L2_REDIS` — Versioned Redis exact cache hit via single Lua script (<35 ms, 0 tokens).
- `GUARDRAIL_REFUSAL` — Injection regex or (`max_cosine < 0.35` AND BM25 hits == 0) (<40 ms, 0 tokens, not promoted).
- `LLM_LIVE` — Cache miss served by live LLM (Groq primary or Gemini Flash failover).
- `CIRCUIT_FALLBACK` — Both LLM providers unavailable/open breaker; deterministic RAG menu card returned.

**Errors:** `400` (`ErrInvalidRequest`), `429` (`ErrRateLimited`, includes `Retry-After` header).

---

### 2.2 `POST /v1/tools/search_menu`

Deterministic structured menu filter used by WebMCP/MCP agents.

**Request:**
```json
{
  "query": "creamy paneer",
  "dietary_facets": ["vegetarian", "gluten_free"],
  "max_spice_level": 2,
  "max_price_usd": 20.0
}
```

**Response (`200 OK`):**
```json
{
  "corpus_version": 1,
  "matches": [
    {
      "dish_id": "paneer_tikka",
      "name": "Paneer Tikka",
      "price_usd": 14.95,
      "spice_level": 2,
      "allergens": ["dairy"],
      "dietary_facets": ["vegetarian", "gluten_free", "nut_free", "halal", "jain_available"]
    }
  ]
}
```

---

### 2.3 `POST /v1/tools/check_dietary`

Exact allergen and dietary compatibility check across one or more `dish_ids`.

**Request:**
```json
{
  "dish_ids": ["paneer_tikka", "malai_kofta"],
  "avoid_allergens": ["nuts", "gluten"],
  "require_facets": ["jain_available"]
}
```

**Response (`200 OK`):**
```json
{
  "corpus_version": 1,
  "results": [
    {
      "dish_id": "paneer_tikka",
      "safe": true,
      "matched_allergens": [],
      "missing_facets": [],
      "notes": "Request Jain prep (no onion, garlic, or root vegetables)."
    },
    {
      "dish_id": "malai_kofta",
      "safe": false,
      "matched_allergens": ["nuts", "gluten"],
      "missing_facets": [],
      "notes": "Contains cashews in gravy and wheat binding in kofta."
    }
  ]
}
```

---

### 2.4 `POST /v1/tools/reservations`

Idempotent, phone-verified table booking backed by PostgreSQL unique `idempotency_key` and per-slot advisory-locked capacity (`SLOT_MAX_CAPACITY`, default `12`).

**Required Header:** `Idempotency-Key: <uuid-or-client-key>` (missing -> HTTP `400`).

**Validation Rules (enforced on both frontend and Go backend):**
- Validates `phone_number` (10–15 digits, normalized E.164/digits) and assigns a unique `verification_code` (`MM-XXXX`).
- Rejects past dates and past seating times (`400 Bad Request`, `"reservation date and time cannot be in the past"`).
- Enforces day-of-week dining hours in the submitted RFC3339 timestamp's offset (persisted as UTC; SMS alert text formatted in `America/New_York` via embedded `time/tzdata`):
  - **Mon–Thu:** `11:30 AM – 10:00 PM`
  - **Fri–Sat:** `11:30 AM – 11:00 PM`
  - **Sunday:** `12:00 PM – 9:30 PM`
  (outside hours -> `400 Bad Request`).
- Enforces per-slot seat limit inside `pg_advisory_xact_lock` (returns `409 Conflict` when remaining capacity is insufficient).

**Request:**
```json
{
  "guest_name": "Aarav Patel",
  "phone_number": "201-555-0192",
  "party_size": 4,
  "slot_ts": "2027-01-10T19:00:00-05:00",
  "dietary_notes": "1 guest nut-free Jain"
}
```

**Response (`201 Created` on first write, `200 OK` with identical payload on duplicate key):**
```json
{
  "reservation_id": "9f4b2c1a-...",
  "verification_code": "MM-4K8P",
  "phone_number": "+12015550192",
  "idempotency_key": "idem_...",
  "replayed": false,
  "status": "CONFIRMED",
  "guest_name": "Aarav Patel",
  "party_size": 4,
  "slot_ts": "2027-01-11T00:00:00Z",
  "dietary_notes": "1 guest nut-free Jain"
}
```

### 2.4b Reservation Lifecycle, Waitlist & SMS Inbox Endpoints

All mutation endpoints verify `(verification_code, phone_number)` with constant-time comparison (`PhonesMatch`). Optional `TWILIO_ACCOUNT_SID`, `TWILIO_AUTH_TOKEN`, and `TWILIO_FROM_NUMBER` env vars forward notifications to carrier SMS alongside the in-app inbox.

- `GET /v1/tools/reservations/availability?slot_ts=<rfc3339>` — Returns `{ slot_ts, max_capacity, booked_seats, available_seats, waitlist_count }`.
- `POST /v1/tools/reservations/cancel` — Cancels a `CONFIRMED` booking (`verification_code`, `phone_number`) and FIFO-promotes matching waitlisted guests to `NOTIFIED` with a `WAITLIST_AVAILABLE` SMS alert.
- `POST /v1/tools/reservations/modify` — Reschedules `new_slot_ts` and/or changes `new_party_size` using sorted `pg_advisory_xact_lock` order to prevent deadlocks; notifies waitlisted guests for freed seats.
- `POST /v1/tools/reservations/lookup` — Returns matching `reservations`, `waitlist`, and `notifications` for `(phone_number, optional verification_code)`.
- `POST /v1/tools/waitlist` — Enqueues a guest on a full/desired slot with unique `WL-XXXX` code and `WAITLIST_JOINED` SMS alert.
- `POST /v1/tools/waitlist/claim` — Atomically converts a `NOTIFIED` waitlist entry (`WL-XXXX`, `phone_number`) into a confirmed `MM-XXXX` reservation.

---

### 2.5 `POST /v1/admin/corpus/invalidate`

Bumps `corpus_meta.corpus_version` in Postgres, clears affected versioned entries, and publishes `EVICT:<new_version>` on Redis Pub/Sub. Protected by `X-Admin-Token` env secret (`ADMIN_TOKEN`).

**Response (`200 OK`):**
```json
{
  "previous_version": 1,
  "corpus_version": 2,
  "invalidated_faqs": 4,
  "broadcast_channel": "channel:cache_events"
}
```

---

### 2.6 `POST /v1/demo/simulate`

Triggers a synthetic 35-distinct-IP burst strictly against a **server-side allowlist** of 4 vetted prompts (`simulator_prompts` in `menu-corpus.json`).

- Writes strictly under isolated `sim:` Redis keys (`sim:ipset:*`, `sim:salt:*`, `sim:queued:*`) — **never** mutates production `promoted_faqs`.
- Guarded by a global mutex + 60-second cooldown (`429` if busy or cooling down).

**Request:**
```json
{
  "prompt_id": "sim_paneer_jain",
  "synthetic_ips": 35
}
```
- `prompt_id`: must be one of `sim_hours_sunday`, `sim_paneer_jain`, `sim_gluten_free`, `sim_spice_mild`.
- `synthetic_ips`: clamped to `[5, 40]`, default `35`.

**Response (`202 Accepted`):**
```json
{
  "run_id": "sim_run_...",
  "prompt_id": "sim_paneer_jain",
  "query": "Is the Paneer Tikka safe for a nut-allergic Jain guest?",
  "synthetic_ips": 35,
  "isolated_namespace": "sim:",
  "stream_hint": "/v1/telemetry/stream"
}
```

---

### 2.7 `GET /v1/telemetry/stream` (alias: `GET /v1/live/events`, SSE)

On-demand Server-Sent Events stream. Client uses the content-blocker-safe `/v1/live/events` alias and opens **only** when the Telemetry Drawer is expanded.

- **Concurrency caps:** Global max `50`, per-IP max `2` (excess -> HTTP `429`).
- **Headers:** `Content-Type: text/event-stream`, `Cache-Control: no-cache`, `Connection: keep-alive`, `X-Accel-Buffering: no`.
- **Keepalive:** `:keepalive\n\n` every `20s`.
- **Event payload (`event: telemetry`):**
  ```json
  {
    "ts": "2026-12-21T23:55:00Z",
    "replica_id": "api-1",
    "type": "CACHE_HIT",
    "cache_tier": "L1_EXACT",
    "latency_ms": 1.2,
    "tokens_saved": 420,
    "distinct_ip_current": 30,
    "distinct_ip_threshold": 30,
    "promoted": true,
    "simulated": false
  }
  ```

---

### 2.8 `GET /{$}`, `GET /healthz` (alias: `GET /v1/status`), and `GET /metrics`

- `GET /{$}` -> `200 OK` friendly JSON service summary (`service`, `status`, `replica_id`, `flagship_ui`, `peer_agent`, `endpoints`). Unknown paths still return `404`.
- `GET /healthz` & `GET /v1/status` -> `200 OK` `{ "status": "ok", "replica_id": "render-api-1", "corpus_version": 1, "redis": "ok", "postgres": "ok", "l1_faqs": 12 }`. Frontend pings the content-blocker-safe `/v1/status` alias on mount.
- `GET /metrics` -> Prometheus exposition format (`masalamesh_requests_total{tier=...}`, `masalamesh_latency_ms`, `masalamesh_tokens_saved_total`, `masalamesh_promotions_total`, `masalamesh_sse_clients`).

---

## 3. WWAW MVP Profile 0.3 Manifest & Peer Contract

- **Flagship Manifest:** `/.well-known/agent-manifest.json`
  - `schema_version: "0.3"`
  - `networks`: points to `/agents/masala-mesh.network.json` (`front_agent: "masala_concierge"`).
  - `actions.agentTools`: `["search_menu", "check_dietary", "create_reservation", "manage_reservation", "join_waitlist", "verify_nutrition_with_peer"]`.
  - `peer_policy`: `{ "mode": "closed", "allowed_peers": ["https://masalamesh-peer.onrender.com", "https://peer-nutrition.masalamesh.dev", "http://localhost:4174"] }`.
  - Same-origin module confinement: `resolveSameOrigin` rejects any peer manifest `actions.module` or `network_json` URL resolving outside the allowlisted peer origin.
  - `sly_data_policy`: credentials/API keys strictly barred from cross-site peer calls.
- **Peer Manifest:** `peer-nutrition-agent/public/.well-known/agent-manifest.json`
  - Served with `Access-Control-Allow-Origin: *` via `_headers`.
  - Exposes `nutrition_verifier` front agent with `verify_allergen_matrix` and `estimate_macros` tools.

---

## 4. Redis Key Schema

| Key Pattern | Type | TTL | Purpose |
| :--- | :--- | :--- | :--- |
| `rl:{client_hmac}` | Hash (`tokens`, `ts`) | 60s | Token bucket state (updated inside `token_bucket_and_cache.lua`) |
| `v{ver}:promoted:{canonical_hash}` | String (JSON) | 24h | Versioned L2 exact cache entry |
| `salt:q:{cluster_id}:v{ver}` | String (hex CSPRNG) | 24h | Version-scoped per-key salt sharing exact TTL with `ipset:q:{cluster_id}:v{ver}` |
| `ipset:q:{cluster_id}:v{ver}` | Set (cap 31) | 24h | `sha1hex(salt:client_hmac)` unique IP tracker (no raw IPs) |
| `queued:q:{cluster_id}:v{ver}` | String (`"1"`) | 24h | NX guard ensuring single `XADD` into `promo:stream` per corpus version |
| `promo:stream` | Stream (`MAXLEN ~ 10000`) | — | Durable promotion queue consumed via `XREADGROUP` |
| `lock:sf:{canonical_hash}` | String (owner UUID) | 12s | Cross-replica singleflight NX lock (released via `lock_release.lua`) |
| `channel:cache_events` | Pub/Sub | — | Latency hint only: `WARM:{cluster_id}` / `EVICT:{ver}` |
| `sim:*` | Isolated mirror keys | 5m | Demo simulator namespace (never touches prod `promoted_faqs`) |

---

## 5. PostgreSQL Schema (`backend/migrations/001_init.sql`)

- `corpus_meta`: singleton row (`id = 1`) holding active `corpus_version`.
- `knowledge_chunks`: restaurant dishes & policies with generated `tsv` (`tsvector` + GIN index) and optional `embedding vector(384)`. No HNSW index below 10,000 rows.
- `promoted_faqs`: durable FAQ store keyed by `cluster_id` with unique `canonical_hash`, `dietary_facets TEXT[]`, `dish_ids TEXT[]`, `source_chunk_ids TEXT[]`, `corpus_version INT`, `embedding vector(384)`, `distinct_ip_count INT`, `hit_count BIGINT`. Uses conditional upsert (`ON CONFLICT (cluster_id) DO UPDATE ... WHERE old.corpus_version < new.corpus_version`) so re-promotion works cleanly after corpus invalidation.
- `reservations`: transactional table bookings with unique `idempotency_key`, `party_size BETWEEN 1 AND 20`, plus `phone_number`, `verification_code`, and `slot_bucket` columns added in `002_phone_waitlist.sql`.

### 5.1 Migration `002_phone_waitlist.sql` (auto-applied on startup)

- Adds `phone_number`, `verification_code`, `slot_bucket` + indexes to `reservations`.
- `waitlist_entries`: FIFO queue (`verification_code` `WL-XXXX`, `slot_bucket`, `status IN ('WAITING', 'NOTIFIED', 'CLAIMED', 'CANCELLED')`, `notified_at`, `created_at`).
- `sms_notifications`: in-app SMS Alerts inbox (`phone_number`, `verification_code`, `kind`, `message`, `delivery_mode`, `created_at`).
