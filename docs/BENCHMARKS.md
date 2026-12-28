# MasalaMesh Benchmarks & Free-Tier Resource Budget

Captured on **2026-12-23** on **Apple M4 Pro (darwin/arm64)** with **Go 1.26.5**.

---

## 1. Go Micro-Benchmarks

Command:
```bash
cd backend && go test -bench=. -benchmem -run=^$ ./internal/cache ./internal/admission ./internal/rag
```

| Benchmark | Iterations | Latency (`ns/op`) | Latency (`ms/op`) | Bytes/op | Allocs/op | Target |
| :--- | ---: | ---: | ---: | ---: | ---: | :--- |
| `BenchmarkL1ExactHit-12` | 22,354,251 | `54.37 ns` | `0.00005 ms` | `240 B` | `1` | `< 0.5 ms` |
| `BenchmarkL1SemanticScan500Vectors-12` (500 × 384-dim + symbolic guard) | 7,134 | `162,599 ns` | `0.163 ms` | `4,832 B` | `193` | `< 0.20 ms` |
| `BenchmarkCanonicalizeAndSymbolicExtract-12` | 96,156 | `11,152 ns` | `0.011 ms` | `4,344 B` | `116` | `< 0.10 ms` |
| `BenchmarkOffTopicGuardrailRefusal-12` | 86,686 | `12,310 ns` | `0.012 ms` | `12,032 B` | `19` | `< 1.0 ms` |

**Key takeaway:** Scanning 500 promoted 384-dim FAQ vectors directly in Go L1 RAM takes **0.163 ms** with zero Redis/Postgres network hops and only **768 KB** of float32 memory.

---

## 2. End-to-End HTTP Latency Percentiles (Go Gateway + Real Lua via `miniredis`)

Command:
```bash
cd backend && go test -v -run=TestLatencyPercentilesReport ./internal/api
```

| Path | Samples | p50 | p95 | p99 | Tokens Used |
| :--- | ---: | ---: | ---: | ---: | ---: |
| `L1_EXACT` (`/v1/agent/infer`) | 200 | `0.020 ms` | `0.043 ms` | `0.116 ms` | `0` (`420` saved) |
| `GUARDRAIL_REFUSAL` (incl. Lua Token Bucket) | 200 | `0.361 ms` | `0.602 ms` | `0.707 ms` | `0` (`420` saved) |
| `SINGLEFLIGHT_50X` (50 concurrent identical misses) | 50 | — | — | — | **1 upstream call (98.0% reduction)** |

*Note: Local loopback excludes WAN RTT to Render/Upstash/Neon (~15–35 ms Redis hit in production, ~400–750 ms live Groq miss).*

---

## 3. Free-Tier Resource Budget (Production Sizing)

| Resource | Free-Tier Ceiling | MasalaMesh Budget | Headroom |
| :--- | :--- | :--- | :--- |
| **Render RAM** | 512 MB | ~25 MB Go binary + ~8 MB L1 LRU (1k) + 768 KB vectors (500) + ~2 MB SSE (50) + ~10 MB pools = **~46 MB peak RSS** | > 460 MB |
| **Upstash Redis Commands** | 500,000 / mo | L1 hit: **0 cmds** · L1 miss / L2 check: **1 `EVALSHA`** · Miss + promotion track: **+1 `EVALSHA`** | ~250k+ misses/mo |
| **Upstash Connections** | Strict cap | Single multiplexed `go-redis` pool + 1 Pub/Sub hint listener (optional) | Well within cap |
| **Neon Postgres Cold Start** | 5-min sleep (1–3s wake) | Exact scan (<1k rows, no HNSW cold-index penalty) + `/healthz` mount ping + static menu fallback | Transparent to user |
| **Frontend Bundle (`dist/`)** | Render Static Site *(or Cloudflare Pages / Netlify)* | JS `349.80 kB` (`103.03 kB` gzip) · CSS `45.13 kB` (`8.98 kB` gzip) | Always-on static edge |
| **Peer Origin (`dist/`)** | Render Static Site *(or Cloudflare Pages / Netlify)* | JS `3.34 kB` (`1.52 kB` gzip) · Pure ESM tool module `4.51 kB` | Always-on static edge |
