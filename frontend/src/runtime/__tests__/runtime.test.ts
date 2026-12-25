import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { describe, expect, it } from "vitest";
import { formatBYOKFetchError } from "../byok-providers";
import {
  extractLocalConstraints,
  synthesizeGroundedReply,
} from "../local-grounder";
import { discoverPeer, isPeerAllowed, resolveSameOrigin } from "../manifest-loader";
import { stripSlyData } from "../sly-data";
import type { AgentManifest, MenuCorpus } from "../types";

const rootDir = resolve(import.meta.dirname, "../../../..");
const corpus = JSON.parse(
  readFileSync(resolve(rootDir, "frontend/public/data/menu-corpus.json"), "utf8")
) as MenuCorpus;
const manifest = JSON.parse(
  readFileSync(resolve(rootDir, "frontend/public/.well-known/agent-manifest.json"), "utf8")
) as AgentManifest;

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
  it("allows configured peer origins and blocks arbitrary origins", () => {
    expect(isPeerAllowed("http://localhost:4174", manifest)).toBe(true);
    expect(isPeerAllowed("https://peer-nutrition.masalamesh.dev", manifest)).toBe(true);
    expect(isPeerAllowed("https://evil.example", manifest)).toBe(false);
    expect(isPeerAllowed("javascript:alert(1)", manifest)).toBe(false);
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
