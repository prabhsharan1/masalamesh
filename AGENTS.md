# AGENTS.md — MasalaMesh

MasalaMesh is an Open Agentic Web (WWAW MVP Profile 0.3) restaurant network paired with a Go distributed inference, multi-tier caching, and 30-distinct-IP FAQ promotion gateway.

- **Hackathon Target:** Cognizant Open Agentic Web Challenge (`cognizant-agenticweb.devpost.com`), deadline Jan 11, 2027 16:00 UTC.
- **Knowledge Graph Repo:** `https://github.com/prabhsharan1/codebase-memory-mcp` (configured via `.mcp.json`).
- **Engineering Workflow:** Garry Tan's `gstack` (`garrytan/gstack`).
- **Locked Specs & Review:** See [docs/SPEC.md](docs/SPEC.md) and [docs/GSTACK_REVIEW.md](docs/GSTACK_REVIEW.md).

## Codebase Knowledge Graph (`codebase-memory-mcp`)

ALWAYS prefer MCP knowledge graph tools over grep/glob/file-search for code discovery once the repo contains source files. Run `make graph-index` after adding or restructuring modules.

Priority order:
1. `search_graph` — find functions, structs, handlers, routes, and variables by pattern
2. `trace_path` — trace callers/callees and blast radius before editing shared code
3. `get_code_snippet` — read specific function/class implementations
4. `query_graph` — run Cypher queries for cross-service patterns
5. `get_architecture` — high-level project structure summary

Fall back to grep/glob only for string literals, config keys, SQL/Lua/shell files, or when graph tools return insufficient results.

## Skill routing

When the user's request matches an available skill, invoke it via the Skill tool. When in doubt, invoke the skill.

Key routing rules:
- Product ideas/brainstorming -> invoke `/office-hours`
- Strategy/scope -> invoke `/plan-ceo-review`
- Architecture -> invoke `/plan-eng-review`
- Design system/plan review -> invoke `/design-consultation` or `/plan-design-review`
- Full review pipeline -> invoke `/autoplan`
- Bugs/errors -> invoke `/investigate`
- QA/testing site behavior -> invoke `/qa` or `/qa-only`
- Code review/diff check -> invoke `/review`
- Visual polish -> invoke `/design-review`
- Security audit (OWASP/STRIDE/BYOK) -> invoke `/cso`
- Performance regression & latency checks -> invoke `/benchmark`
- Ship/deploy/PR -> invoke `/ship` or `/land-and-deploy`
- Update docs after shipping -> invoke `/document-release`
- Save progress -> invoke `/context-save`
- Resume context -> invoke `/context-restore`
- Author a backlog-ready spec/issue -> invoke `/spec`

## Testing

- **Local Dev Stack (Go `:8080`, Peer `:4174`, Flagship `:5173`):**
  `npm run dev`
- **Manifest & Corpus Validation (Node 23 ESM, zero deps):**
  `npm run validate` (`node scripts/validate-manifests.mjs`)
- **Frontend Typecheck, Unit Tests & Production Builds:**
  `npm test && npm run build`
- **Backend Unit & Race Tests:**
  `cd backend && go test -race -count=1 ./...`
- **Multi-Replica Cluster Integration (Docker Compose):**
  `make up-cluster` then `make test` (exercises 2 Go replicas behind Nginx, Redis Lua promotion, Pub/Sub invalidation hint, and Postgres `pgvector` persistence).
- **Phase 1 Gate Check:**
  `make check-phase1`

## Key Architectural Invariants (DO NOT BREAK)

These invariants come from the gstack CEO + Eng + Outside Voice review (7 P0 fixes). Do not regress any of them:

1. **Browser-First Orchestration (WWAW MVP 0.3):** The browser agent runtime orchestrates BOTH Mode A (Managed Gateway) and Mode B (BYOK / Local) behind one unified **LLM / Router** selector. Mode A swaps only the inference endpoint to `POST /v1/agent/infer`. Mode B calls **OpenAI / Custom Router**, **Otari**, **OpenRouter**, **Gemini**, **Groq**, or **Ollama** directly from the browser using `sessionStorage`/memory keys and grounds answers from static `/data/menu-corpus.json`. Never transmit BYOK keys to the Go backend.
2. **Per-Key Salted 30-Distinct-IP Promotion:** Go sends `HMAC-SHA256(pepper, client_ip)` (never raw IP). `distinct_ip_promote.lua` generates a version-scoped per-key CSPRNG salt (`salt:q:<cluster>:v<ver>`) sharing the exact 24h TTL of `ipset:q:<cluster>:v<ver>` to eliminate midnight rotation double-counting and allow re-promotion after corpus version bumps.
3. **Durable Promotion Queue (Redis Stream, Not Fire-and-Forget Goroutine):** Inside the same Lua call where `SCARD >= 30` and `queued:q:<cluster>:v<ver>` is unset, atomically `XADD promo:stream MAXLEN ~ 10000 * ...`. Workers consume via `XREADGROUP`, run conditional idempotent upsert (`ON CONFLICT (cluster_id) DO UPDATE ... WHERE old.corpus_version < new.corpus_version`) in Postgres, then `XACK`. L1 hydrates from Postgres on startup + every 60s; Pub/Sub is a latency hint only.
4. **Dietary/Allergen Semantic Cache Safety:** L1 in-memory cosine scan threshold MUST be `>= 0.96` AND require an exact symbolic set match on both `dietary_facets` and `dish_ids`. On mismatch, force a cache miss. Increment IP promotion against canonical `cluster_id`.
5. **Raw-Cosine Off-Topic Guardrail (Not RRF):** Never gate 0-token refusal on RRF score (with `k=60`, max RRF is `0.0328`, which refuses 100% of queries). Gate on `max_cosine < 0.35` AND zero BM25 keyword match; use RRF strictly for ranking chunks that clear the floor.
6. **Key-Versioned Cache & Single-Round-Trip Upstash Lua:** Bake `corpus_version` into Redis keys (`v{ver}:promoted:{hash}`) and tag L1 entries with `corpus_version` to prevent write-after-invalidate races. Combine token-bucket rate limit + exact L2 lookup in `token_bucket_and_cache.lua`. Do not use RediSearch/vector search in Upstash Redis.
7. **Proxy-Safe IP Extraction & Isolated Demo Simulator:** Read client IP strictly from the rightmost trusted proxy hop. Restrict `/v1/demo/simulate` to the server-side allowlist of 4 vetted prompts (`simulator_prompts` in `menu-corpus.json`), isolated under `sim:` Redis keys with a global mutex and 60s cooldown. Open SSE `/v1/telemetry/stream` only when the Telemetry Drawer is expanded (global cap 50, per-IP cap 2, `X-Accel-Buffering: no`).
