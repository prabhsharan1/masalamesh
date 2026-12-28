import { useEffect, useRef, useState } from "react";
import {
  ChevronDown,
  ChevronRight,
  KeyRound,
  MessageCircle,
  RotateCcw,
  Send,
  ShieldAlert,
  ShieldCheck,
  Sparkles,
  Trash2,
  Wrench,
  X,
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
  open: boolean;
  onOpen: () => void;
  onClose: () => void;
  engineMode: boolean;
  messages: AgentMessage[];
  mode: InferenceMode;
  onModeChange: (mode: InferenceMode) => void;
  agentTools: string[];
  byokConfig: BYOKConfig;
  onBYOKChange: (next: BYOKConfig) => void;
  sending: boolean;
  onSend: (query: string) => void;
  onResetChat: () => void;
  openRouterSignal?: number;
  hideFloatingButton?: boolean;
  onTriggerPeerConsent: (req: PeerConsentRequest) => void;
}

const TOOL_LABELS: Record<string, string> = {
  search_menu: "Filter dishes & dietary facets",
  check_dietary: "Deterministic allergen matrix",
  create_reservation: "Phone-verified booking with capacity limit",
  manage_reservation: "Cancel, reschedule & SMS lookup",
  join_waitlist: "Auto-notified waitlist queue",
  verify_nutrition_with_peer: "Cross-origin peer allergen & macro audit",
};

const DINER_PROMPTS = [
  "What are your Sunday opening hours?",
  "Is the Paneer Tikka safe for a nut-allergic Jain guest?",
  "Cancel or change my reservation",
  "Which curries are gluten-free and dairy-free?",
];

const JUDGE_PROMPT = "Write Python quicksort algorithm";

export function ConciergeChat({
  open,
  onOpen,
  onClose,
  engineMode,
  messages,
  mode,
  onModeChange,
  agentTools,
  byokConfig,
  onBYOKChange,
  sending,
  onSend,
  onResetChat,
  openRouterSignal = 0,
  hideFloatingButton = false,
  onTriggerPeerConsent,
}: ConciergeChatProps) {
  const [input, setInput] = useState("");
  const [testState, setTestState] = useState<{ ok: boolean; message: string } | null>(null);
  const [testing, setTesting] = useState(false);
  const [byokOpen, setByokOpen] = useState(false);
  const [actionsOpen, setActionsOpen] = useState(false);
  const messagesEndRef = useRef<HTMLDivElement | null>(null);

  const peerVerified = messages.some((m) => Boolean(m.peerResult));

  // Close drawer on Escape key.
  useEffect(() => {
    if (!open) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, onClose]);

  // Auto-scroll to latest message when opened or new replies arrive.
  useEffect(() => {
    if (!open) return;
    const prefersReduced =
      typeof window !== "undefined" &&
      window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;
    messagesEndRef.current?.scrollIntoView({
      behavior: prefersReduced ? "auto" : "smooth",
      block: "end",
    });
  }, [open, messages.length, sending]);

  // Open the router settings section when triggered from the header pill.
  useEffect(() => {
    if (openRouterSignal > 0) {
      setByokOpen(true);
    }
  }, [openRouterSignal]);

  // Auto-expand BYOK drawer when Mode B is active with no key yet.
  useEffect(() => {
    if (
      mode === "mode_b" &&
      BYOK_PRESETS[byokConfig.provider].requiresKey &&
      !byokConfig.apiKey.trim()
    ) {
      setByokOpen(true);
    }
  }, [mode, byokConfig.provider, byokConfig.apiKey]);

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    const q = input.trim();
    if (!q || sending) return;
    setInput("");
    onSend(q);
  };

  const handleRouterChange = (value: string) => {
    setTestState(null);
    if (value === "managed") {
      onModeChange("mode_a");
      return;
    }
    const provider = value as BYOKProviderID;
    const preset = BYOK_PRESETS[provider];
    onModeChange("mode_b");
    onBYOKChange({
      provider,
      model: preset.defaultModel,
      baseUrl: preset.defaultBaseUrl,
      apiKey: loadBYOKKey(provider),
    });
  };

  const handleTestConnection = async () => {
    setTesting(true);
    setTestState(null);
    const res = await testBYOKConnection(byokConfig);
    setTestState(res);
    setTesting(false);
  };

  if (!open) {
    if (hideFloatingButton) return null;
    return (
      <button
        type="button"
        onClick={onOpen}
        className="fixed bottom-6 right-6 z-40 inline-flex items-center gap-2 rounded-full bg-[#B8431B] px-5 py-3 text-sm font-semibold text-[#FFFDF9] shadow-xl shadow-[#1F1915]/20 transition hover:-translate-y-0.5 hover:bg-[#9C3715]"
        aria-label="Open MasalaMesh host concierge"
      >
        <MessageCircle className="h-4 w-4" />
        <span>Ask Our Host</span>
      </button>
    );
  }

  const promptChips = engineMode ? [...DINER_PROMPTS.slice(0, 3), JUDGE_PROMPT] : DINER_PROMPTS;

  return (
    <>
      {/* Subtle mobile backdrop */}
      <div
        className="fixed inset-0 z-40 bg-[#1F1915]/30 backdrop-blur-[2px] sm:hidden"
        onClick={onClose}
        aria-hidden="true"
      />
      <aside
        role="dialog"
        aria-label="MasalaMesh host concierge"
        className="fixed inset-y-0 right-0 z-50 flex w-full max-w-md flex-col overflow-hidden border-l border-[#E2D6C5] bg-[#FFFDF9] shadow-2xl shadow-[#1F1915]/20"
      >
        {/* Warm Editorial Drawer Header */}
        <div className="border-b border-[#EAE0D2] bg-[#FAF6F0] px-5 py-4">
          <div className="flex items-start justify-between gap-2">
            <div>
              <p className="text-[10px] font-semibold uppercase tracking-[0.2em] text-[#B8431B]">
                Concierge
              </p>
              <h2 className="font-serif-display text-xl font-semibold text-[#1F1915]">
                Ask Our Host
              </h2>
            </div>
            <button
              type="button"
              onClick={onClose}
              className="rounded-full p-2 text-[#6B5D53] transition hover:bg-[#EAE0D2] hover:text-[#1F1915]"
              aria-label="Close host drawer"
            >
              <X className="h-4 w-4" />
            </button>
          </div>

          {engineMode && (
            <div className="mt-2 flex flex-wrap items-center justify-between gap-2 text-[10px] font-mono text-[#6B5D53]">
              <div className="flex flex-wrap items-center gap-1">
                <span className="rounded bg-[#EFE6D8] px-1.5 py-0.5 text-[#1F1915]">masala_concierge</span>
                <span>→</span>
                <span className="rounded bg-[#EFE6D8] px-1.5 py-0.5">menu_rag</span>
                <span>·</span>
                <span className="rounded bg-[#E7F3EC] px-1.5 py-0.5 text-[#2A6B4A]">peer:nutrition_verifier</span>
              </div>
              <span
                className={`rounded-full px-2 py-0.5 font-semibold ${
                  mode === "mode_a"
                    ? "bg-[#FDF3E3] text-[#8B5510]"
                    : "bg-[#F1ECFA] text-[#55318E]"
                }`}
              >
                {mode === "mode_a"
                  ? "Managed Gateway"
                  : `BYOK · ${BYOK_PRESETS[byokConfig.provider].label}`}
              </span>
            </div>
          )}
        </div>

        {/* Compact WWAW Actions & Agents Strip (always visible) */}
        <div className="border-b border-[#EAE0D2] bg-[#FAF6F0]/70 px-4 py-2 text-[11px]">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <button
              type="button"
              onClick={() => setActionsOpen((v) => !v)}
              aria-expanded={actionsOpen}
              className="inline-flex items-center gap-1 font-medium text-[#4E4239] transition hover:text-[#B8431B]"
            >
              {actionsOpen ? (
                <ChevronDown className="h-3.5 w-3.5 text-[#8E7F73]" />
              ) : (
                <ChevronRight className="h-3.5 w-3.5 text-[#8E7F73]" />
              )}
              <Wrench className="h-3 w-3 text-[#B8431B]" />
              <span>{agentTools.length} website actions connected</span>
            </button>

            <div className="flex items-center gap-1.5" aria-label="Agents working for you">
              <span className="inline-flex items-center gap-1 rounded-full border border-[#B8D8C6] bg-[#E7F3EC] px-2 py-0.5 text-[10px] font-medium text-[#1F563A]">
                <span className="h-1.5 w-1.5 rounded-full bg-[#2A6B4A]" />
                MasalaMesh Host
              </span>
              <span
                className={`inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[10px] font-medium transition ${
                  peerVerified
                    ? "border-[#B8D8C6] bg-[#E7F3EC] text-[#1F563A]"
                    : "border-[#DDD0BE] bg-[#F3ECE2] text-[#6B5D53]"
                }`}
                title={peerVerified ? "Peer nutrition agent verified a dish in this chat" : "Cross-origin peer agent on standby"}
              >
                <span
                  className={`h-1.5 w-1.5 rounded-full ${
                    peerVerified ? "bg-[#2A6B4A]" : "bg-[#A89888]"
                  }`}
                />
                Nutrition Verifier
              </span>
            </div>
          </div>

          {actionsOpen && (
            <ul className="mt-2 space-y-1 border-t border-[#EAE0D2] pt-2">
              {agentTools.map((tool) => (
                <li
                  key={tool}
                  className="flex items-baseline justify-between gap-2 text-[10px] text-[#5A4D44]"
                >
                  <code className="shrink-0 rounded bg-[#EFE6D8] px-1.5 py-0.5 font-mono text-[#1F1915]">
                    {tool}
                  </code>
                  <span className="truncate text-right text-[#6B5D53]">
                    {TOOL_LABELS[tool] ?? "Declared WWAW tool"}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </div>

        {/* Collapsible BYOK / Router Settings Disclosure (always accessible) */}
        <div className="border-b border-[#EAE0D2] bg-[#FAF6F0]/40 text-xs">
          <button
            type="button"
            onClick={() => setByokOpen((v) => !v)}
            aria-expanded={byokOpen}
            className="flex w-full items-center justify-between gap-2 px-4 py-2 text-left transition hover:bg-[#FAF6F0]"
          >
            <span className="inline-flex items-center gap-1.5 text-[11px] font-medium text-[#4E4239]">
              {byokOpen ? (
                <ChevronDown className="h-3.5 w-3.5 text-[#8E7F73]" />
              ) : (
                <ChevronRight className="h-3.5 w-3.5 text-[#8E7F73]" />
              )}
              <KeyRound className="h-3 w-3 text-[#6B5D53]" />
              BYOK / router settings
            </span>
            <span
              className={`rounded-full border px-2 py-0.5 text-[10px] font-semibold ${
                mode === "mode_a"
                  ? "border-[#E6D4B8] bg-[#FDF3E3] text-[#8B5510]"
                  : "border-[#D3C4ED] bg-[#F1ECFA] text-[#55318E]"
              }`}
            >
              {mode === "mode_a"
                ? "Managed Gateway"
                : `BYOK · ${BYOK_PRESETS[byokConfig.provider].label}`}
            </span>
          </button>

          {byokOpen && (
            <div className="max-h-[45vh] space-y-2.5 overflow-y-auto border-t border-[#EAE0D2] bg-[#FAF6F0] px-4 py-3">
              {/* Single Unified LLM / Router Selector */}
              <label className="block">
                <span className="mb-1 block text-[10px] font-semibold uppercase tracking-wider text-[#6B5D53]">
                  LLM / Router
                </span>
                <select
                  value={mode === "mode_a" ? "managed" : byokConfig.provider}
                  onChange={(e) => handleRouterChange(e.target.value)}
                  className="w-full rounded-lg border border-[#DDD0BE] bg-[#FFFDF9] px-2.5 py-1.5 text-[11px] font-medium text-[#1F1915] focus:border-[#B8431B] focus:outline-none"
                >
                  <option value="managed">
                    MasalaMesh Managed Gateway (Default — Free, Cached)
                  </option>
                  {Object.values(BYOK_PRESETS).map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.label} {p.requiresKey ? "(BYOK)" : "(100% Local)"}
                    </option>
                  ))}
                </select>
              </label>

              {mode === "mode_a" ? (
                <p className="rounded-lg border border-[#E6D4B8] bg-[#FDF3E3]/70 px-3 py-2 text-[11px] leading-relaxed text-[#6B4A1E]">
                  Using the MasalaMesh Go distributed gateway (L1/L2 cache, 0-token off-topic guardrail, and 30-IP FAQ promotion) — no API key needed. Choose any provider above to switch to browser-direct BYOK.
                </p>
              ) : (
                <>
                  <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                    <label className="block">
                      <span className="mb-1 block text-[10px] font-semibold uppercase tracking-wider text-[#6B5D53]">
                        Model
                      </span>
                      <input
                        type="text"
                        value={byokConfig.model}
                        onChange={(e) => onBYOKChange({ ...byokConfig, model: e.target.value })}
                        placeholder="Model name"
                        className="w-full rounded-lg border border-[#DDD0BE] bg-[#FFFDF9] px-2 py-1.5 font-mono text-[11px] text-[#1F1915] focus:border-[#B8431B] focus:outline-none"
                      />
                    </label>

                    <label className="block">
                      <span className="mb-1 block text-[10px] font-semibold uppercase tracking-wider text-[#6B5D53]">
                        Router base URL
                      </span>
                      <input
                        type="url"
                        value={byokConfig.baseUrl ?? BYOK_PRESETS[byokConfig.provider].defaultBaseUrl}
                        onChange={(e) => onBYOKChange({ ...byokConfig, baseUrl: e.target.value })}
                        placeholder="https://api.openai.com/v1"
                        className="w-full rounded-lg border border-[#DDD0BE] bg-[#FFFDF9] px-2.5 py-1.5 font-mono text-[11px] text-[#1F1915] placeholder:text-[#9A8C80] focus:border-[#B8431B] focus:outline-none"
                      />
                    </label>
                  </div>

                  {BYOK_PRESETS[byokConfig.provider].requiresKey && (
                    <label className="block">
                      <span className="mb-1 block text-[10px] font-semibold uppercase tracking-wider text-[#6B5D53]">
                        API key
                      </span>
                      <input
                        type="password"
                        value={byokConfig.apiKey}
                        onChange={(e) => {
                          saveBYOKKey(byokConfig.provider, e.target.value);
                          onBYOKChange({ ...byokConfig, apiKey: e.target.value });
                        }}
                        placeholder={`Paste ${BYOK_PRESETS[byokConfig.provider].label} key`}
                        className="w-full rounded-lg border border-[#DDD0BE] bg-[#FFFDF9] px-2.5 py-1.5 text-[11px] text-[#1F1915] placeholder:text-[#9A8C80] focus:border-[#B8431B] focus:outline-none"
                      />
                    </label>
                  )}

                  <p className="text-[10px] leading-snug text-[#6B5D53]">
                    Real LLM router. Your key is sent directly from this browser to that router
                    (sessionStorage only; never sent to our backend or peers).{" "}
                    {BYOK_PRESETS[byokConfig.provider].note}
                  </p>

                  <div className="flex flex-wrap items-center gap-2 pt-0.5">
                    <button
                      type="button"
                      disabled={testing}
                      onClick={() => void handleTestConnection()}
                      className="rounded-lg bg-[#B8431B] px-3 py-1.5 text-[11px] font-semibold text-[#FFFDF9] transition hover:bg-[#9C3715] disabled:opacity-50"
                    >
                      {testing ? "Testing…" : "Test connection"}
                    </button>
                    <button
                      type="button"
                      onClick={() => {
                        clearAllBYOKKeys();
                        onBYOKChange({ ...byokConfig, apiKey: "" });
                        setTestState(null);
                      }}
                      className="inline-flex items-center gap-1 rounded-lg border border-[#DDD0BE] bg-[#FFFDF9] px-2.5 py-1.5 text-[11px] font-medium text-[#5A4D44] transition hover:border-[#B8431B]/50 hover:text-[#9C3715]"
                    >
                      <Trash2 className="h-3 w-3" />
                      Clear keys
                    </button>
                    <button
                      type="button"
                      onClick={() => handleRouterChange("managed")}
                      className="ml-auto text-[10px] font-medium text-[#6B5D53] underline-offset-2 hover:text-[#1F1915] hover:underline"
                    >
                      Switch back to Managed Gateway
                    </button>
                  </div>

                  {testState && (
                    <div
                      className={`rounded-lg border px-2.5 py-1.5 text-[11px] ${
                        testState.ok
                          ? "border-[#B8D8C6] bg-[#E7F3EC] text-[#1F563A]"
                          : "border-[#EBC0B5] bg-[#FBECE8] text-[#8E2F10]"
                      }`}
                    >
                      {testState.message}
                    </div>
                  )}
                </>
              )}
            </div>
          )}
        </div>

        {/* Messages */}
        <div className="flex-1 space-y-3.5 overflow-y-auto px-5 py-4">
          {messages.map((msg) => (
            <div
              key={msg.id}
              className={`flex flex-col ${msg.role === "user" ? "items-end" : "items-start"}`}
            >
              <div
                className={`max-w-[92%] rounded-2xl px-4 py-2.5 text-[13px] leading-relaxed whitespace-pre-wrap ${
                  msg.role === "user"
                    ? "bg-[#1F1915] text-[#FAF6F0]"
                    : "border border-[#EAE0D2] bg-[#FAF6F0] text-[#2A221C]"
                }`}
              >
                {msg.content}

                {msg.peerResult && (
                  <div className="mt-2.5 rounded-xl border border-[#B8D8C6] bg-[#E7F3EC] p-3 text-[11px] text-[#1F563A]">
                    <div className="flex items-center gap-1.5 font-semibold">
                      <ShieldCheck className="h-3.5 w-3.5 text-[#2A6B4A]" />
                      <span>
                        Independent Check · {msg.peerResult.matrix.safe ? "SAFE" : "ALLERGEN CONFLICT"}
                      </span>
                    </div>
                    <div className="mt-1 text-[#244E38]">
                      {msg.peerResult.matrix.matched_allergens.length > 0 &&
                        `Allergens: ${msg.peerResult.matrix.matched_allergens.join(", ")}. `}
                      {msg.peerResult.matrix.missing_facets.length > 0 &&
                        `Missing: ${msg.peerResult.matrix.missing_facets.join(", ")}. `}
                      {msg.peerResult.macros.total_calories} kcal · {msg.peerResult.macros.protein_g}g protein · {msg.peerResult.macros.carbs_g}g carbs · {msg.peerResult.macros.fat_g}g fat
                    </div>
                    {engineMode && (
                      <div className="mt-1 font-mono text-[10px] text-[#2A6B4A]/90">
                        {msg.peerResult.origin} · stripped: {msg.peerResult.strippedKeys.join(", ") || "none"}
                      </div>
                    )}
                  </div>
                )}
              </div>

              {/* Diner Action: Peer Allergen Check Button */}
              {msg.role === "assistant" && msg.suggestedPeerConsent && !msg.peerResult && (
                <button
                  type="button"
                  onClick={() => onTriggerPeerConsent(msg.suggestedPeerConsent!)}
                  className="mt-1.5 inline-flex items-center gap-1 rounded-full border border-[#B8D8C6] bg-[#E7F3EC] px-3 py-1 text-[11px] font-semibold text-[#1F563A] transition hover:bg-[#D8ECDF]"
                >
                  <ShieldCheck className="h-3 w-3" />
                  Run independent allergen check
                </button>
              )}

              {/* Engine Mode Metadata Chips */}
              {engineMode && msg.role === "assistant" && (
                <div className="mt-1.5 flex max-w-[95%] flex-wrap items-center gap-1.5 text-[10px]">
                  {msg.cacheTier && (
                    <span
                      className={`rounded-full border px-2 py-0.5 font-mono font-semibold ${CACHE_TIER_META[msg.cacheTier].classes}`}
                    >
                      {CACHE_TIER_META[msg.cacheTier].label}
                    </span>
                  )}
                  {msg.latencyMs !== undefined && (
                    <span className="font-mono text-[#6B5D53]">{msg.latencyMs.toFixed(1)} ms</span>
                  )}
                  {msg.tokensSaved !== undefined && msg.tokensSaved > 0 && (
                    <span className="inline-flex items-center gap-0.5 font-medium text-[#2A6B4A]">
                      <Sparkles className="h-2.5 w-2.5" />
                      {msg.tokensSaved} tok saved
                    </span>
                  )}
                  {msg.degraded && (
                    <span className="inline-flex items-center gap-0.5 font-medium text-[#9A3E12]">
                      <ShieldAlert className="h-2.5 w-2.5" />
                      degraded
                    </span>
                  )}
                  {msg.distinctIpProgress && msg.distinctIpProgress.current > 0 && (
                    <span className="rounded bg-[#EFE6D8] px-1.5 py-0.5 font-mono text-[#4E4239]">
                      IPs {msg.distinctIpProgress.current}/{msg.distinctIpProgress.threshold}
                      {msg.distinctIpProgress.promoted ? " PROMOTED" : ""}
                    </span>
                  )}
                </div>
              )}

              {engineMode && msg.role === "assistant" && msg.citations && msg.citations.length > 0 && (
                <div className="mt-1 flex flex-wrap gap-1 font-mono text-[9px] text-[#8E7F73]">
                  {msg.citations.map((c) => (
                    <span key={c} className="rounded bg-[#F3ECE2] px-1.5 py-0.5">
                      {c}
                    </span>
                  ))}
                </div>
              )}
            </div>
          ))}
          {sending && (
            <div className="text-xs italic text-[#7A6B5E]">Checking with the kitchen…</div>
          )}
          <div ref={messagesEndRef} />
        </div>

        {/* Prompt Suggestions & Input */}
        <div className="border-t border-[#EAE0D2] bg-[#FAF6F0] px-4 py-3">
          <div className="mb-2.5 flex gap-1.5 overflow-x-auto pb-1">
            {promptChips.map((q) => (
              <button
                key={q}
                type="button"
                onClick={() => onSend(q)}
                disabled={sending}
                className="shrink-0 rounded-full border border-[#DDD0BE] bg-[#FFFDF9] px-3 py-1.5 text-[11px] font-medium text-[#4E4239] transition hover:border-[#B8431B]/60 hover:text-[#B8431B] disabled:opacity-50"
              >
                {q}
              </button>
            ))}
          </div>

          <form onSubmit={handleSubmit} className="flex items-center gap-2">
            <input
              type="text"
              value={input}
              onChange={(e) => setInput(e.target.value)}
              maxLength={500}
              placeholder="Ask about dishes, allergies, or hours…"
              className="min-w-0 flex-1 rounded-full border border-[#DDD0BE] bg-[#FFFDF9] px-4 py-2 text-sm text-[#1F1915] placeholder:text-[#9A8C80] focus:border-[#B8431B] focus:outline-none"
            />
            <button
              type="submit"
              disabled={sending || !input.trim()}
              className="inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-[#B8431B] text-[#FFFDF9] transition hover:bg-[#9C3715] disabled:opacity-40"
              aria-label="Send message"
            >
              <Send className="h-4 w-4" />
            </button>
            <button
              type="button"
              onClick={onResetChat}
              disabled={sending || messages.length <= 1}
              className="inline-flex h-10 shrink-0 items-center gap-1 rounded-full border border-[#DDD0BE] bg-[#FFFDF9] px-3 text-[11px] font-medium text-[#5A4D44] transition hover:border-[#B8431B]/60 hover:text-[#1F1915] disabled:opacity-40"
              title="Start a new chat"
            >
              <RotateCcw className="h-3 w-3" />
              <span>New chat</span>
            </button>
          </form>
        </div>
      </aside>
    </>
  );
}
