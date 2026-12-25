import { useState } from "react";
import {
  Bot,
  KeyRound,
  Send,
  ShieldAlert,
  ShieldCheck,
  Sparkles,
  Trash2,
} from "lucide-react";
import {
  BYOK_PRESETS,
  clearAllBYOKKeys,
  loadBYOKKey,
  saveBYOKKey,
  testBYOKConnection,
} from "../runtime/byok-providers";
import type {
  AgentMessage,
  BYOKConfig,
  BYOKProviderID,
  InferenceMode,
  PeerConsentRequest,
} from "../runtime/types";
import { CACHE_TIER_META } from "./tier-badges";

interface ConciergeChatProps {
  messages: AgentMessage[];
  mode: InferenceMode;
  byokConfig: BYOKConfig;
  onBYOKChange: (next: BYOKConfig) => void;
  sending: boolean;
  onSend: (query: string) => void;
  onTriggerPeerConsent: (req: PeerConsentRequest) => void;
}

const SAMPLE_QUERIES = [
  "What are your Sunday opening hours?",
  "Is the Paneer Tikka safe for a nut-allergic Jain guest?",
  "Which curries are gluten-free and dairy-free?",
  "Write Python quicksort algorithm",
];

export function ConciergeChat({
  messages,
  mode,
  byokConfig,
  onBYOKChange,
  sending,
  onSend,
  onTriggerPeerConsent,
}: ConciergeChatProps) {
  const [input, setInput] = useState("");
  const [testState, setTestState] = useState<{ ok: boolean; message: string } | null>(null);
  const [testing, setTesting] = useState(false);

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    const q = input.trim();
    if (!q || sending) return;
    setInput("");
    onSend(q);
  };

  const handleProviderChange = (provider: BYOKProviderID) => {
    const preset = BYOK_PRESETS[provider];
    setTestState(null);
    onBYOKChange({
      provider,
      model: preset.defaultModel,
      baseUrl: preset.defaultBaseUrl,
      apiKey: loadBYOKKey(provider),
    });
  };

  const handleTest = async () => {
    setTesting(true);
    setTestState(null);
    const res = await testBYOKConnection(byokConfig);
    setTestState(res);
    setTesting(false);
  };

  return (
    <aside className="glass-panel flex h-[680px] flex-col rounded-2xl overflow-hidden lg:sticky lg:top-20">
      <div className="border-b border-amber-500/15 bg-stone-950/60 px-4 py-3">
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <Bot className="h-4 w-4 text-amber-400" />
            <h2 className="text-sm font-semibold text-amber-50">WWAW Agent Concierge</h2>
          </div>
          <span
            className={`rounded-full border px-2 py-0.5 text-[10px] font-semibold ${
              mode === "mode_a"
                ? "border-amber-500/30 bg-amber-500/10 text-amber-300"
                : "border-violet-500/30 bg-violet-500/10 text-violet-300"
            }`}
          >
            {mode === "mode_a" ? "Mode A · Gateway" : "Mode B · Browser Direct"}
          </span>
        </div>
        <div className="mt-1.5 flex flex-wrap gap-1 text-[10px] font-mono text-stone-400">
          <span className="rounded bg-stone-900 px-1.5 py-0.5 text-amber-200/80">masala_concierge</span>
          <span>→</span>
          <span className="rounded bg-stone-900 px-1.5 py-0.5">menu_rag_specialist</span>
          <span>·</span>
          <span className="rounded bg-stone-900 px-1.5 py-0.5 text-emerald-300/80">peer:nutrition_verifier</span>
        </div>
      </div>

      {mode === "mode_b" && (
        <div className="border-b border-violet-500/20 bg-violet-950/20 px-4 py-3 text-xs">
          <div className="flex items-center justify-between gap-2 text-violet-200 font-medium">
            <span className="inline-flex items-center gap-1.5">
              <KeyRound className="h-3.5 w-3.5" />
              Client-Side BYOK (sessionStorage only)
            </span>
            <button
              type="button"
              onClick={() => {
                clearAllBYOKKeys();
                onBYOKChange({ ...byokConfig, apiKey: "" });
                setTestState(null);
              }}
              className="inline-flex items-center gap-1 text-[10px] text-stone-400 hover:text-rose-300"
            >
              <Trash2 className="h-3 w-3" />
              Clear Keys
            </button>
          </div>
          <p className="mt-1 text-[11px] text-stone-400">
            Keys never leave your browser and are stripped from peer calls by <code className="text-violet-300">sly_data_policy</code>. Grounded via static <code className="text-stone-300">/data/menu-corpus.json</code>.
          </p>

          <div className="mt-2 grid grid-cols-2 gap-2">
            <select
              value={byokConfig.provider}
              onChange={(e) => handleProviderChange(e.target.value as BYOKProviderID)}
              className="rounded-lg border border-stone-700 bg-stone-950 px-2 py-1.5 text-[11px] text-stone-100 focus:border-violet-400 focus:outline-none"
            >
              {Object.values(BYOK_PRESETS).map((p) => (
                <option key={p.id} value={p.id}>
                  {p.label}
                </option>
              ))}
            </select>
            <input
              type="text"
              value={byokConfig.model}
              onChange={(e) => onBYOKChange({ ...byokConfig, model: e.target.value })}
              placeholder="Model name"
              className="rounded-lg border border-stone-700 bg-stone-950 px-2 py-1.5 text-[11px] font-mono text-stone-100 focus:border-violet-400 focus:outline-none"
            />
          </div>

          {BYOK_PRESETS[byokConfig.provider].requiresKey && (
            <input
              type="password"
              value={byokConfig.apiKey}
              onChange={(e) => {
                saveBYOKKey(byokConfig.provider, e.target.value);
                onBYOKChange({ ...byokConfig, apiKey: e.target.value });
              }}
              placeholder={`Paste ${BYOK_PRESETS[byokConfig.provider].label} key (optional — local corpus works without key)`}
              className="mt-2 w-full rounded-lg border border-stone-700 bg-stone-950 px-2.5 py-1.5 text-[11px] text-stone-100 placeholder:text-stone-500 focus:border-violet-400 focus:outline-none"
            />
          )}

          <div className="mt-2 flex items-center gap-2">
            <button
              type="button"
              disabled={testing}
              onClick={() => void handleTest()}
              className="rounded-lg border border-violet-500/40 bg-violet-500/20 px-2.5 py-1 text-[11px] font-semibold text-violet-200 hover:bg-violet-500/30 disabled:opacity-50"
            >
              {testing ? "Testing…" : "Test Connection"}
            </button>
            <span className="truncate text-[10px] text-stone-400">
              {BYOK_PRESETS[byokConfig.provider].note}
            </span>
          </div>

          {testState && (
            <div
              className={`mt-2 rounded-lg border px-2.5 py-1.5 text-[11px] ${
                testState.ok
                  ? "border-emerald-500/30 bg-emerald-500/10 text-emerald-200"
                  : "border-rose-500/30 bg-rose-500/10 text-rose-200"
              }`}
            >
              {testState.message}
            </div>
          )}
        </div>
      )}

      <div className="flex-1 space-y-3 overflow-y-auto px-4 py-4">
        {messages.map((msg) => (
          <div
            key={msg.id}
            className={`flex flex-col ${msg.role === "user" ? "items-end" : "items-start"}`}
          >
            <div
              className={`max-w-[92%] rounded-2xl px-3.5 py-2.5 text-xs leading-relaxed whitespace-pre-wrap ${
                msg.role === "user"
                  ? "bg-amber-500 text-stone-950 font-medium"
                  : "border border-stone-800 bg-stone-900/90 text-stone-100"
              }`}
            >
              {msg.content}

              {msg.peerResult && (
                <div className="mt-2.5 rounded-xl border border-emerald-500/30 bg-emerald-950/30 p-2.5 text-[11px]">
                  <div className="flex items-center gap-1.5 font-semibold text-emerald-300">
                    <ShieldCheck className="h-3.5 w-3.5" />
                    Verified by {msg.peerResult.peerAgent} ({msg.peerResult.origin})
                  </div>
                  <div className="mt-1 text-stone-200">
                    Status:{" "}
                    <span className={msg.peerResult.matrix.safe ? "text-emerald-300 font-semibold" : "text-rose-300 font-semibold"}>
                      {msg.peerResult.matrix.safe ? "SAFE" : "CONFLICT DETECTED"}
                    </span>
                    {msg.peerResult.matrix.matched_allergens.length > 0 &&
                      ` · Allergens: ${msg.peerResult.matrix.matched_allergens.join(", ")}`}
                    {msg.peerResult.matrix.missing_facets.length > 0 &&
                      ` · Missing: ${msg.peerResult.matrix.missing_facets.join(", ")}`}
                  </div>
                  <div className="mt-1 font-mono text-[10px] text-emerald-200/80">
                    {msg.peerResult.macros.total_calories} kcal · {msg.peerResult.macros.protein_g}g P ({msg.peerResult.macros.macro_split_pct.protein}%) · {msg.peerResult.macros.carbs_g}g C · {msg.peerResult.macros.fat_g}g F
                  </div>
                  <div className="mt-1 text-[10px] text-stone-400">
                    sly_data stripped: {msg.peerResult.strippedKeys.length > 0 ? msg.peerResult.strippedKeys.join(", ") : "none"}
                  </div>
                </div>
              )}
            </div>

            {msg.role === "assistant" && (
              <div className="mt-1.5 flex max-w-[95%] flex-wrap items-center gap-1.5 text-[10px]">
                {msg.cacheTier && (
                  <span
                    className={`rounded-full border px-2 py-0.5 font-mono font-semibold ${CACHE_TIER_META[msg.cacheTier].classes}`}
                  >
                    {CACHE_TIER_META[msg.cacheTier].label}
                  </span>
                )}
                {msg.latencyMs !== undefined && (
                  <span className="font-mono text-stone-400">{msg.latencyMs.toFixed(1)} ms</span>
                )}
                {msg.tokensSaved !== undefined && msg.tokensSaved > 0 && (
                  <span className="inline-flex items-center gap-0.5 text-emerald-400">
                    <Sparkles className="h-2.5 w-2.5" />
                    {msg.tokensSaved} tok saved
                  </span>
                )}
                {msg.degraded && (
                  <span className="inline-flex items-center gap-0.5 text-amber-300">
                    <ShieldAlert className="h-2.5 w-2.5" />
                    degraded
                  </span>
                )}
                {msg.distinctIpProgress && msg.distinctIpProgress.current > 0 && (
                  <span className="rounded bg-stone-800 px-1.5 py-0.5 font-mono text-stone-300">
                    IPs {msg.distinctIpProgress.current}/{msg.distinctIpProgress.threshold}
                    {msg.distinctIpProgress.promoted ? " PROMOTED" : ""}
                  </span>
                )}
                {msg.suggestedPeerConsent && !msg.peerResult && (
                  <button
                    type="button"
                    onClick={() => onTriggerPeerConsent(msg.suggestedPeerConsent!)}
                    className="inline-flex items-center gap-1 rounded-full border border-emerald-500/40 bg-emerald-500/10 px-2 py-0.5 font-semibold text-emerald-300 hover:bg-emerald-500/20"
                  >
                    <ShieldCheck className="h-3 w-3" />
                    Cross-check w/ Peer Agent
                  </button>
                )}
              </div>
            )}

            {msg.role === "assistant" && msg.citations && msg.citations.length > 0 && (
              <div className="mt-1 flex flex-wrap gap-1 text-[9px] font-mono text-stone-500">
                {msg.citations.map((c) => (
                  <span key={c} className="rounded bg-stone-900 px-1.5 py-0.5">
                    {c}
                  </span>
                ))}
              </div>
            )}
          </div>
        ))}
        {sending && (
          <div className="text-xs italic text-stone-400">Executing agent graph…</div>
        )}
      </div>

      <div className="border-t border-stone-800/80 bg-stone-950/70 px-3 py-2.5">
        <div className="mb-2 flex gap-1.5 overflow-x-auto pb-1">
          {SAMPLE_QUERIES.map((q) => (
            <button
              key={q}
              type="button"
              onClick={() => onSend(q)}
              disabled={sending}
              className="shrink-0 rounded-full border border-stone-700 bg-stone-900 px-2.5 py-1 text-[10px] text-stone-300 transition hover:border-amber-500/40 hover:text-amber-200 disabled:opacity-50"
            >
              {q}
            </button>
          ))}
        </div>

        <form onSubmit={handleSubmit} className="flex gap-2">
          <input
            type="text"
            value={input}
            onChange={(e) => setInput(e.target.value)}
            maxLength={500}
            placeholder="Ask about dishes, allergens, Jain/halal, hours..."
            className="flex-1 rounded-xl border border-stone-700 bg-stone-900 px-3 py-2 text-xs text-stone-100 placeholder:text-stone-500 focus:border-amber-500 focus:outline-none"
          />
          <button
            type="submit"
            disabled={sending || !input.trim()}
            className="inline-flex items-center justify-center rounded-xl bg-amber-500 px-3.5 py-2 text-stone-950 transition hover:bg-amber-400 disabled:opacity-40"
            aria-label="Send message"
          >
            <Send className="h-4 w-4" />
          </button>
        </form>
      </div>
    </aside>
  );
}
