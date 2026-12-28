# MasalaMesh

**An Open Agentic Web (WWAW MVP Profile 0.3) Indian bistro paired with a Go 1.26 distributed inference, multi-tier caching, zero-token off-topic guardrail, and 30-distinct-IP FAQ promotion gateway.**

Built for the **Cognizant Open Agentic Web Challenge** (deadline January 11, 2027) and designed to showcase real distributed-systems engineering behind a warm, diner-first restaurant storefront.

- **Single user-facing URL:** Visitors browse the menu, book phone-verified tables (with 12-seat capacity + waitlist SMS alerts), chat with **Ask Our Host** (including cancel/reschedule/claim commands), and trigger cross-origin allergen verification — all from one site.
- **Revealable X-Ray:** Toggle **Inspect Engine** in the header to expose WWAW manifests, live cache-tier latency badges, `Idempotency-Key` booking replays, and the on-demand SSE Telemetry Drawer with an isolated 35-IP burst simulator.
- **Live Deployments (Render Blueprint + Neon + Upstash):**
  - Flagship UI: [https://masalamesh.onrender.com](https://masalamesh.onrender.com)
  - Peer Verifier: [https://masalamesh-peer.onrender.com](https://masalamesh-peer.onrender.com)
  - Go Gateway Status: [https://masalamesh-api.onrender.com/v1/status](https://masalamesh-api.onrender.com/v1/status) (`"postgres":"ok"`, `"redis":"ok"`, `"replica_id":"render-api-1"`)
  - Same-origin Render static rewrites proxy `/v1/*`, `/healthz`, and `/metrics` from the flagship origin, paired with content-blocker-safe aliases `/v1/status` and `/v1/live/events`.

---

## Architecture

```text
+-----------------------------------------------------------------------+
|  Render Static Sites (Always-On Origins, CORS via render.yaml)        |
|  +-------------------------------+   +-----------------------------+  |
|  | Flagship: MasalaMesh UI       |   | Peer: masalamesh-peer       |  |
|  | /.well-known/agent-manifest   |-->| /.well-known/agent-manifest |  |
|  | /agents/masala-mesh.network   |   | /agents/nutrition-verifier  |  |
|  | /data/menu-corpus.json (<25KB)|   | Access-Control-Allow-Origin |  |
|  | Browser Agent Runtime (WWAW)  |   | Pure ESM verifier tools     |  |
|  +-------+---------------+-------+   +-----------------------------+  |
+----------|---------------|--------------------------------------------+
           |               |
   BYOK / Local Router     | Managed Gateway (Default — zero keys)
   (browser-direct fetch;  | HTTPS inference + tools + SSE
    sessionStorage only)   v
           v        +-----------------------------------------------+
  [OpenAI / Otari / | Render Docker Web Service / Local Nginx LB    |
   OpenRouter /     | -> Go 1.26 Gateway (api-1, api-2 local)       |
   Gemini / Groq /  |                                               |
   Local Ollama]    | 1. Rightmost trusted proxy IP -> HMAC-SHA256  |
                    | 2. L1 Exact LRU + L1 384-dim Cosine Scan      |
                    |    (>=0.96 AND exact dietary_facets/dish_ids) |
                    | 3. Single Lua: Token Bucket + v{ver} L2 GET   |
                    | 4. Go singleflight + owner-token Redis lock   |
                    | 5. Raw cosine < 0.35 & BM25=0 -> 0-tok refuse |
                    | 6. Compact RAG -> Circuit Breaker             |
                    |    (Groq -> Gemini Flash -> menu card)        |
                    | 7. distinct_ip_promote.lua (per-key CSPRNG    |
                    |    salt, cap 31, atomic XADD promo:stream)    |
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

---

## WWAW MVP Profile 0.3 Conformance

- [x] **Flagship Manifest:** `frontend/public/.well-known/agent-manifest.json` (`schema_version: "0.3"`, `peer_policy.mode: "closed"`, `sly_data_policy` enforced)
- [x] **Portable Agent Graph:** `frontend/public/agents/masala-mesh.network.json` (`front_agent: "masala_concierge"`)
- [x] **6 Declared Website Actions:** `search_menu`, `check_dietary`, `create_reservation`, `manage_reservation`, `join_waitlist`, `verify_nutrition_with_peer`
- [x] **Phone-Verified Capacity & Waitlist:** Unique booking codes (`MM-XXXX`), advisory-locked 12-seat capacity (`SLOT_MAX_CAPACITY`), FIFO waitlist auto-promotion (`WL-XXXX`), in-app **SMS Alerts** inbox (optional Twilio carrier SMS), and multi-turn chatbot cancel/reschedule/claim intents
- [x] **Independent Cross-Origin Peer:** `peer-nutrition-agent/` (`nutrition_verifier` with `verify_allergen_matrix` and `estimate_macros`), served with `Access-Control-Allow-Origin: *`
- [x] **Same-Origin Module Confinement:** `resolveSameOrigin` blocks absolute/protocol-relative module escapes from peer manifests
- [x] **`sly_data` Credential Firewall:** Recursive stripping of private keys before cross-origin dispatch with an explicit consent modal preview
- [x] **Unified LLM / Router Selector:** Works out-of-the-box on the MasalaMesh Managed Gateway OR switches to **OpenAI / Custom Router**, **Mozilla Otari**, **OpenRouter**, **Google Gemini**, **Groq Cloud**, or **Local Ollama** (keys stored in `sessionStorage` only — never `localStorage`, cookies, backend, or peers)
- [x] **Static Grounding Corpus:** `frontend/public/data/menu-corpus.json` (`<25 KB`), embedded into the Go binary via `//go:embed` with a drift test

---

## Benchmarks (Apple M4 Pro, Go 1.26.5)

Captured on **2026-12-23** via loopback micro-benchmarks and HTTP percentile tests (full details and free-tier resource budget in [docs/BENCHMARKS.md](docs/BENCHMARKS.md)):

| Benchmark / Path | Latency | Notes / Tokens |
| :--- | ---: | :--- |
| `BenchmarkL1ExactHit-12` | `54.37 ns/op` | `240 B/op`, `1 alloc/op` |
| `BenchmarkL1SemanticScan500Vectors-12` (500 × 384-dim + symbolic guard) | `0.163 ms/op` | `768 KB` RAM, zero network hops |
| `BenchmarkCanonicalizeAndSymbolicExtract-12` | `0.011 ms/op` | Dietary + dish facet extraction |
| `BenchmarkOffTopicGuardrailRefusal-12` | `0.012 ms/op` | Zero LLM tokens |
| HTTP `L1_EXACT` (`n=200`) | `p50=0.020 ms` / `p95=0.043 ms` / `p99=0.116 ms` | `0` tokens (`420` saved) |
| HTTP `GUARDRAIL_REFUSAL` (`n=200`, incl. Lua Token Bucket) | `p50=0.361 ms` / `p95=0.602 ms` / `p99=0.707 ms` | `0` tokens (`420` saved) |
| `SINGLEFLIGHT_50X` (50 concurrent identical misses) | — | **1 upstream call (98.0% reduction)** |

*Loopback measurements exclude WAN RTT to Render/Upstash/Neon (~15–35 ms Redis hit in production, ~400–750 ms live LLM miss).*

---

## Quickstarts

### 1. Local Development (Single Command)

Requires Go 1.26+ and Node 20+. Runs in memory-fallback mode when `DATABASE_URL`/`REDIS_URL` are unset.

```bash
npm install --prefix frontend && npm install --prefix peer-nutrition-agent
npm run dev
```

- Flagship UI: `http://localhost:5173`
- Peer Agent: `http://localhost:4174`
- Go Gateway: `http://localhost:8080/healthz`

### 2. Validation, Tests & Builds

```bash
npm run validate      # WWAW 0.3 manifests, networks, headers & corpus
npm test              # tsc --noEmit + Vitest (25 tests)
npm run build         # Production bundles for frontend + peer
cd backend && go test -race -count=1 ./...   # All 9 Go test packages under -race
```

### 3. Multi-Replica Cluster (Docker Compose)

Runs `pgvector/pgvector:pg16`, Redis 7, 2 Go replicas (`api-1`, `api-2`), and Nginx LB with unbuffered SSE:

```bash
make up-cluster
```

### 4. Google Colab Pro GPU Harness

Test against real Postgres + `pgvector`, Redis 7, GPU vLLM (`Qwen/Qwen2.5-7B-Instruct`), and GPU 384-dim `BAAI/bge-small-en-v1.5` embeddings using [notebooks/colab_gpu_test_harness.ipynb](notebooks/colab_gpu_test_harness.ipynb).

---

## Cloud Deploy (3 Services: Neon + Upstash + Render Blueprint)

No Cloudflare Pages or Netlify account required — [render.yaml](render.yaml) provisions all 3 Render services (`masalamesh`, `masalamesh-api`, `masalamesh-peer`) with native CORS headers and auto-generated secrets.

1. **Neon PostgreSQL:** Create a free project → open SQL Editor → run [backend/migrations/001_init.sql](backend/migrations/001_init.sql) and [backend/migrations/002_phone_waitlist.sql](backend/migrations/002_phone_waitlist.sql) (`002` also auto-applies on Go startup via `EnsureReservationSchema`) → copy `DATABASE_URL`.
2. **Upstash Redis:** Create a free Redis database → copy the TLS `REDIS_URL` (`rediss://...`).
3. **LLM Key (Recommended):** Create a free `GROQ_API_KEY` (and optional `GEMINI_API_KEY` for 384-dim embeddings + circuit-breaker failover) so default Managed Gateway traffic reaches live inference and 30-IP promotion.
4. **Render Blueprint:** In Render Dashboard → **New → Blueprint** → select this GitHub repo → paste `DATABASE_URL`, `REDIS_URL`, and `GROQ_API_KEY` → **Apply**.
5. **Confirm Peer Origin:** If Render appends a suffix to `masalamesh-peer`, add that exact origin to `peer_policy.allowed_peers` in [frontend/public/.well-known/agent-manifest.json](frontend/public/.well-known/agent-manifest.json) and redeploy.

See [.env.example](.env.example) for all environment variables.

---

## Verification & Testing Status

- **Verified locally:** WWAW MVP 0.3 manifest/corpus validator, `tsc --noEmit` (0 errors), Vitest **25/25 passing**, `go vet`, `gofmt`, and **9/9 Go test packages passing with `-race`**, plus Apple M4 Pro loopback benchmarks and 0 production npm vulnerabilities.
- **Verified live on cloud:** All 3 Render Blueprint services deployed ([masalamesh.onrender.com](https://masalamesh.onrender.com), [masalamesh-peer.onrender.com](https://masalamesh-peer.onrender.com), [masalamesh-api.onrender.com/v1/status](https://masalamesh-api.onrender.com/v1/status)) returning `"postgres":"ok"` on Neon `pgvector` and `"redis":"ok"` on Upstash Redis TLS.
- **Scoped for local/manual runs:** 2-replica Docker Compose cluster (`api-1`, `api-2`, Nginx LB), Google Colab Pro GPU harness, and rendered-UI visual walkthrough in Chrome. See **Verification Boundaries** in [docs/GSTACK_REVIEW.md](docs/GSTACK_REVIEW.md) for full details.

## Key Docs

- [docs/SPEC.md](docs/SPEC.md) — Locked API contracts, Lua key schema, and Postgres schema
- [docs/BENCHMARKS.md](docs/BENCHMARKS.md) — Go micro-benchmarks, percentiles, and free-tier budget
- [docs/DEVPOST_SUBMISSION.md](docs/DEVPOST_SUBMISSION.md) — Hackathon writeup and `<2 min` demo video script
- [docs/GSTACK_REVIEW.md](docs/GSTACK_REVIEW.md) — Architecture review, P0/P1 invariants, security audit, and task log
- [TODOS.md](TODOS.md) — Deferred post-hackathon engineering roadmap
