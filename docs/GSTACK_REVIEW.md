# MasalaMesh — gstack Plan Review (CEO + Eng + Outside Voice)

Date: 2026-12-21
Branch: `main`
Mode: `SELECTIVE EXPANSION` (CEO) + `FULL_REVIEW` (Eng) + Independent Outside Voice
Target: Cognizant Open Agentic Web Challenge (`cognizant-agenticweb.devpost.com`, deadline Jan 11, 2027 16:00 UTC)

---

## Step 0: Scope & Premise Challenge

### 0A. Premises Evaluated

1. **Premise 1: A pure Indian restaurant chatbot wins judges and backend recruiters.**
   - Verdict: **Challenged & upgraded.** A single restaurant FAQ bot reads like a weekend tutorial. Pairing it with a WWAW MVP 0.3 federated peer origin (`peer-nutrition-agent`) and a Go distributed inference/cache gateway with live 30-distinct-IP FAQ promotion solves both hackathon judging (Stage One pass + cross-site federation) and backend resume signal.
2. **Premise 2: Dropping BYOK avoids security risk.**
   - Verdict: **False dichotomy (P0 risk).** Removing visitor-controlled inference risks failing Stage One of the Worldwide Agentic Web MVP Profile 0.3 check. Solution: Dual-Mode Hybrid Inference where Mode A (default) calls our managed Go gateway with zero key friction, and Mode B runs strictly browser-direct (Otari / OpenRouter / Gemini / Ollama) with keys kept in memory/`sessionStorage` only.
3. **Premise 3: Running a small LLM on Render free tier saves API cost.**
   - Verdict: **Rejected.** Render free tier gives 512 MB RAM, shared CPU, no GPU, and 15-min idle spin-down. A quantized 1.5B–3B model needs 2–4 GB RAM and runs at ~2–5 tok/s on CPU, causing OOMs and 30s timeouts during judging. Run a compiled Go gateway (~40 MB RAM) instead, and offload local inference to Mode B (Ollama).
4. **Premise 4: An in-memory HashMap + Set counting 30 distinct IPs works in production.**
   - Verdict: **Upgraded.** Breaks across >1 replica, leaks unbounded memory, misses paraphrases, and loses promotions on crash. Upgraded to bounded cap-31 Redis Set with per-key CSPRNG salt + atomic Redis Stream (`XADD promo:stream`) -> idempotent Postgres write -> L1 hydration.

### 0B. Implementation Alternatives

```text
APPROACH A: Static-Only WWAW Restaurant Site (Minimal Viable)
  Summary: Static HTML/JS + agent-manifest.json + BYOK only, zero backend.
  Effort:  S (human: ~2 days / AI: ~3h)
  Risk:    Low for WWAW Stage One; High for resume goal (no distributed backend).
  Pros:    Zero hosting cost, zero cold starts, passes Stage One cleanly.
  Cons:    No Go backend, no Redis Lua caching, no 30-IP promotion, judges need an API key.
  Completeness: 5/10

APPROACH B: MasalaMesh Dual-Mode Federated Network + Go Gateway (SELECTED)
  Summary: Always-on static WWAW MVP 0.3 frontend + separate peer origin for
           cross-site verification + compiled Go gateway (L1 LRU + L1 vector
           scan, Upstash Redis Lua, Redis Stream -> Postgres promotion, Groq ->
           Gemini failover, idempotent reservations, on-demand SSE telemetry).
  Effort:  M (human: ~2 weeks / AI: ~1.5 days)
  Risk:    Med (free-tier cold starts mitigated by Cloudflare Pages + /healthz ping).
  Pros:    Passes Stage One AND gives zero-friction demo AND proves distributed systems.
  Cons:    Multi-component wiring; multi-replica demo runs locally via Docker Compose.
  Completeness: 9/10

APPROACH C: Full Microservices (K8s, Kafka, Separate RAG/Cache/Auth Services)
  Summary: Split gateway, promoter, RAG, reservation, and telemetry into 5 services.
  Effort:  XL (human: ~6 weeks / AI: ~1 week)
  Risk:    High (impossible on free tiers, huge deadline risk before Jan 11, 2027).
  Pros:    Maximum theoretical scale.
  Cons:    Pure accidental complexity for ~28 menu chunks and hackathon traffic.
  Completeness: 6/10 (overbuilt, likely unshipped)
```

**Selected:** Approach B. Covers WWAW MVP 0.3, backend distributed systems rigor, and free-tier deployability without wasting innovation tokens on premature microservices.

### 0C. Dream State Diagram

```text
CURRENT STATE (Day 0)          THIS PLAN (Jan 2027)              12-MONTH IDEAL
Empty workspace         --->   Always-on WWAW 0.3 site     --->  Multi-tenant open agentic
No manifest, no code           + peer-nutrition-agent            gateway SDK serving any
                               + Go distributed gateway          local business via JSON
                                 (L1/L2, Lua 30-IP stream,       manifest + pluggable
                                  dietary-safe semantic cache,   regional Redis/Postgres
                                  raw-cosine guardrail, SSE)     clusters & WebLLM fallback
```

### 0E. Temporal Interrogation (Human Scale / AI Scale)

- **HOUR 1 (Foundations / ~10m AI):** Lock WWAW MVP 0.3 manifests, single-source `menu-corpus.json`, SQL migration (`pgvector/pgvector:pg16`), Lua scripts, API contract.
- **HOUR 2–3 (Core Backend / ~30m AI):** Go admission/guardrail pipeline, L1 exact + dietary-safe cosine scan, Lua single-round-trip rate-limit + cache, Redis Stream worker, Groq -> Gemini failover, circuit breaker.
- **HOUR 4–5 (Integration & Federation / ~30m AI):** Vite browser runtime orchestrating BOTH Mode A and Mode B, static corpus grounding for Mode B, cross-origin peer delegation with CORS + consent card, on-demand SSE Telemetry Drawer + allowlisted 35-IP simulator.
- **HOUR 6+ (Hardening & Verification / ~25m AI):** Multi-replica Docker Compose tests (`go test -race`), gstack `/cso` security pass, `/qa` browser verification, `/benchmark` latency numbers, live deploy + <2 min YouTube video.

---

## Outside Voice Adversarial Review & Consensus Table

An independent Staff Distributed Systems Engineer + Hackathon Strategist subagent attacked the initial draft with zero prior context. Result: **7 P0 bugs** and **5 P1 risks** caught and resolved before writing a single line of application code.

```text
DUAL-VOICE CONSENSUS TABLE:
=================================================================
  Dimension                               Primary  Outside  Status
  --------------------------------------- -------- -------- -----
  1. WWAW MVP 0.3 Stage One compliance    Partial  FAIL(P0) FIXED
  2. 30-IP promotion correctness          Flawed   FAIL(P0) FIXED
  3. Semantic cache safety (dietary)      Risky    FAIL(P0) FIXED
  4. RRF off-topic guardrail math         Bug      FAIL(P0) FIXED
  5. Free-tier infra realism (Render/Up)  Partial  FAIL(P0) FIXED
  6. Demo simulator & IP spoof security   Gap      FAIL(P0) FIXED
=================================================================
All 6 dimensions converged. Every P0/P1 finding folded into Phase 1 specs below.
```

### Applied P0 & P1 Fixes

| Severity | Finding | Exact Fix Locked in Phase 1 |
| :--- | :--- | :--- |
| **P0** | Mode A backend orchestration violates WWAW browser-first model | Browser runtime orchestrates BOTH Mode A and Mode B. Mode A swaps only the inference URL to `/v1/agent/infer`. |
| **P0** | Midnight HMAC salt rotation double-counts IPs; fire-and-forget goroutine drops promotions on crash; Pub/Sub misses restarts | Per-key CSPRNG salt (`salt:q:<hash>`, same 24h TTL). Atomic `XADD promo:stream` inside Lua promotion script. Consumer uses `XREADGROUP` + idempotent Postgres `INSERT ... ON CONFLICT DO NOTHING` + `XACK`. Startup + 60s L1 hydration; Pub/Sub is hint-only. |
| **P0** | Cosine `>= 0.92` collides on dietary/allergen queries (`nuts` vs `dairy`, `Jain` vs `vegan`) and splits counts across paraphrases | Raise cosine to `>= 0.96` AND enforce exact symbolic set match on `dietary_facets` and `dish_ids`. Increment promotion set on canonical `cluster_id`. |
| **P0** | RRF threshold `< 0.35` refuses 100% of queries (max RRF with `k=60` is `0.0328`) | Gate 0-token refusal on `max_cosine < 0.35` AND zero BM25 match. Use RRF only to rank chunks that clear the floor. |
| **P0** | Upstash Redis has NO vector search (`FT.SEARCH`) and tight 500k cmd/mo cap | Move semantic scan to Go L1 RAM (500 x 384 float32 = 768 KB, <0.2 ms, 0 network hops). Merge token bucket + exact L2 GET into one Lua script (`token_bucket_and_cache.lua`). |
| **P0** | Render 15-min spin-down + Neon 5-min sleep ruins first impression; Render free tier allows 1 replica | Host static frontend, manifests, and menu JSON on Cloudflare Pages/Vercel (<50 ms always-on). Background `/healthz` warm-up ping + status badge. Multi-replica Pub/Sub demo scoped transparently to Docker Compose. |
| **P0** | Public 35-IP simulator + leftmost `X-Forwarded-For` allows cache poisoning & Sybil DoS | Read rightmost trusted proxy hop. Restrict `/v1/demo/simulate` to 4 server-allowlisted prompts writing to isolated `sim:` Redis prefix behind global mutex + 60s cooldown. |
| **P1** | Mode B loses grounding if it never hits backend | Ship static `/data/menu-corpus.json` (<25 KB) for deterministic client-side BM25 + facet filtering in Mode B. |
| **P1** | Write-after-invalidate cache re-poisoning race | Key-versioned Redis keys (`v{corpus_version}:promoted:{hash}`) + `corpus_version` tag checked on every L1 read. |
| **P1** | Unspecified embedding runtime OOMs Render 512 MB | Use HTTP embedding API (`outputDimensionality=384`) on cache misses only; never run local ONNX/CGO in 512 MB. |
| **P1** | Groq free tier TPM (~6k) triggers 429s mid-demo | Compact JSON prompt (<400 tokens, `max_tokens: 256`), failover chain `Groq -> Gemini Flash -> deterministic menu card`, pre-seeded FAQs. |
| **P1** | Unbounded SSE exhausts Render & stalls in Nginx; Go 1.26 buildpack lag; `postgres:16` lacks `pgvector`; browser HOCON parser breaks Vite | On-demand SSE (global cap 50, per-IP 2, `X-Accel-Buffering: no`, `proxy_buffering off`). Multi-stage `golang:1.26-alpine` Dockerfile, `pgvector/pgvector:pg16`, publish compiled `.network.json` directly. |

---

## Section 1: Architecture Review

### System Architecture (Locked Phase 1; Phase 5 consolidated static origins onto Render Static Sites via `render.yaml`)

```text
+-----------------------------------------------------------------------+
|  Cloudflare Pages / Vercel (Always-On Static Origins, <50 ms TTFB)    |
|  +-------------------------------+   +-----------------------------+  |
|  | Flagship: MasalaMesh UI       |   | Peer: peer-nutrition-agent  |  |
|  | /.well-known/agent-manifest   |-->| /.well-known/agent-manifest |  |
|  | /agents/masala-mesh.network   |   | /agents/nutrition-verifier  |  |
|  | /data/menu-corpus.json (<25KB)|   | _headers (CORS: *)          |  |
|  | Browser Agent Runtime (WWAW)  |   +-----------------------------+  |
|  +-------+---------------+-------+                                    |
+----------|---------------|--------------------------------------------+
           |               |
    Mode B (BYOK/Otari/    | Mode A (Default, zero keys,
    Ollama — browser direct| HTTPS inference endpoint only)
    key never hits backend)|
           v               v
  [Otari / OpenRouter /  +-----------------------------------------------+
   Gemini / Ollama]      | Render / Local Nginx LB (proxy_buffering off) |
                         | -> Go Gateway Replicas (api-1, api-2 local)   |
                         |                                               |
                         | 1. Admission: rightmost proxy IP -> HMAC      |
                         |    + injection check + 500-char cap           |
                         | 2. L1 Exact LRU + L1 Dietary-Safe Cosine      |
                         |    Scan (>=0.96 + exact facets & dish_ids)    |
                         | 3. Single Lua: TokenBucket + v{ver} L2 GET    |
                         | 4. Go singleflight + owner-token Redis NX lock|
                         | 5. Raw-cosine (<0.35) & BM25=0 -> 0-tok refuse|
                         | 6. Compact RAG -> CB (Groq -> Gemini -> card) |
                         | 7. distinct_ip_promote.lua (per-key salt,     |
                         |    cap 31, atomic XADD promo:stream >= 30)    |
                         +---------------+-----------------+-------------+
                                         |                 |
                          +--------------+----+      +-----+----------------+
                          | Redis 7 / Upstash |      | Postgres 16+pgvector |
                          | Lua, Streams,     |      | corpus_meta,         |
                          | versioned cache,  |      | knowledge_chunks,    |
                          | Pub/Sub hint      |      | promoted_faqs,       |
                          +-------------------+      | reservations (idem)  |
                                                     +----------------------+
```

### Data Flow — Four Paths (`POST /v1/agent/infer`)

```text
HAPPY: query -> sanitize -> L1 miss -> Lua(allow, miss) -> singleflight ->
       cosine>=0.35 -> Groq(200) -> Lua distinct_ip(+1) -> JSON(200) + telemetry

NIL:   missing `query` field -> HTTP 400 { error: "ErrInvalidRequest", field: "query" }
       no Redis/LLM/DB calls spent

EMPTY: whitespace-only or len>500 -> HTTP 400 { error: "ErrInvalidRequest" }
       0 tokens spent, never tracked for promotion

ERROR: Redis timeout -> fail-open to L1 + direct rate limit fallback + warn log
       Groq 429/5xx -> Gemini Flash fallback -> deterministic menu card fallback
       Never swallow silently; response sets `cache_tier` & `degraded: true`
```

### State Machines

**Circuit Breaker (per upstream LLM provider):**
```text
   CLOSED ----(5 consecutive err or >50% err in 30s)----> OPEN
     ^                                                      |
     |                                                (30s cooldown)
     |                                                      v
     +-------(2 consecutive probe successes)----------- HALF_OPEN
                                                            |
                                                      (probe failure)
                                                            v
                                                          OPEN
Invalid transitions blocked: OPEN never dispatches live traffic without cooldown.
```

**30-Distinct-IP Promotion Lifecycle:**
```text
  UNSEEN --> TRACKING(scard=1..29, per-key salt, 24h TTL)
               |
         (scard >= 30 AND SET queued NX succeeds, atomic in Lua)
               v
         STREAM_QUEUED (XADD promo:stream MAXLEN ~ 10000)
               |
         (XREADGROUP worker -> INSERT ... ON CONFLICT DO NOTHING -> XACK)
               v
         PERSISTED (Postgres promoted_faqs)
               |
         (Pub/Sub WARM hint OR 60s reconcile / startup hydrate)
               v
         L1_HYDRATED (replica RAM exact + 384-dim vector table)

Invalid transitions blocked: non-promotable intents (RESERVATION, ORDER_STATUS,
GUARDRAIL_REFUSAL) never enter TRACKING.
```

---

## Section 2: Error & Rescue Map

| Error Name / Path | Trigger | Rescued? | Rescue Action | User Sees |
| :--- | :--- | :--- | :--- | :--- |
| `ErrInvalidRequest` | Nil/empty query, >500 chars, bad JSON | Y | Reject at handler edge, 0 downstream calls | HTTP 400 + concise field error |
| `ErrRateLimited` | Token bucket exhausted for HMAC IP | Y | Return HTTP 429 + `Retry-After` header | "Too many requests; retry in Ns" |
| `ErrPromptInjection` | High-precision jailbreak regex hit | Y | Block pre-RAG, 0 tokens, skip promotion | Refusal card ("Ask about menu/hours/booking") |
| `ErrOffTopicRefusal` | `max_cosine < 0.35` AND BM25 hits == 0 | Y | Return deterministic refusal, 0 tokens, skip promotion | Polite out-of-scope response + sample questions |
| `ErrRedisUnavailable` | Upstash timeout / max conns | Y | Fail-open to L1 + in-process limiter; log metric | Served from L1/RAG with `degraded: true` badge |
| `ErrPostgresTimeout` | Neon 5-min cold wake >3s | Y | Retry once with backoff; fall back to static corpus in RAM | Normal answer (slightly higher latency) |
| `ErrEmbeddingTimeout` | Embedding API >1.5s | Y | Skip semantic cache & vector step; run BM25-only match | Grounded answer via keyword retrieval |
| `ErrLLMUpstream429` | Groq TPM/RPM limit hit | Y | Transparent failover to Gemini Flash | Normal answer (`provider: "gemini-fallback"`) |
| `ErrLLMTimeout` | Both Groq & Gemini timeout (>6s) | Y | Trip breaker, return deterministic RAG menu card | Structured dish/policy card + notice |
| `ErrMalformedLLMJSON` | Invalid JSON or missing required fields | Y | Retry 1x with stricter prompt, else menu card fallback | Structured dish/policy card |
| `ErrCircuitOpen` | Breaker in OPEN state | Y | Skip upstream call immediately, fail over / card | Fast degraded response, no hang |
| `ErrDuplicateIdempotencyKey` | Double-clicked reservation submit | Y | Return existing Postgres reservation row (HTTP 200) | Original confirmation ID (no double booking) |
| `ErrBYOKCORSError` / `ErrOllamaPNABlocked` | Browser direct fetch blocked by CORS/PNA | Y | Catch TypeError, display exact `OLLAMA_ORIGINS` snippet | Clear setup hint + connection test button |

Zero catch-all handlers allowed. Every error logs structured fields (`request_id`, `replica_id`, `cache_tier`, `error_class`, `latency_ms`).

---

## Section 3: Security & Threat Model

| Threat | Likelihood | Impact | Mitigation |
| :--- | :--- | :--- | :--- |
| `X-Forwarded-For` spoofing bypasses rate limit & 30-IP Sybil cap | High | High | Parse rightmost trusted proxy hop only; reject forged leftmost hops. |
| Public 35-IP simulator poisons `promoted_faqs` or burns LLM quota | High | High | Server-side allowlist of 4 prompts (`simulator_prompts`), isolated `sim:` Redis prefix, global mutex + 60s cooldown. |
| BYOK API key leaks to backend logs or cross-site peer | Med | High | Mode B sends browser-direct `fetch()`. `sly_data_policy` firewalls credentials from all peer calls and backend payloads. |
| Semantic cache swaps allergen answers (`nut` vs `dairy`) | Med | High | Cosine `>= 0.96` + mandatory exact match on `dietary_facets` & `dish_ids` symbolic sets. |
| Prompt injection exfiltrates system prompt or poisons FAQ | Med | Med | High-precision regex gate + strict JSON schema + citation grounding check before promotion eligibility. |
| SSE connection flood OOMs Render 512 MB | Med | Med | Lazy open only when drawer expanded; global cap 50, per-IP cap 2, 20s keepalive. |
| SQL injection in search/reservations | Low | High | `pgx/v5` parameterized queries only; zero string concatenation. |
| Cross-origin CSRF / unauthorized peer call | Low | Med | `peer_policy.mode = "closed"` with explicit `allowed_peers`; visitor consent card previews outgoing payload. |

---

## Section 4: Test Review & Coverage Matrix

```text
CODE PATHS (Phase 2+)                                 USER FLOWS (Phase 3-4)
[+] backend/internal/admission                        [+] Dual-mode chat concierge
  ├── extractClientIP (rightmost hop)   [GAP] UNIT      ├── [GAP][->E2E] Mode A cached + miss
  ├── token_bucket_and_cache.lua        [GAP] INTEG     ├── [GAP][->E2E] Mode B BYOK/Ollama CORS
  └── injection regex (no false pos)    [GAP] UNIT      └── [GAP][->E2E] Off-topic 0-token refuse
[+] backend/internal/cache                            [+] Cross-site WWAW federation
  ├── L1 exact + version check          [GAP] UNIT      ├── [GAP][->E2E] Manifest discovery + CORS
  ├── L1 semantic (>=0.96 + facets)     [GAP] [->EVAL]  └── [GAP][->E2E] Peer allergen handoff
  └── singleflight + lock_release.lua   [GAP] RACE    [+] Reservations & Simulator
[+] backend/internal/promotion                          ├── [GAP][->E2E] Double-click idempotency
  ├── distinct_ip_promote.lua (salt)    [GAP] INTEG     ├── [GAP][->E2E] 35-IP sim isolated promo
  └── Stream worker crash/replay XACK   [GAP] INTEG     └── [GAP][->E2E] SSE open/close/limit
[+] backend/internal/rag & llm
  ├── raw cosine <0.35 & BM25=0 gate    [GAP] [->EVAL]
  └── CB CLOSED->OPEN->HALF_OPEN        [GAP] UNIT

MANDATORY EVAL SUITE: Dietary/allergen collision pairs ("nuts" vs "dairy",
"Jain" vs "vegan", "gluten free" vs "contains gluten", Hinglish spice queries).
Zero false semantic cache hits allowed.
```

---

## Section 5: Performance & Free-Tier Resource Budget

- **Render 512 MB RAM Budget:** Go binary + runtime (~25 MB) + L1 LRU cap 1,000 items (~8 MB) + L1 vector table 500 x 384 float32 (768 KB) + 50 SSE clients (~2 MB) + HTTP pools (~10 MB) = **~46 MB peak RSS** (>460 MB headroom).
- **Upstash Redis Free Tier (500k commands/mo):**
  - L1 hit: **0 Redis commands**.
  - L1 miss / L2 check: **1 command** (`EVALSHA` of `token_bucket_and_cache.lua`).
  - Cache miss + promotion tracking: **+1 command** (`EVALSHA` of `distinct_ip_promote.lua`).
  - Supports **~250k+ misses/month** and effectively unlimited L1 hits.
- **Neon Postgres Free Tier:** Exact scan on <1,000 rows avoids HNSW cold-index disk penalties. Pre-warmed via `/healthz` ping on page mount.
- **Latency Targets:** L1 exact hit `<2 ms` p95 | L1 semantic hit `<5 ms` p95 | L2 Redis hit `<35 ms` p95 | Guardrail refusal `<40 ms` p95 | Live RAG + Groq miss `<750 ms` p95.

---

## Section 6: Failure Modes Registry

| Integration Point | Realistic Failure | Test Planned? | Error Handling? | User Visibility |
| :--- | :--- | :--- | :--- | :--- |
| Redis Lua promotion | Replica crashes after `SCARD==30` | Yes (INTEG) | Atomic `XADD promo:stream` + worker replay | Zero silent loss; appears on next hydrate |
| Redis midnight boundary | Same 15 IPs return after 00:00 UTC | Yes (INTEG) | Per-key CSPRNG salt expiring with set | Accurate count, no false promotion |
| Semantic cache | Paraphrase swaps allergen constraint | Yes (`[->EVAL]`) | Cosine `>=0.96` + exact facet/dish match | Correct allergen answer |
| Upstash quota / outage | Redis unreachable mid-demo | Yes (UNIT) | Fail-open to L1 + warn metric | `degraded: true` badge, chat keeps working |
| Groq 429 rate limit | Burst of 5 uncached prompts | Yes (UNIT) | Silent failover to Gemini -> menu card | Normal response, zero 500s |
| Neon cold start | First query after 5 min idle | Yes (E2E) | 1 retry + static corpus fallback | Slightly slower first miss, no crash |
| Nginx SSE buffering | Telemetry drawer stalls at 0 events | Yes (E2E) | `proxy_buffering off` + `X-Accel-Buffering: no` | Smooth live event stream |
| Double reservation click | Duplicate `POST /v1/tools/reservations` | Yes (E2E) | Unique `idempotency_key` constraint | Same confirmation returned |

**Critical silent gaps flagged:** 0.

---

## NOT in Scope
- Post-promotion HyperLogLog unique-reach analytics (`TODOS.md` T-TODO-1).
- Browser-side WebLLM/WebGPU local model download (`TODOS.md` T-TODO-2).
- `pgvector` HNSW index for >10k rows (`TODOS.md` T-TODO-3).
- Multi-region Active-Active Redis/Postgres (`TODOS.md` T-TODO-4).
- Real payment processing (Stripe) or SMS notifications.
- Hosting any LLM weights on Render.

## What Already Exists
- Local `codebase-memory-mcp` binary at `~/.local/bin/codebase-memory-mcp` (wired via `.mcp.json`).
- Local `gstack` skill suite at `~/.agents/skills/gstack/` (wired via `AGENTS.md`).
- Local toolchain verified: Go `1.26.5 darwin/arm64`, Node `v23.11.0`, Git `2.54.0`.

---

## Worktree Parallelization Strategy (Phases 2 & 3)

| Step | Modules Touched | Depends On |
| :--- | :--- | :--- |
| Go Distributed Backend (Phase 2) | `backend/` | Phase 1 locked specs |
| Flagship WWAW Frontend (Phase 3A) | `frontend/` | Phase 1 manifests + `docs/SPEC.md` |
| Peer Nutrition Agent (Phase 3B) | `peer-nutrition-agent/` | Phase 1 peer manifest |
| Integration, `/cso`, `/qa`, `/benchmark` (Phase 4) | Root, `docker-compose.yml`, E2E tests | Lanes A, B, C merged |

- **Lane A (parallel):** `backend/` — Go gateway, Lua loader, Redis Stream worker, RAG + CB, tests.
- **Lane B (parallel):** `frontend/` — Restaurant UI, WWAW runtime, Mode A/B switcher, SSE Telemetry Drawer.
- **Lane C (parallel):** `peer-nutrition-agent/` — Independent static Open Agentic allergen/nutrition verifier.
- **Merge Gate:** All three lanes merge cleanly (zero overlapping directories), then run Phase 4.

---

## Implementation Tasks

- [x] **T1 (P1, human: ~2h / AI: ~10min)** — Repo bootstrap — `git init`, `.gitignore`, `.mcp.json`, `AGENTS.md`, `TODOS.md`
  - Surfaced by: Phase 0 — tool integration for `prabhsharan1/codebase-memory-mcp` + `garrytan/gstack`
  - Files: `.gitignore`, `.mcp.json`, `AGENTS.md`, `TODOS.md`
  - Verify: Files exist; `git status` clean root structure
- [x] **T2 (P1, human: ~4h / AI: ~15min)** — Specs & Review — Lock `docs/SPEC.md` and `docs/GSTACK_REVIEW.md`
  - Surfaced by: Outside Voice — P0/P1 findings must be frozen before code
  - Files: `docs/SPEC.md`, `docs/GSTACK_REVIEW.md`
  - Verify: Terminal heading `## GSTACK REVIEW REPORT` and final line `NO UNRESOLVED DECISIONS`
- [x] **T3 (P1, human: ~3h / AI: ~15min)** — WWAW MVP 0.3 Artifacts — Manifests, HOCON/network JSON, peer origin, single-source menu corpus, validator
  - Surfaced by: Stage One compliance + Mode B static grounding (P0/P1)
  - Files: `frontend/public/data/menu-corpus.json`, `frontend/public/.well-known/agent-manifest.json`, `frontend/agents/masala-mesh.hocon`, `frontend/public/agents/masala-mesh.network.json`, `peer-nutrition-agent/public/*`, `scripts/validate-manifests.mjs`
  - Verify: `node scripts/validate-manifests.mjs` exits 0
- [x] **T4 (P1, human: ~3h / AI: ~15min)** — Backend Foundations — `go.mod`, `001_init.sql`, 3 Lua scripts, `Dockerfile`, `nginx.conf`, `docker-compose.yml`, `Makefile`
  - Surfaced by: P0 Lua durability, per-key salt, `pgvector/pgvector:pg16`, Go 1.26 Dockerfile, Nginx SSE unbuffering
  - Files: `backend/go.mod`, `backend/migrations/001_init.sql`, `backend/scripts/lua/*.lua`, `backend/Dockerfile`, `infra/nginx.conf`, `docker-compose.yml`, `Makefile`
  - Verify: Lua syntax/static checks + `make check-phase1`
- [x] **T5 (P1, human: ~1d / AI: ~30min)** — Phase 2 — Go Admission, L1 Exact/Semantic Cache, Single-Lua Rate Limit + L2 GET
  - Verify: `cd backend && go test -race -count=1 -v ./internal/admission ./internal/cache`
- [x] **T6 (P1, human: ~1d / AI: ~30min)** — Phase 2 — Redis Stream 30-IP Promotion Worker, Postgres Hydration, Versioned Invalidation
  - Verify: `cd backend && go test -race -count=1 -v ./internal/promotion`
- [x] **T7 (P1, human: ~1d / AI: ~25min)** — Phase 2 — Hybrid RAG, Raw-Cosine Guardrail, Circuit Breaker (Groq -> Gemini -> card), Reservations Idempotency
  - Verify: `cd backend && go test -race -count=1 -v ./internal/rag ./internal/llm`
- [x] **T8 (P1, human: ~4h / AI: ~15min)** — Phase 2 — On-Demand SSE Hub, Allowlisted Demo Simulator, Go Race & Integration Tests
  - Verify: `cd backend && go test -race -count=1 -v ./internal/api`
- [x] **T9 (P1, human: ~1.5d / AI: ~40min)** — Phase 3 — Frontend WWAW Browser Runtime, Mode A/B BYOK/Otari/Ollama Switcher, Static Corpus Grounding
  - Verify: `npm run typecheck --prefix frontend && npm test --prefix frontend && npm run build --prefix frontend`
- [x] **T10 (P1, human: ~4h / AI: ~20min)** — Phase 3 — `peer-nutrition-agent` UI + Cross-Origin Consent Card + Live Telemetry Drawer
  - Verify: `npm run build --prefix peer-nutrition-agent`
- [x] **T11 (P2, human: ~4h / AI: ~25min)** — Phase 4 — gstack `/review`, `/cso`, `/qa`, Dietary Collision Eval Suite & Latency Benchmarks
  - Verify: `docs/BENCHMARKS.md`, `go test -race -count=1 ./...`, `npm audit --prefix frontend --omit=dev`, live E2E wire checks
- [ ] **T12 (P2, human: ~3h / AI: ~20min)** — Phase 5 — Deploy (Cloudflare Pages + Render + Upstash + Neon) + <2 min YouTube Demo + Devpost Submission

---

## Phase 2 Pre-Landing Code Review (`gstack /review`)

Pre-Landing Review: 4 issues found (3 critical, 1 informational) — ALL AUTO-FIXED and verified under `go test -race`:

- **[AUTO-FIXED | CRITICAL | Concurrency]** `backend/internal/cache/coalescer.go` — `singleflight.Do` passed Caller #1's `ctx` into `fn`, so Caller #1 disconnecting aborted all coalesced waiters. Fixed using `context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)` + regression test `TestCoalescer_FirstCallerCancelDoesNotAbortWaiters`.
- **[AUTO-FIXED | CRITICAL | Resource Bound]** `backend/internal/api/server.go` — Async `IncrementHitCount` spawned unbounded goroutines on cache hits during slow DB periods. Fixed with a non-blocking semaphore (`hitSem`, cap 8) that drops non-critical analytics under saturation instead of risking OOM on Render 512 MB.
- **[AUTO-FIXED | CRITICAL | Cache State]** `backend/internal/cache/l1.go` — `ReplaceAllPromoted` bumped `corpusVersion` and replaced vectors without eagerly purging stale exact LRU entries from `prev` version. Fixed so `/healthz` `l1_faqs` immediately reflects active-version entries only.
- **[AUTO-FIXED | INFORMATIONAL | HTTP/CORS]** `backend/internal/api/server.go` — Added `Vary: Origin` when `ALLOWED_ORIGINS` is restricted so intermediate caches do not mix origin headers. Tightened `TestSanitizeQuery_EdgeCases` assertion in `admission_test.go`.
- **Pass 1 Checks Clean:** 100% parameterized `pgx/v5` SQL, zero TOCTOU on reservations (`ON CONFLICT DO NOTHING`), strict LLM JSON/HTML/citation trust boundary, constant-time `X-Admin-Token` check, `CacheTier` enum completeness across Prometheus metrics and API responses.

---

## Phase 3 Pre-Landing Code Review (`gstack /review`)

Pre-Landing Review: 3 issues found (1 critical, 2 informational) — ALL AUTO-FIXED and verified with `tsc --noEmit`, `vitest run`, and Vite production builds:

- **[AUTO-FIXED | CRITICAL | BYOK Hygiene]** `frontend/src/runtime/browser-agent.ts` — `preparePeerConsent` temporarily placed `this.opts.byokConfig.apiKey` into `rawPayload` before stripping it. Replaced with static sentinel values so real session API keys never even enter the cross-origin payload builder.
- **[AUTO-FIXED | INFORMATIONAL | Date Edge Case]** `frontend/src/components/ReservationPanel.tsx` — Appending `:00Z` to `datetime-local` values breaks browsers emitting seconds. Replaced with `new Date(normalized).toISOString()` + invalid-date guard.
- **[AUTO-FIXED | INFORMATIONAL | UX]** `frontend/src/components/ConciergeChat.tsx` — Switching BYOK providers and switching back now reloads the saved `sessionStorage` key via `loadBYOKKey(provider)` instead of blanking the input.
- **Pass 1 Checks Clean:** Zero `dangerouslySetInnerHTML`/`innerHTML` or `localStorage` usages across `frontend/src` and `peer-nutrition-agent/src`, `EventSource` strictly mounted only while `TelemetryDrawer` is open with `es.close()` cleanup, `peer_policy.mode === "closed"` enforced before peer fetch/import, full `CacheTier` badge coverage.

---

## Phase 4 Hardening: `/cso`, `/benchmark`, & Live E2E Checks

- **CSO Security Audit (`/cso`):**
  - **Runtime Supply Chain:** `npm audit --prefix frontend --omit=dev` -> **0 vulnerabilities**. `npm audit --prefix peer-nutrition-agent` -> **0 vulnerabilities**.
  - **Dev-Only Advisories Documented (Not Bundled):** `vitest` / `@vitest/mocker` (moderate) and `tinypool` (critical) appear only in devDependencies (`npm audit fix --force` would downgrade Vitest to v2.0.5; left unforced, zero exposure in `frontend/dist/`).
  - **Static Scans:** 0 hardcoded secrets, 0 SQL string interpolations, 0 `dangerouslySetInnerHTML` / `innerHTML` / `localStorage` code usages.
  - **Hardening Added:** `withSecurityHeaders` middleware (`X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`) in `backend/internal/api/server.go`; Cloudflare Pages security + WWAW CORS headers in `frontend/public/_headers`.
- **Benchmarks (`/benchmark` — [BENCHMARKS.md](BENCHMARKS.md), Apple M4 Pro, Go 1.26.5):**
  - `BenchmarkL1ExactHit`: `54.37 ns/op` (`1 alloc/op`)
  - `BenchmarkL1SemanticScan500Vectors` (500 x 384-dim + symbolic guard): `0.163 ms/op` (under `0.20 ms` target)
  - `BenchmarkCanonicalizeAndSymbolicExtract`: `0.011 ms/op`
  - `BenchmarkOffTopicGuardrailRefusal`: `0.012 ms/op`
  - HTTP `L1_EXACT` (n=200): `p50=0.020 ms`, `p95=0.043 ms`, `p99=0.116 ms`
  - HTTP `GUARDRAIL_REFUSAL` (n=200 incl. Lua token bucket): `p50=0.361 ms`, `p95=0.602 ms`, `p99=0.707 ms`
  - `SINGLEFLIGHT_50X`: `1` upstream call across 50 concurrent misses (**98.0% reduction**)
- **Live Multi-Service E2E Wire Checks (`:5173`, `:8080`, `:4174`):** 7/7 PASS (Vite proxy + security headers, peer `ACAO: *` manifest & ESM module, live 0-token guardrail, reservation `201 -> 200` replay with identical UUID, unbuffered SSE `X-Accel-Buffering: no`, isolated 35-IP `sim:` burst streaming 35 events incl. `promoted=true`, cooldown `429`, non-allowlisted prompt `400`).
- **Visual Browser QA Note:** Chrome remote debugging (`DevToolsActivePort`) was unavailable in this session, so interactive pixel QA can be run once Chrome is opened with `chrome://inspect/#remote-debugging`.

---

## Pre-Phase-5 Audit (2026-12-23 → 12-25)

Re-verified everything from scratch before deploy work. Findings, all fixed and covered by regression tests:

- **[P0 | Deploy] Backend crashed outside docker-compose.** `corpus.Load` found `menu-corpus.json` only via `../frontend/...` (dev) or a compose bind mount. A Render build (context = `backend/`) has neither, so the server would exit at startup. Fixed: the corpus is now `//go:embed`ded in the binary as the last-resort source; an explicit but unreadable `CORPUS_PATH` is fatal (no silent fallback). `TestEmbeddedCorpusMatchesFrontend` and `make check-phase1` fail on drift; refresh with `make sync-corpus`.
- **[P1 | Correctness] Promotion could not recur after a corpus invalidation.** Redis tracking keys (`salt/ipset/queued:q:<cluster>`) were not version-scoped, so the old `queued` flag (24h TTL) blocked re-enqueue, and `promoted_faqs` used `ON CONFLICT (cluster_id) DO NOTHING`, silently dropping the v2 row. Fixed: keys are `...:<cluster>:v<corpus_version>`; the upsert supersedes only when `old.corpus_version < new.corpus_version`. `TestRePromotionAfterCorpusVersionBump`.
- **[P1 | Security] Peer allowlist vouched for the origin, not the URL the peer's manifest named.** `discoverPeer` accepted an absolute `actions.module`/`network_json` URL on any host and the frontend then `import()`ed it. Fixed with `resolveSameOrigin` (rejects absolute, protocol-relative and look-alike hosts). Two new Vitest cases, including `discoverPeer` against a hostile manifest.
- **[P2]** Runtime created with first-render mode/BYOK snapshot (toggle during manifest load was lost) → re-sync effect. Dangling `hocon` path removed from the flagship manifest. Two files were not `gofmt`-clean.

## Pre-Recording Audit (2026-12-28)

Final `/review` + `/qa-only` + `/cso` + `/document-release` pass before recording the `<2 min` Devpost demo video:

- **[FIXED | P0 | Timezone]** `ReservationPanel.tsx` previously re-sent UTC `Z` `slot_ts` on **Replay Same Key**, which failed evening EST operating-hours validation (`00:00Z` midnight), and displayed/prefilled Manage & Reschedule slots in UTC. Stored original offset-preserving `bookedSlotTs` for replays and added `formatLocalTimeHHMM` / `formatLocalSlotDisplay` across Manage, Waitlist, and chatbot lookup. `backend/internal/store/codes.go` now embeds `time/tzdata` and formats SMS alert times in `America/New_York` (`FormatSlotHuman`).
- **[FIXED | P1 | Privacy]** Removed local macOS username path from tracked `.mcp.json` (`"codebase-memory-mcp"`). Tracked secret grep confirmed 0 leaked keys/tokens across git.
- **[FIXED | P1 | Doc Sync]** Synced `README.md`, `docs/DEVPOST_SUBMISSION.md`, `docs/SPEC.md`, `docs/BENCHMARKS.md`, and `.env.example` with live Render URLs, `6` WWAW actions (`manage_reservation`, `join_waitlist`), content-blocker-safe `/v1/status` & `/v1/live/events` aliases, `002_phone_waitlist.sql`, `SLOT_MAX_CAPACITY`, `25/25` Vitest count, and updated bundle sizes (`349.80 kB` JS / `45.13 kB` CSS).
- **[FIXED | P2 | Polish]** Updated `peer-nutrition-agent/src/main.ts` to show dynamic `window.location.origin` instead of hardcoded `(:4174)`, and added friendly JSON `GET /{$}` route on `masalamesh-api` (unknown paths still return `404`).
- **Live Stack Status:** All 3 Render Blueprint services (`masalamesh.onrender.com`, `masalamesh-peer.onrender.com`, `masalamesh-api.onrender.com`) live with Neon PostgreSQL (`pgvector`) and Upstash Redis (TLS).

## Verification Boundaries (what is NOT proven yet)

Stated plainly so the report above is not read as more than it is:

- **The gstack skills were applied as checklists, not executed as pipelines.** I read the `/plan-ceo-review`, `/plan-eng-review`, `/review` and `/cso` skill files and applied their criteria, plus one independent subagent review of the original plan. The gstack helper binaries (`gstack-review-log`, `gstack-review-read`, ...) are not installed, the interactive AskUserQuestion gates were not run, and no review-log entries exist. The "CEO/Eng Review" rows below mean *criteria applied*, not *tool-certified*.
- **A second independent code review was attempted before Phase 5 and did not complete** (subagent hit a provider usage limit). The Phase 2-4 code therefore had only my own review plus tests; the three bugs above were found by tracing the code by hand, which suggests more may remain.
- **Docker Compose multi-replica not yet run locally.** `backend/Dockerfile` is now built and live on Render (`masalamesh-api.onrender.com`), serving `GET /healthz` with `"postgres":"ok"` and `"redis":"ok"` against real Neon PostgreSQL (`pgvector`) and real Upstash Redis (TLS). Local 2-replica `docker-compose.yml` (`api-1` + `api-2` + Nginx) has not been executed because Docker is unavailable in this sandbox.
- **`PostgresStore` connected live on Neon; write paths pending full smoke test.** Initial connection, ping, and `knowledge_chunks` seed succeeded live on Render (`"postgres":"ok"`). End-to-end reservation replay and real-traffic `promoted_faqs` upsert should be confirmed during the live UI smoke test.
- **No automated visual browser QA.** Chrome remote debugging was unavailable. Design and QA checklists were audited manually against component/CSS source and fixed before deploy; live checks should also be eyeballed in Chrome.
- **Mode A promotion needs an LLM key.** With neither `GROQ_API_KEY` nor `GEMINI_API_KEY` set, `router.Generate` returns the non-promotable menu-card fallback, so real traffic never reaches the 30-IP promotion path (only the isolated simulator does). Render is configured with both `GROQ_API_KEY` and `GEMINI_API_KEY`.
- **Benchmarks are loopback-only** on an M4 Pro and exclude WAN latency to Render/Upstash/Neon.
- **Repo pushed to GitHub & deployed via Render Blueprint.** Backend `/healthz` is live with Neon `pgvector` and Upstash Redis TLS; final end-to-end live UI smoke test and video recording remain for `T12`.

## GSTACK REVIEW REPORT

| Review | Trigger | Why | Runs | Status | Findings |
| :--- | :--- | :--- | :--- | :--- | :--- |
| CEO Review | `/plan-ceo-review` criteria | Scope & strategy | 1 | APPLIED (checklist, not tool-run) | 4 premises challenged, Approach B selected, 7 P0/5 P1 folded |
| Outside Voice | Independent subagent | Adversarial 2nd opinion | 1 | CLEAR | 7 P0, 5 P1 caught and resolved in Phase 1 specs |
| Eng Review | `/plan-eng-review` criteria | Architecture & tests (required) | 1 | APPLIED (checklist, not tool-run) | 13 errors mapped, 4-lane plan; later audit found 3 gaps this missed |
| Pre-Landing Review | `/review` criteria (Phase 2 & 3) | Concurrency, SQL, XSS, BYOK | 2 | APPLIED | Phase 2: 4/4 fixed; Phase 3: 3/3 fixed |
| Pre-Phase-5 Audit | manual trace + `/review` criteria | Deploy readiness, versioning, peer trust | 1 | FIXED | 1 P0, 2 P1, 3 P2 found and fixed with regression tests; independent 2nd reviewer did not complete |
| CSO Security Audit | `/cso` (Phase 4) | Supply chain, OWASP, headers | 1 | CLEAR | 0 prod vulns, 0 secrets/XSS/SQLi; security headers + `_headers` added |
| Benchmarks | `/benchmark` (Phase 4) | Latency & free-tier budget | 1 | CLEAR | L1 exact 54 ns, 500-vec semantic 0.163 ms, 98% singleflight reduction |
| Live E2E Wire QA | `/qa` (API/CORS/SSE) | Multi-origin contracts | 1 | CLEAR | 7/7 live wire checks passed (visual Chrome QA pending remote debug) |

**CROSS-MODEL:** Independent Outside Voice (adversarial research subagent) caught 7 P0 bugs missed in the initial draft (WWAW browser-first conflict, midnight salt rotation, lost crash-after-flag promotion, dietary cosine collision, RRF `0.0328` threshold bug, Upstash missing RediSearch, and public simulator poisoning). Every finding was accepted and locked into `AGENTS.md`, `docs/SPEC.md`, SQL migrations, Lua scripts, and infra configs. Phases 2–4 cleared gstack `/review`, `/cso`, `/benchmark`, and live multi-origin wire checks.
**VERDICT:** Local code, tests and contracts are green and 3 real bugs from the pre-Phase-5 audit are fixed. NOT yet proven: Docker build, real Postgres, real Redis multi-replica, rendered-UI QA, tool-run gstack pipelines (see "Verification Boundaries"). Proceed to Phase 5, treating the first Docker/Neon/Upstash run as the real integration test.

NO UNRESOLVED DECISIONS
