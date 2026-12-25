import type { BYOKConfig, BYOKProviderID } from "./types";

const SESSION_KEY_PREFIX = "masalamesh_byok_key_";

export interface ProviderPreset {
  id: BYOKProviderID;
  label: string;
  defaultModel: string;
  defaultBaseUrl: string;
  requiresKey: boolean;
  note: string;
}

export const BYOK_PRESETS: Record<BYOKProviderID, ProviderPreset> = {
  otari: {
    id: "otari",
    label: "Mozilla Otari",
    defaultModel: "openai/gpt-4o-mini",
    defaultBaseUrl: "https://api.otari.ai/v1/chat/completions",
    requiresKey: true,
    note: "Open-source LLM router recommended by the Open Agentic Web Challenge.",
  },
  openrouter: {
    id: "openrouter",
    label: "OpenRouter",
    defaultModel: "meta-llama/llama-3.1-8b-instruct:free",
    defaultBaseUrl: "https://openrouter.ai/api/v1/chat/completions",
    requiresKey: true,
    note: "Supports CORS direct from browsers with free-tier open models.",
  },
  gemini: {
    id: "gemini",
    label: "Google Gemini",
    defaultModel: "gemini-2.0-flash",
    defaultBaseUrl: "https://generativelanguage.googleapis.com/v1beta/models",
    requiresKey: true,
    note: "Direct browser call using x-goog-api-key header (sessionStorage only).",
  },
  groq: {
    id: "groq",
    label: "Groq Cloud",
    defaultModel: "llama-3.1-8b-instant",
    defaultBaseUrl: "https://api.groq.com/openai/v1/chat/completions",
    requiresKey: true,
    note: "Ultra-low-latency direct browser inference.",
  },
  ollama: {
    id: "ollama",
    label: "Local Ollama",
    defaultModel: "llama3.2:3b",
    defaultBaseUrl: "http://localhost:11434/api/chat",
    requiresKey: false,
    note: "100% local on your machine. Requires OLLAMA_ORIGINS=\"*\" for HTTPS sites.",
  },
};

/**
 * Loads BYOK API key from sessionStorage ONLY (never localStorage, never cookies).
 */
export function loadBYOKKey(provider: BYOKProviderID): string {
  try {
    if (typeof sessionStorage === "undefined") return "";
    return sessionStorage.getItem(SESSION_KEY_PREFIX + provider) || "";
  } catch {
    return "";
  }
}

export function saveBYOKKey(provider: BYOKProviderID, key: string): void {
  try {
    if (typeof sessionStorage === "undefined") return;
    if (key.trim() === "") {
      sessionStorage.removeItem(SESSION_KEY_PREFIX + provider);
    } else {
      sessionStorage.setItem(SESSION_KEY_PREFIX + provider, key.trim());
    }
  } catch {
    // Ignore storage quota/privacy mode errors; key still lives in React state memory.
  }
}

export function clearAllBYOKKeys(): void {
  try {
    if (typeof sessionStorage === "undefined") return;
    for (const id of Object.keys(BYOK_PRESETS) as BYOKProviderID[]) {
      sessionStorage.removeItem(SESSION_KEY_PREFIX + id);
    }
  } catch {
    // No-op
  }
}

/**
 * Classifies browser-direct fetch failures (CORS, Chrome Private Network Access,
 * Ollama 403 origin blocks) and returns copy-pasteable setup guidance.
 */
export function formatBYOKFetchError(provider: BYOKProviderID, err: unknown): string {
  const msg = err instanceof Error ? err.message : String(err);
  const isNetworkOrCORS = err instanceof TypeError || /failed to fetch|cors|network|blocked/i.test(msg);

  if (provider === "ollama" && (isNetworkOrCORS || /403|forbidden/i.test(msg))) {
    return (
      `Local Ollama blocked the browser request (CORS or Chrome Private Network Access). ` +
      `Restart Ollama with: OLLAMA_ORIGINS="*" ollama serve (macOS: launchctl setenv OLLAMA_ORIGINS "*" and restart Ollama).`
    );
  }
  if (isNetworkOrCORS) {
    return `Browser-direct ${BYOK_PRESETS[provider].label} call failed (likely CORS or network block): ${msg}. Try OpenRouter, Gemini, or local Ollama with OLLAMA_ORIGINS="*".`;
  }
  return `${BYOK_PRESETS[provider].label} error: ${msg}`;
}

/**
 * Calls the visitor's chosen LLM provider DIRECTLY from the browser.
 * MasalaMesh backend NEVER receives the API key.
 */
export async function callBYOKProvider(
  config: BYOKConfig,
  systemPrompt: string,
  userPrompt: string
): Promise<{ text: string; providerLabel: string; latencyMs: number }> {
  const preset = BYOK_PRESETS[config.provider];
  const endpoint = (config.baseUrl || preset.defaultBaseUrl).trim();
  const model = (config.model || preset.defaultModel).trim();
  const start = performance.now();

  if (preset.requiresKey && !config.apiKey.trim()) {
    throw new Error(`${preset.label} requires an API key (stored only in sessionStorage).`);
  }

  try {
    if (config.provider === "ollama") {
      const res = await fetch(endpoint, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          model,
          stream: false,
          messages: [
            { role: "system", content: systemPrompt },
            { role: "user", content: userPrompt },
          ],
        }),
      });
      if (!res.ok) {
        throw new Error(`HTTP ${res.status} (${res.statusText})`);
      }
      const data = (await res.json()) as { message?: { content?: string } };
      const text = data.message?.content?.trim();
      if (!text) throw new Error("Empty response from Ollama.");
      return { text, providerLabel: `ollama:${model}`, latencyMs: performance.now() - start };
    }

    if (config.provider === "gemini") {
      const url = `${endpoint.replace(/\/+$/, "")}/${encodeURIComponent(model)}:generateContent`;
      const res = await fetch(url, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "x-goog-api-key": config.apiKey.trim(),
        },
        body: JSON.stringify({
          systemInstruction: { parts: [{ text: systemPrompt }] },
          contents: [{ parts: [{ text: userPrompt }] }],
          generationConfig: { temperature: 0.1, maxOutputTokens: 256 },
        }),
      });
      if (!res.ok) throw new Error(`HTTP ${res.status} (${res.statusText})`);
      const data = (await res.json()) as {
        candidates?: Array<{ content?: { parts?: Array<{ text?: string }> } }>;
      };
      const text = data.candidates?.[0]?.content?.parts?.[0]?.text?.trim();
      if (!text) throw new Error("Empty response from Gemini.");
      return { text, providerLabel: `gemini:${model}`, latencyMs: performance.now() - start };
    }

    // OpenAI-compatible path: Otari, OpenRouter, Groq
    const res = await fetch(endpoint, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        Authorization: `Bearer ${config.apiKey.trim()}`,
      },
      body: JSON.stringify({
        model,
        temperature: 0.1,
        max_tokens: 256,
        messages: [
          { role: "system", content: systemPrompt },
          { role: "user", content: userPrompt },
        ],
      }),
    });
    if (!res.ok) throw new Error(`HTTP ${res.status} (${res.statusText})`);
    const data = (await res.json()) as {
      choices?: Array<{ message?: { content?: string } }>;
    };
    const text = data.choices?.[0]?.message?.content?.trim();
    if (!text) throw new Error(`Empty response from ${preset.label}.`);
    return { text, providerLabel: `${config.provider}:${model}`, latencyMs: performance.now() - start };
  } catch (err) {
    throw new Error(formatBYOKFetchError(config.provider, err));
  }
}

export async function testBYOKConnection(
  config: BYOKConfig
): Promise<{ ok: boolean; message: string; latencyMs?: number }> {
  try {
    const res = await callBYOKProvider(
      config,
      "Reply with exactly OK.",
      "Connection check."
    );
    return {
      ok: true,
      message: `Connected to ${res.providerLabel} in ${res.latencyMs.toFixed(0)} ms.`,
      latencyMs: res.latencyMs,
    };
  } catch (err) {
    return {
      ok: false,
      message: err instanceof Error ? err.message : String(err),
    };
  }
}
