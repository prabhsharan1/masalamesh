# TODOS.md — Deferred Engineering Work

Structured following gstack's TODOS format. Every deferred item records context, tradeoffs, and dependencies so nothing vanishes into vague intent.

---

## T-TODO-1: Post-Promotion HyperLogLog Unique-Reach Analytics
- **What:** Add optional `PFADD hll:postpromo:<cluster_id> <salted_digest>` analytics triggered only *after* a question has already crossed the 30-distinct-IP promotion threshold.
- **Why:** Tracks approximate long-tail unique IP reach (1k, 10k, 100k+ uniques) with constant 12 KB Redis memory without inflating per-request command counts for cold queries.
- **Pros:** Gives portfolio-grade traffic analytics for viral FAQs while staying flat on memory.
- **Cons:** Adds 1 Redis command per post-promotion hit (burns Upstash 500k/mo free-tier quota if spammed).
- **Context:** During the gstack Outside Voice review, mirroring HLL alongside the bounded cap-31 Redis Set on *every* request was cut as pure bloat. Promotion only needs exact counting up to 30.
- **Depends on / blocked by:** Phase 2 promotion pipeline + real traffic beyond demo scale.

## T-TODO-2: Browser-Side WebLLM (WebGPU) Local Inference Provider
- **What:** Add an optional WebLLM (WebGPU) adapter inside Mode B so visitors without Ollama or cloud API keys can run a small quantized model (e.g., Qwen2.5-1.5B / Llama-3.2-1B) fully inside the browser GPU.
- **Why:** Eliminates Render RAM constraints and Ollama `OLLAMA_ORIGINS` setup friction for fully offline, zero-key browser inference.
- **Pros:** Strong privacy story and visually impressive in open-agentic demos.
- **Cons:** First-load model weight download (800 MB–1.5 GB), inconsistent Safari/mobile WebGPU support, and slower first token than Groq/Gemini Flash.
- **Context:** Rejected Render-hosted local models early due to 512 MB RAM OOMs. Mode B already supports OpenAI / Custom Router, Otari, OpenRouter, Gemini, Groq, and local Ollama.
- **Depends on / blocked by:** Frontend BYOK provider presets (`frontend/src/runtime/byok-providers.ts`).

## T-TODO-3: `pgvector` HNSW Index Migration at Scale (>10,000 Rows)
- **What:** Add a migration creating `USING hnsw (embedding vector_cosine_ops) WITH (m = 16, ef_construction = 64)` on `knowledge_chunks` and `promoted_faqs`.
- **Why:** Keeps nearest-neighbor query latency sub-10ms once the corpus or promoted FAQ table grows past 10,000 entries.
- **Pros:** Sub-linear ANN lookup at large dataset sizes.
- **Cons:** Hurts cold-start latency and memory footprint on Neon free tier when tables have <1,000 rows (currently ~28 knowledge chunks + <=500 promoted FAQs).
- **Context:** Per gstack Outside Voice review, exact brute-force scan in Go L1 RAM (<1 MB for 500 x 384-dim float32 vectors, <0.2 ms) and exact Postgres `pgvector` scan are strictly faster and lower-memory than HNSW below 1,000 rows.
- **Depends on / blocked by:** Dataset exceeding 10,000 rows or multi-tenant restaurant expansion.

## T-TODO-4: Multi-Region Active-Active Redis & Postgres Read Replicas
- **What:** Deploy regional Go gateways backed by replicated Redis and Postgres read replicas with write-forwarding for reservations and promotion writes.
- **Why:** Demonstrates geo-distributed low-latency reads and regional failover beyond a single cloud region.
- **Pros:** Strong distributed-systems story for high-traffic production deployments.
- **Cons:** Free-tier platforms (Render/Upstash/Neon) do not offer multi-region active-active; requires paid tiers and conflict-resolution testing.
- **Context:** Phase 1–5 prove multi-replica correctness locally via Docker Compose (`api-1`, `api-2`, Nginx LB, Redis, Postgres `pgvector`) and record it in the demo video.
- **Depends on / blocked by:** Post-hackathon hosting upgrade budget.
