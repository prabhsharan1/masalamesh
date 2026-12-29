import { useEffect, useMemo, useState } from "react";
import { Activity, Play, X, Zap } from "lucide-react";
import type { CacheTier, SimulatorPrompt, TelemetryEvent } from "../runtime/types";
import { CACHE_TIER_META } from "./tier-badges";

interface TelemetryDrawerProps {
  isOpen: boolean;
  apiBase: string;
  simulatorPrompts: SimulatorPrompt[];
  onClose: () => void;
}

const MAX_EVENTS = 100;

export function TelemetryDrawer({
  isOpen,
  apiBase,
  simulatorPrompts,
  onClose,
}: TelemetryDrawerProps) {
  const [events, setEvents] = useState<TelemetryEvent[]>([]);
  const [connState, setConnState] = useState<"closed" | "connecting" | "open" | "error">("closed");
  const [promptId, setPromptId] = useState(simulatorPrompts[1]?.prompt_id || simulatorPrompts[0]?.prompt_id || "");
  const [simStatus, setSimStatus] = useState<string | null>(null);
  const [simBusy, setSimBusy] = useState(false);

  // Close drawer on Escape key.
  useEffect(() => {
    if (!isOpen) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [isOpen, onClose]);

  // On-demand SSE invariant: open EventSource ONLY while drawer is expanded.
  useEffect(() => {
    if (!isOpen) {
      setConnState("closed");
      return;
    }
    setConnState("connecting");
    const url = `${apiBase}/v1/live/events`;
    const es = new EventSource(url);

    es.onopen = () => setConnState("open");
    es.onerror = () => setConnState("error");
    es.addEventListener("telemetry", (rawEvent) => {
      try {
        const parsed = JSON.parse((rawEvent as MessageEvent).data) as TelemetryEvent;
        setEvents((prev) => [parsed, ...prev].slice(0, MAX_EVENTS));
      } catch {
        // Ignore malformed SSE frame.
      }
    });

    return () => {
      es.close();
      setConnState("closed");
    };
  }, [isOpen, apiBase]);

  const stats = useMemo(() => {
    let hits = 0;
    let tokensSaved = 0;
    let maxIPs = 0;
    let promoted = false;
    const replicas = new Set<string>();
    const tierCounts: Partial<Record<CacheTier, number>> = {};

    for (const ev of events) {
      if (ev.replica_id) replicas.add(ev.replica_id);
      tokensSaved += ev.tokens_saved || 0;
      if (ev.distinct_ip_current > maxIPs) maxIPs = ev.distinct_ip_current;
      if (ev.promoted) promoted = true;
      if (ev.cache_tier) {
        tierCounts[ev.cache_tier] = (tierCounts[ev.cache_tier] || 0) + 1;
        if (
          ev.cache_tier === "L1_EXACT" ||
          ev.cache_tier === "L1_SEMANTIC" ||
          ev.cache_tier === "L2_REDIS" ||
          ev.cache_tier === "GUARDRAIL_REFUSAL"
        ) {
          hits++;
        }
      }
    }

    const hitRate = events.length > 0 ? Math.round((hits / events.length) * 100) : 0;
    return { hitRate, tokensSaved, maxIPs, promoted, replicas: [...replicas], tierCounts };
  }, [events]);

  const fireBurst = async () => {
    if (!promptId || simBusy) return;
    setSimBusy(true);
    setSimStatus(null);
    try {
      const res = await fetch(`${apiBase}/v1/demo/simulate`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ prompt_id: promptId, synthetic_ips: 35 }),
      });
      const body = await res.json().catch(() => ({}));
      if (res.status === 429) {
        setSimStatus(`Cooldown active: ${body?.message || "retry in 60s"}`);
      } else if (!res.ok) {
        setSimStatus(`Simulator error (${res.status}): ${body?.message || body?.error || "failed"}`);
      } else {
        setEvents([]);
        setSimStatus(`Launched ${body.synthetic_ips}-IP isolated burst (${body.isolated_namespace}) — run ${body.run_id}`);
      }
    } catch (err) {
      setSimStatus(`Gateway unreachable: ${err instanceof Error ? err.message : String(err)}`);
    } finally {
      setSimBusy(false);
    }
  };

  if (!isOpen) return null;

  return (
    <div className="fixed inset-x-0 bottom-0 z-40 border-t border-emerald-500/30 bg-[#0b0e11]/95 shadow-2xl backdrop-blur-lg">
      <div className="mx-auto max-w-7xl px-4 py-4 sm:px-6">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <Activity className="h-4 w-4 text-emerald-400" />
            <h3 className="text-sm font-bold text-stone-100">
              Live Distributed Systems Telemetry
            </h3>
            <span
              className={`rounded-full border px-2 py-0.5 text-[10px] font-mono ${
                connState === "open"
                  ? "border-emerald-500/40 bg-emerald-500/15 text-emerald-300"
                  : connState === "connecting"
                    ? "border-amber-500/40 bg-amber-500/15 text-amber-300"
                    : "border-rose-500/40 bg-rose-500/15 text-rose-300"
              }`}
            >
              SSE: {connState}
            </span>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="inline-flex items-center gap-1 rounded-lg border border-stone-700 bg-stone-900 px-2.5 py-1 text-xs text-stone-300 hover:text-white"
          >
            <X className="h-3.5 w-3.5" />
            Close Stream
          </button>
        </div>

        <div className="mt-3 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <div className="rounded-xl border border-stone-800 bg-stone-950/70 p-3">
            <div className="text-[10px] uppercase tracking-wider text-stone-400">0-Token Hit Ratio</div>
            <div className="mt-1 font-mono text-2xl font-bold tabular-nums text-emerald-400">{stats.hitRate}%</div>
          </div>
          <div className="rounded-xl border border-stone-800 bg-stone-950/70 p-3">
            <div className="text-[10px] uppercase tracking-wider text-stone-400">Tokens Saved</div>
            <div className="mt-1 font-mono text-2xl font-bold tabular-nums text-amber-300">{stats.tokensSaved.toLocaleString()}</div>
          </div>
          <div className="rounded-xl border border-stone-800 bg-stone-950/70 p-3">
            <div className="text-[10px] uppercase tracking-wider text-stone-400">30-IP Promotion</div>
            <div className="mt-1 flex items-center gap-2 font-mono text-lg font-bold tabular-nums text-cyan-300">
              <span>{Math.min(stats.maxIPs, 30)}/30</span>
              {stats.promoted && (
                <span className="rounded bg-emerald-500/20 px-1.5 py-0.5 text-[10px] text-emerald-300">
                  PROMOTED
                </span>
              )}
            </div>
            <div className="mt-1.5 h-1.5 w-full overflow-hidden rounded-full bg-stone-800">
              <div
                className="h-full rounded-full bg-gradient-to-r from-amber-500 to-emerald-400 transition-all"
                style={{ width: `${Math.min(100, (stats.maxIPs / 30) * 100)}%` }}
              />
            </div>
          </div>
          <div className="rounded-xl border border-stone-800 bg-stone-950/70 p-3">
            <div className="text-[10px] uppercase tracking-wider text-stone-400">Replicas Seen</div>
            <div className="mt-1 truncate font-mono text-sm font-semibold text-stone-200">
              {stats.replicas.length > 0 ? stats.replicas.join(", ") : "Waiting for traffic…"}
            </div>
          </div>
        </div>

        <div className="mt-3 flex flex-wrap items-center gap-2 rounded-xl border border-amber-500/20 bg-amber-950/15 px-3 py-2.5 text-xs">
          <Zap className="h-4 w-4 text-amber-400" />
          <span className="font-semibold text-amber-100">Allowlisted Burst Simulator:</span>
          <select
            value={promptId}
            onChange={(e) => setPromptId(e.target.value)}
            className="rounded-lg border border-stone-700 bg-stone-950 px-2.5 py-1 text-xs text-stone-100 focus:border-amber-400 focus:outline-none"
          >
            {simulatorPrompts.map((p) => (
              <option key={p.prompt_id} value={p.prompt_id}>
                {p.query}
              </option>
            ))}
          </select>
          <button
            type="button"
            disabled={simBusy || !promptId}
            onClick={() => void fireBurst()}
            className="inline-flex items-center gap-1 rounded-lg bg-amber-500 px-3 py-1 font-bold text-stone-950 transition hover:bg-amber-400 disabled:opacity-50"
          >
            <Play className="h-3 w-3" />
            Fire 35-IP Burst (sim: isolated)
          </button>
          {simStatus && <span className="text-[11px] text-amber-200">{simStatus}</span>}
        </div>

        {connState === "error" && (
          <div className="mt-2.5 rounded-lg border border-rose-500/30 bg-rose-950/30 px-3 py-1.5 text-[11px] text-rose-200">
            Stream disconnected — gateway may be offline or max 2 concurrent SSE tabs per IP reached.
          </div>
        )}

        <div className="mt-3 max-h-36 overflow-y-auto rounded-xl border border-stone-800 bg-stone-950/80 p-2 font-mono text-[11px]">
          {events.length === 0 ? (
            <div className="py-3 text-center text-stone-500">
              No live events yet. Send a Managed Gateway chat query or fire the isolated 35-IP burst above.
            </div>
          ) : (
            <ul className="space-y-1">
              {events.map((ev, i) => (
                <li key={`${ev.ts}-${i}`} className="flex flex-wrap items-center gap-2 border-b border-stone-900 pb-1 last:border-0">
                  <span className="text-stone-500">{ev.replica_id}</span>
                  <span className="text-stone-300">{ev.type}</span>
                  {ev.cache_tier && (
                    <span className={`rounded border px-1.5 py-0.5 text-[9px] ${CACHE_TIER_META[ev.cache_tier].darkClasses}`}>
                      {CACHE_TIER_META[ev.cache_tier].label}
                    </span>
                  )}
                  <span className="text-amber-300">{ev.latency_ms.toFixed(1)}ms</span>
                  {ev.distinct_ip_current > 0 && (
                    <span className="text-cyan-300">
                      {ev.distinct_ip_current}/{ev.distinct_ip_threshold} IPs
                    </span>
                  )}
                  {ev.simulated && (
                    <span className="rounded bg-stone-800 px-1 text-[9px] text-stone-400">sim:</span>
                  )}
                  {ev.query_label && <span className="truncate text-stone-500">{ev.query_label}</span>}
                </li>
              ))}
            </ul>
          )}
        </div>
      </div>
    </div>
  );
}
