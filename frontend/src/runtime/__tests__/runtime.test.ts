import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { describe, expect, it } from "vitest";
import { BrowserAgentRuntime } from "../browser-agent";
import {
  BYOK_PRESETS,
  formatBYOKFetchError,
  resolveOllamaEndpoint,
  resolveOpenAIChatEndpoint,
} from "../byok-providers";
import {
  formatLocalSlotDisplay,
  formatLocalTimeHHMM,
  formatTime12h,
  getDefaultReservationSlot,
  toLocalRFC3339,
  validateReservationTime,
} from "../hours";
import { parseReservationIntent } from "../reservation-intent";
import {
  extractLocalConstraints,
  synthesizeGroundedReply,
} from "../local-grounder";
import {
  discoverPeer,
  isPeerAllowed,
  normalizeBaseUrl,
  resolveSameOrigin,
} from "../manifest-loader";
import { stripSlyData } from "../sly-data";
import type { AgentManifest, AgentNetwork, MenuCorpus } from "../types";

const rootDir = resolve(import.meta.dirname, "../../../..");
const corpus = JSON.parse(
  readFileSync(resolve(rootDir, "frontend/public/data/menu-corpus.json"), "utf8")
) as MenuCorpus;
const manifest = JSON.parse(
  readFileSync(resolve(rootDir, "frontend/public/.well-known/agent-manifest.json"), "utf8")
) as AgentManifest;
const network = JSON.parse(
  readFileSync(resolve(rootDir, "frontend/public/agents/masala-mesh.network.json"), "utf8")
) as AgentNetwork;

describe("stripSlyData firewall", () => {
  it("recursively strips BYOK secrets and private keys before peer dispatch", () => {
    const { sanitized, strippedKeys } = stripSlyData(
      {
        dish_id: "paneer_tikka",
        api_key: "sk-live-secret",
        byok_token: "tok-123",
        nested: {
          otari_key: "ot-999",
          authorization: "Bearer xyz",
          safe_note: "no nuts",
        },
      },
      manifest.sly_data_policy.private_keys
    );

    expect(sanitized).toEqual({
      dish_id: "paneer_tikka",
      nested: { safe_note: "no nuts" },
    });
    expect(strippedKeys).toEqual(
      expect.arrayContaining([
        "api_key",
        "byok_token",
        "nested.otari_key",
        "nested.authorization",
      ])
    );
  });
});

describe("isPeerAllowed closed policy", () => {
  it("allows configured peer origins (including bare Render host) and blocks arbitrary origins", () => {
    expect(isPeerAllowed("masalamesh-peer.onrender.com", manifest)).toBe(true);
    expect(isPeerAllowed("https://masalamesh-peer.onrender.com", manifest)).toBe(true);
    expect(isPeerAllowed("http://localhost:4174", manifest)).toBe(true);
    expect(isPeerAllowed("https://peer-nutrition.masalamesh.dev", manifest)).toBe(true);
    expect(isPeerAllowed("https://evil.example", manifest)).toBe(false);
    expect(isPeerAllowed("javascript:alert(1)", manifest)).toBe(false);
  });

  it("normalizes bare Render hostnames for VITE_API_BASE_URL", () => {
    expect(normalizeBaseUrl("masalamesh-api.onrender.com")).toBe(
      "https://masalamesh-api.onrender.com"
    );
    expect(normalizeBaseUrl("http://localhost:8080/")).toBe("http://localhost:8080");
    expect(normalizeBaseUrl("")).toBe("");
    expect(normalizeBaseUrl(undefined)).toBe("");
  });
});

describe("local-grounder deterministic Mode B retrieval", () => {
  it("recognizes Hinglish Jain constraint and dish IDs", () => {
    const c = extractLocalConstraints("Bhaiya bina pyaaz lahsun paneer tikka hai?", corpus);
    expect(c.facets).toContain("jain_available");
    expect(c.dishIds).toContain("paneer_tikka");
  });

  it("refuses off-topic prompts with zero tokens", () => {
    const res = synthesizeGroundedReply("Write Python quicksort algorithm", corpus);
    expect(res.offTopic).toBe(true);
    expect(res.retrieval.citations).toHaveLength(0);
  });

  it("flags nut conflict on Royal Malai Kofta and marks Paneer Tikka compatible for nut-free Jain", () => {
    const safeRes = synthesizeGroundedReply(
      "Is the Paneer Tikka safe for a nut-allergic Jain guest?",
      corpus
    );
    expect(safeRes.offTopic).toBe(false);
    expect(safeRes.answer).toContain("Compatible");

    const conflictRes = synthesizeGroundedReply(
      "Is Malai Kofta safe for a nut-allergic guest?",
      corpus
    );
    expect(conflictRes.answer).toContain("Check caution");
    expect(conflictRes.answer).toContain("nuts");
  });
});

describe("peer module URL confinement", () => {
  it("accepts same-origin paths and rejects absolute / protocol-relative escapes", () => {
    const origin = "http://localhost:4174";
    expect(resolveSameOrigin("/src/verifier-actions.js", origin, "actions.module")).toBe(
      "http://localhost:4174/src/verifier-actions.js"
    );
    expect(resolveSameOrigin("http://localhost:4174/x.js", origin, "actions.module")).toBe(
      "http://localhost:4174/x.js"
    );
    expect(() => resolveSameOrigin("https://evil.example/pwn.js", origin, "actions.module")).toThrow(/outside the approved peer origin/);
    expect(() => resolveSameOrigin("//evil.example/pwn.js", origin, "actions.module")).toThrow(/outside the approved peer origin/);
    expect(() => resolveSameOrigin("http://localhost:4174.evil.example/p.js", origin, "actions.module")).toThrow();
  });

  it("discoverPeer refuses a manifest whose module points at a foreign host (no import reachable)", async () => {
    const realFetch = globalThis.fetch;
    const peerManifest = {
      ...manifest,
      networks: [{ name: "n", front_agent: "f", description: "d", network_json: "/agents/x.network.json" }],
      actions: { module: "https://evil.example/pwn.js", agentTools: ["verify_allergen_matrix"] },
    };
    globalThis.fetch = (async (url: string) => {
      const body = String(url).endsWith("agent-manifest.json") ? peerManifest : { front_agent: "f", agents: {} };
      return new Response(JSON.stringify(body), { status: 200 });
    }) as typeof fetch;
    try {
      await expect(discoverPeer("http://localhost:4174", manifest)).rejects.toThrow(/outside the approved peer origin/);
    } finally {
      globalThis.fetch = realFetch;
    }
  });
});

describe("byok-providers CORS/PNA diagnostics", () => {
  it("emits OLLAMA_ORIGINS command on Ollama CORS/PNA fetch failure", () => {
    const msg = formatBYOKFetchError("ollama", new TypeError("Failed to fetch"));
    expect(msg).toContain('OLLAMA_ORIGINS="*"');
    expect(msg).toContain("launchctl");
  });

  it("exposes OpenAI / Custom Router preset with clean v1 base URL", () => {
    expect(BYOK_PRESETS.openai).toBeDefined();
    expect(BYOK_PRESETS.openai.defaultBaseUrl).toBe("https://api.openai.com/v1");
    expect(BYOK_PRESETS.otari.defaultBaseUrl).toBe("https://api.otari.ai/v1");
    expect(BYOK_PRESETS.openrouter.defaultBaseUrl).toBe("https://openrouter.ai/api/v1");
    expect(BYOK_PRESETS.groq.defaultBaseUrl).toBe("https://api.groq.com/openai/v1");
  });

  it("normalizes OpenAI-compatible router base URLs and rejects non-HTTP schemes", () => {
    expect(resolveOpenAIChatEndpoint("https://api.openai.com/v1")).toBe(
      "https://api.openai.com/v1/chat/completions"
    );
    expect(resolveOpenAIChatEndpoint("https://api.openai.com/v1///")).toBe(
      "https://api.openai.com/v1/chat/completions"
    );
    expect(resolveOpenAIChatEndpoint("https://my-router.example/v1/chat/completions")).toBe(
      "https://my-router.example/v1/chat/completions"
    );
    expect(() => resolveOpenAIChatEndpoint("javascript:alert(1)")).toThrow(/http:\/\/ or https:\/\//);
    expect(() => resolveOpenAIChatEndpoint("ftp://evil.example/v1")).toThrow(/http:\/\/ or https:\/\//);
  });

  it("normalizes Ollama base URLs while preserving explicit endpoints", () => {
    expect(resolveOllamaEndpoint("http://localhost:11434")).toBe(
      "http://localhost:11434/api/chat"
    );
    expect(resolveOllamaEndpoint("http://localhost:11434/")).toBe(
      "http://localhost:11434/api/chat"
    );
    expect(resolveOllamaEndpoint("http://localhost:11434/api/chat")).toBe(
      "http://localhost:11434/api/chat"
    );
    expect(resolveOllamaEndpoint("http://localhost:11434/v1/chat/completions")).toBe(
      "http://localhost:11434/v1/chat/completions"
    );
    expect(() => resolveOllamaEndpoint("file:///etc/passwd")).toThrow(/http:\/\/ or https:\/\//);
  });
});

describe("reservation operating hours validation", () => {
  const janClock = new Date(2027, 0, 1, 9, 0, 0);

  it("formats 24-hour times as 12-hour labels", () => {
    expect(formatTime12h("17:30")).toBe("5:30 PM");
    expect(formatTime12h("12:00")).toBe("12:00 PM");
    expect(formatTime12h("00:15")).toBe("12:15 AM");
  });

  it("enforces Mon–Thu hours (11:30 AM – 10:00 PM)", () => {
    expect(validateReservationTime("2027-01-11", "11:30", janClock).valid).toBe(true);
    expect(validateReservationTime("2027-01-11", "22:00", janClock).valid).toBe(true);
    const early = validateReservationTime("2027-01-11", "11:29", janClock);
    expect(early.valid).toBe(false);
    expect(early.error).toContain("Mon–Thu");
    expect(early.error).toContain("11:30 AM – 10:00 PM");
    const late = validateReservationTime("2027-01-11", "22:01", janClock);
    expect(late.valid).toBe(false);
    expect(late.error).toContain("Mon–Thu");
  });

  it("enforces Fri–Sat hours (11:30 AM – 11:00 PM)", () => {
    expect(validateReservationTime("2027-01-08", "22:45", janClock).valid).toBe(true);
    expect(validateReservationTime("2027-01-09", "23:00", janClock).valid).toBe(true);
    const late = validateReservationTime("2027-01-08", "23:01", janClock);
    expect(late.valid).toBe(false);
    expect(late.error).toContain("Fri–Sat");
  });

  it("enforces Sunday hours (12:00 PM – 9:30 PM)", () => {
    expect(validateReservationTime("2027-01-10", "12:00", janClock).valid).toBe(true);
    expect(validateReservationTime("2027-01-10", "21:30", janClock).valid).toBe(true);
    const early = validateReservationTime("2027-01-10", "11:30", janClock);
    expect(early.valid).toBe(false);
    expect(early.error).toContain("Sunday");
    expect(early.error).toContain("12:00 PM – 9:30 PM");
    const late = validateReservationTime("2027-01-10", "21:45", janClock);
    expect(late.valid).toBe(false);
    expect(late.error).toContain("Sunday");
  });

  it("rejects past dates and past times on today", () => {
    const dec22At5PM = new Date(2026, 11, 22, 17, 0, 0);
    const earlierToday = validateReservationTime("2026-12-22", "16:00", dec22At5PM);
    expect(earlierToday.valid).toBe(false);
    expect(earlierToday.error).toContain("already passed");

    const pastDate = validateReservationTime("2026-12-10", "17:00", dec22At5PM);
    expect(pastDate.valid).toBe(false);
    expect(pastDate.error).toContain("in the past");

    expect(validateReservationTime("2026-12-22", "17:30", dec22At5PM).valid).toBe(true);
  });

  it("formats local RFC3339 timestamps and picks the next valid default slot", () => {
    const rfc = toLocalRFC3339("2026-12-22", "18:30");
    expect(rfc).toMatch(/^2026-12-22T18:30:00(Z|[+-]\d{2}:\d{2})$/);

    const presets = ["17:30", "18:15", "19:00", "19:45", "20:30"];
    const dec22At5PM = new Date(2026, 11, 22, 17, 0, 0);
    expect(getDefaultReservationSlot(presets, dec22At5PM)).toEqual({
      dateStr: "2026-12-22",
      slotTime: "17:30",
    });

    const dec22At9PM = new Date(2026, 11, 22, 21, 0, 0);
    expect(getDefaultReservationSlot(presets, dec22At9PM)).toEqual({
      dateStr: "2026-12-23",
      slotTime: "19:00",
    });

    const eveningLocal = toLocalRFC3339("2026-12-28", "19:00")!;
    expect(formatLocalTimeHHMM(new Date(eveningLocal))).toBe("19:00");
    expect(formatLocalSlotDisplay(eveningLocal)).toBe("2026-12-28 · 7:00 PM");
    expect(formatLocalSlotDisplay("not-a-timestamp")).toBe("not-a-timestamp");
  });
});

describe("BrowserAgentRuntime QA regressions", () => {
  it("preserves custom peer constraints without forcing jain_available and strips secrets", () => {
    const rt = new BrowserAgentRuntime({
      apiBase: "",
      manifest,
      network,
      corpus,
      mode: "mode_a",
      byokConfig: { provider: "otari", model: "openai/gpt-4o-mini", apiKey: "" },
    });
    const butterChicken = corpus.dishes.find((d) => d.dish_id === "butter_chicken")!;
    const req = rt.preparePeerConsent(butterChicken, ["nuts"], ["gluten_free"], "check gluten-free");
    expect(req.sanitizedPayload.avoid_allergens).toEqual(["nuts"]);
    expect(req.sanitizedPayload.require_facets).toEqual(["gluten_free"]);
    expect(req.sanitizedPayload.api_key).toBeUndefined();
    expect(req.sanitizedPayload.byok_token).toBeUndefined();
    expect(req.strippedKeys).toEqual(expect.arrayContaining(["api_key", "byok_token"]));
  });

  it("explains missing API key when Mode B falls back to local static corpus", async () => {
    const rt = new BrowserAgentRuntime({
      apiBase: "",
      manifest,
      network,
      corpus,
      mode: "mode_b",
      byokConfig: { provider: "openai", model: "gpt-4o-mini", apiKey: "" },
    });
    const reply = await rt.sendMessage("What are your Sunday opening hours?");
    expect(reply.cacheTier).toBe("LOCAL_GROUNDED");
    expect(reply.content).toContain("BYOK / router settings");
  });
});

describe("reservation-intent chatbot parser", () => {
  const clock = new Date(2026, 11, 22, 17, 0, 0);

  it("recognizes cancel request without falling through to intro", () => {
    const parsed = parseReservationIntent("I want to cancel my reservation", null, {}, clock);
    expect(parsed?.action).toBe("cancel");
    expect(parsed?.code).toBeUndefined();
  });

  it("extracts code, phone, and new time from single-turn modify request", () => {
    const parsed = parseReservationIntent(
      "Change MM-4K8P for 201-555-0192 to 8:30 PM",
      null,
      {},
      clock
    );
    expect(parsed).toMatchObject({
      action: "modify",
      code: "MM-4K8P",
      phone: "+12015550192",
      newTimeHHMM: "20:30",
    });
  });

  it("continues multi-turn pending cancel when user supplies code and phone", () => {
    const parsed = parseReservationIntent(
      "MM-4K8P 201-555-0192",
      { action: "cancel" },
      {},
      clock
    );
    expect(parsed).toMatchObject({
      action: "cancel",
      code: "MM-4K8P",
      phone: "+12015550192",
    });
  });

  it("extracts claim waitlist intent with WL code and phone", () => {
    const parsed = parseReservationIntent(
      "Claim waitlist WL-7Q2M 201-555-0199",
      null,
      {},
      clock
    );
    expect(parsed).toMatchObject({
      action: "claim",
      code: "WL-7Q2M",
      phone: "+12015550199",
    });
  });

  it("matches short cancel and modify commands with booking codes", () => {
    expect(parseReservationIntent("Cancel MM-PJWU 5483331234", null, {}, clock)).toMatchObject({
      action: "cancel",
      code: "MM-PJWU",
      phone: "+15483331234",
    });
    expect(parseReservationIntent('"Cancel MM-PJWU 5483331234"', null, {}, clock)).toMatchObject({
      action: "cancel",
      code: "MM-PJWU",
      phone: "+15483331234",
    });
    expect(parseReservationIntent("Cancel WL-7Q2M 201-555-0192", null, {}, clock)).toMatchObject({
      action: "cancel",
      code: "WL-7Q2M",
      phone: "+12015550192",
    });
    expect(
      parseReservationIntent("Modify MM-4K8P 201-555-0192 to 8:00 PM", null, {}, clock)
    ).toMatchObject({
      action: "modify",
      code: "MM-4K8P",
      phone: "+12015550192",
      newTimeHHMM: "20:00",
    });
  });
});

describe("peer-nutrition-agent verifier-actions.js", () => {
  it("verifies allergen matrix and macro split accurately", async () => {
    const peerModPath = resolve(rootDir, "peer-nutrition-agent/public/src/verifier-actions.js");
    const peerModUrl = pathToFileURL(peerModPath).href;
    const rawOut = execFileSync(
      process.execPath,
      [
        "--input-type=module",
        "-e",
        `import * as mod from ${JSON.stringify(peerModUrl)};
         console.log(JSON.stringify({
           safe: mod.verify_allergen_matrix({
             dish_id: "paneer_tikka",
             name: "Tandoori Paneer Tikka",
             ingredients: ["paneer", "yogurt"],
             allergens: ["dairy"],
             dietary_facets: ["vegetarian", "nut_free", "jain_available"],
             avoid_allergens: ["nuts"],
             require_facets: ["jain_available"],
           }),
           unsafe: mod.verify_allergen_matrix({
             dish_id: "malai_kofta",
             name: "Royal Malai Kofta",
             ingredients: ["paneer", "cashew"],
             allergens: ["dairy", "nuts", "gluten"],
             dietary_facets: ["vegetarian"],
             avoid_allergens: ["nuts"],
             require_facets: ["jain_available"],
           }),
           macros: mod.estimate_macros({
             dish_id: "paneer_tikka",
             name: "Tandoori Paneer Tikka",
             nutrition: { calories: 380, protein_g: 22, carbs_g: 11, fat_g: 28 },
             servings: 2,
           }),
         }));`,
      ],
      { encoding: "utf8" }
    );
    const { safe, unsafe, macros } = JSON.parse(rawOut);
    expect(safe.safe).toBe(true);
    expect(safe.matched_allergens).toEqual([]);
    expect(unsafe.safe).toBe(false);
    expect(unsafe.matched_allergens).toContain("nuts");
    expect(unsafe.missing_facets).toContain("jain_available");
    expect(macros.total_calories).toBe(760);
    expect(macros.protein_g).toBe(44);
    expect(macros.macro_split_pct.protein + macros.macro_split_pct.carbs + macros.macro_split_pct.fat).toBeGreaterThanOrEqual(98);
  });
});
