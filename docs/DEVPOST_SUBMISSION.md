# MasalaMesh — Devpost Submission & Demo Script

Target: **Cognizant Open Agentic Web Challenge** (`cognizant-agenticweb.devpost.com`, deadline **Jan 11, 2027 16:00 UTC**).

---

## Devpost Copy (Ready to Paste)

### Tagline
Modern Indian bistro on the Open Agentic Web (WWAW 0.3) backed by a Go distributed cache, zero-token guardrail, and 30-distinct-IP FAQ promotion gateway.

### Inspiration
Most restaurant chatbots burn expensive LLM tokens answering the same opening-hours and allergen questions over and over, while forcing visitors to either trust an opaque backend with their API keys or paste keys into a raw developer console. We wanted to build a site that **feels like a real neighborhood bistro** first, **honors the Open Agentic Web (WWAW MVP Profile 0.3)** contract end-to-end, and demonstrates production **distributed systems engineering** under the hood.

### What it does
- **Warm Bistro Storefront & Live Reservations:** Full regional Indian menu with instant dietary/allergen filtering (`Vegetarian`, `Vegan`, `Jain`, `Gluten-Free`, `Nut-Free`, `Halal`), House Signatures photography, and a Resy-style reservation flow with custom seating times, day-of-week dining hours validation, past-date/time rejection, and transactional `Idempotency-Key` replay protection.
- **Unified Concierge (`Ask Our Host`):** Works immediately out-of-the-box via our **Go 1.26 Managed Gateway** OR switches inside one **BYOK / router settings** dropdown to **OpenAI / Custom Router**, **Mozilla Otari**, **OpenRouter**, **Google Gemini**, **Groq Cloud**, or **Local Ollama** (keys stored strictly in `sessionStorage`, sent directly from browser to provider).
- **Cross-Origin WWAW Peer Discovery (`NutriVerify`):** Click **Allergen & nutrition check** on any dish to open an explicit origin consent modal, toggle allergens/dietary facets live, inspect the `sly_data`-sanitized payload (credentials stripped before dispatch), and call an independent cross-origin ESM peer agent (`masalamesh-peer`).
- **Revealable Engine X-Ray (`Inspect Engine`):** Shows live cache-tier badges, `/.well-known/agent-manifest.json` + `.network.json` artifacts, booking `Replay Same Key`, and an on-demand Server-Sent Events (SSE) Telemetry Drawer with an isolated 35-IP promotion burst simulator.

### How we built it
- **Frontend & Peer Agent (TypeScript / React / Vite / Tailwind v4):** Browser-first WWAW MVP 0.3 runtime orchestrating both Managed Gateway and BYOK flows, deterministic client-side corpus grounding (`<25 KB` JSON), and an independent cross-origin peer nutrition verifier served with CORS headers.
- **Go 1.26 Distributed Gateway (`backend/`):**
  - **Admission & Privacy:** Rightmost trusted proxy hop extraction → `HMAC-SHA256(pepper, ip)` (raw IPs never leave Go).
  - **Two-Tier Cache with Dietary Safety:** Bounded L1 LRU + 384-dim cosine scan in Go RAM (`>= 0.96` threshold **plus** exact symbolic set equality on `dietary_facets` and `dish_ids` to prevent nut/dairy or Jain/vegan collisions), backed by versioned Redis L2 keys (`v{ver}:promoted:{hash}`).
  - **Single-Round-Trip Upstash Lua:** `token_bucket_and_cache.lua` combines rate limiting + exact L2 lookup; `distinct_ip_promote.lua` uses a per-key CSPRNG salt sharing the exact 24h TTL of the cap-31 IP set and atomically `XADD`s to a durable Redis Stream (`promo:stream`) at 30 distinct IPs.
  - **Resilience:** `singleflight` coalescing with owner-token Redis NX locks (`lock_release.lua`), raw-cosine `< 0.35` + zero-BM25 0-token off-topic refusal, 3-state circuit breaker (`Groq → Gemini Flash → menu card`), and `XREADGROUP` worker committing idempotently to PostgreSQL (`pgvector`) before `XACK`.
- **Deployment:** Single `render.yaml` Blueprint (Go Docker Web Service + 2 always-on Render Static Sites) paired with Neon PostgreSQL (`pgvector`) and Upstash Redis (TLS).

### Challenges we ran into
1. **Preventing dietary semantic cache collisions:** High-cosine embeddings treat *"Is Paneer Tikka safe for a nut allergy?"* and *"Is Paneer Tikka safe for a dairy allergy?"* nearly identically. Enforcing exact symbolic set equality on `dietary_facets` and `dish_ids` alongside `cosine >= 0.96` eliminated false safety hits.
2. **Durability & double-counting in 30-IP promotion:** Midnight salt rotation double-counted IPs, and fire-and-forget goroutines dropped promotions on restarts. Moving to a per-key CSPRNG salt + atomic Lua `XADD` onto a Redis Stream (`XREADGROUP` + `XACK` after Postgres upsert) fixed both, and version-scoping keys (`...:v<ver>`) fixed re-promotion after corpus invalidation.
3. **Keeping WWAW browser-first security airtight:** We added `resolveSameOrigin` so a peer manifest can never redirect dynamic `import()` outside the allowlisted origin, kept real BYOK keys strictly out of `preparePeerConsent`, and never stored keys in `localStorage`, cookies, or backend memory.

### Accomplishments that we're proud of
- `54.37 ns/op` L1 exact cache hits and `0.163 ms/op` 500-vector 384-dim semantic scans in Go RAM (Apple M4 Pro, zero network hops).
- `98.0%` upstream LLM call reduction under 50x concurrent cache-miss bursts via `singleflight`.
- `0` production npm vulnerabilities, zero hardcoded secrets, zero `innerHTML` / `localStorage` usage, and full `-race` test coverage across all Go packages.
- A restaurant interface that genuinely looks inviting while letting technical judges inspect every layer on demand.

### What we learned
- Free-tier constraints force better architecture: moving semantic vector scans from Redis into Go L1 RAM (768 KB for 500 vectors) saved latency, money, and complexity over RediSearch.
- Separating diner UX from engineering telemetry makes both audiences happier — diners aren't overwhelmed, and judges get live proof in one click.

### What's next
- Post-promotion HyperLogLog unique-reach analytics (`T-TODO-1`).
- Optional browser WebLLM (WebGPU) provider for zero-download local inference (`T-TODO-2`).
- `pgvector` HNSW migration once promoted FAQs exceed 10,000 rows (`T-TODO-3`).
- Multi-region active-active Redis and Postgres read replicas (`T-TODO-4`).

### Built with
`go`, `react`, `typescript`, `vite`, `tailwindcss`, `redis`, `lua`, `postgresql`, `pgvector`, `docker`, `nginx`, `render`, `neon`, `upstash`, `groq`, `gemini`, `wwaw`

---

## `<2 Minute` YouTube Demo Script (Target: 1:50)

**Before recording:**
- Open the flagship live URL (`https://masalamesh.onrender.com`) in Chrome at 1280×720 or 1440×900.
- Toggle **Inspect Engine** once beforehand to wake the Render backend so it shows `Gateway Ready`. Turn **Inspect Engine** back OFF before pressing Record.

| Time | On Screen | Narration (read naturally) |
| :--- | :--- | :--- |
| **0:00 – 0:20** | Scroll hero → **House Signatures** → **Our Menu** → filter `Jain` + `Nut-Free` → scroll to **Reserve Your Table** (briefly show dynamic hours & past-time error). | "This is MasalaMesh Kitchen — an Open Agentic Web Indian bistro built for the Cognizant Challenge. It looks and feels like a real neighborhood restaurant, with dietary filtering, live dining-hours validation, and past-time blocking." |
| **0:20 – 0:45** | Click **Ask Our Host** → expand `4 website actions connected` → expand `BYOK / router settings` → show dropdown switching from **Managed Gateway** to **OpenAI / Custom Router** (showing Base URL + Model + API Key note) and back. | "Inside Ask Our Host, visitors can see the 4 connected WWAW actions and live agent status. By default, it runs on our Go Managed Gateway with zero API keys required — or anyone can pick OpenAI, Mozilla Otari, OpenRouter, Gemini, Groq, or local Ollama in one dropdown, sending their key directly from browser `sessionStorage` with zero backend exposure." |
| **0:45 – 1:10** | Close drawer → click **Allergen & nutrition check** on *Paneer Tikka* → toggle `Dairy` or `Nuts` inside consent modal → point to `sly_data Firewall` stripped fields & sanitized JSON → click **Approve Check** → show verified result & green **Nutrition Verifier** pill. | "Clicking allergen check triggers cross-origin WWAW peer discovery to an independent verifier origin. The consent modal lets diners customize allergens, previews the exact `sly_data`-sanitized payload with credentials stripped, and verifies macros and cross-contamination rules after approval." |
| **1:10 – 1:40** | Click **Inspect Engine** → send `"Write Python quicksort algorithm"` (highlight `GUARDRAIL_REFUSAL`, 0 tokens) → book a table, click **Replay Same Key** (highlight `HTTP 200 Idempotent Replay`) → open **Telemetry Stream** → click **Fire 35-IP Burst (sim: isolated)** and watch the bar hit `30/30 PROMOTED`. | "Under Inspect Engine, judges see the distributed systems core in Go. Off-topic prompts are refused in sub-millisecond with zero LLM tokens. Bookings replay idempotently using transactional Postgres keys. And when 30 distinct IPs ask the same question, a per-key salted Redis Lua script atomically queues a durable Stream job — shown here via our isolated 35-IP simulator streaming live over SSE." |
| **1:40 – 1:50** | Show **Manifest** modal (`/.well-known/agent-manifest.json`) briefly, then pull back to hero. | "WWAW MVP 0.3 conformant, race-tested in Go, singleflight-coalesced, and live via Render, Neon `pgvector`, and Upstash Redis. Thanks for watching!" |
