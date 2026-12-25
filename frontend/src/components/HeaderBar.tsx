import { Activity, FileJson, Flame, Shield, Sparkles } from "lucide-react";
import type { GatewayHealth, InferenceMode } from "../runtime/types";

interface HeaderBarProps {
  health: GatewayHealth;
  mode: InferenceMode;
  onModeChange: (mode: InferenceMode) => void;
  telemetryOpen: boolean;
  onToggleTelemetry: () => void;
  onOpenManifest: () => void;
}

export function HeaderBar({
  health,
  mode,
  onModeChange,
  telemetryOpen,
  onToggleTelemetry,
  onOpenManifest,
}: HeaderBarProps) {
  const pillStyle =
    health.status === "ready"
      ? "bg-emerald-500/15 text-emerald-300 border-emerald-500/30"
      : health.status === "warming"
        ? "bg-amber-500/15 text-amber-300 border-amber-500/30"
        : "bg-stone-700/40 text-stone-300 border-stone-600/40";

  const pillText =
    health.status === "ready"
      ? `Gateway Ready · v${health.corpusVersion ?? 1} · ${health.replicaId ?? "api"}`
      : health.status === "warming"
        ? "Warming up gateway…"
        : "Offline — Mode B Active";

  return (
    <header className="sticky top-0 z-30 border-b border-amber-500/15 bg-[#0e0b09]/90 backdrop-blur-md">
      <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
        <div className="flex items-center gap-3">
          <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-gradient-to-br from-amber-500 to-orange-600 text-stone-950 shadow-lg shadow-amber-900/30">
            <Flame className="h-5 w-5" />
          </div>
          <div>
            <div className="flex items-center gap-2">
              <h1 className="text-lg font-bold tracking-tight text-amber-50">MasalaMesh Kitchen</h1>
              <span className="hidden rounded-full border border-amber-500/30 bg-amber-500/10 px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wider text-amber-300 sm:inline-block">
                WWAW MVP 0.3
              </span>
            </div>
            <p className="text-xs text-stone-400">Open Agentic Restaurant · Distributed Cache Gateway</p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <span className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-medium ${pillStyle}`}>
            <span
              className={`h-2 w-2 rounded-full ${
                health.status === "ready"
                  ? "bg-emerald-400"
                  : health.status === "warming"
                    ? "animate-pulse bg-amber-400"
                    : "bg-stone-400"
              }`}
            />
            {pillText}
          </span>

          <div
            className="inline-flex rounded-full border border-amber-500/20 bg-stone-900/80 p-0.5 text-xs"
            role="group"
            aria-label="Inference mode"
          >
            <button
              type="button"
              onClick={() => onModeChange("mode_a")}
              className={`inline-flex items-center gap-1 rounded-full px-3 py-1 font-medium transition ${
                mode === "mode_a"
                  ? "bg-amber-500 text-stone-950 shadow"
                  : "text-stone-300 hover:text-amber-200"
              }`}
            >
              <Sparkles className="h-3.5 w-3.5" />
              Mode A
            </button>
            <button
              type="button"
              onClick={() => onModeChange("mode_b")}
              className={`inline-flex items-center gap-1 rounded-full px-3 py-1 font-medium transition ${
                mode === "mode_b"
                  ? "bg-violet-500 text-white shadow"
                  : "text-stone-300 hover:text-violet-200"
              }`}
            >
              <Shield className="h-3.5 w-3.5" />
              Mode B · BYOK
            </button>
          </div>

          <button
            type="button"
            onClick={onOpenManifest}
            className="inline-flex items-center gap-1.5 rounded-full border border-stone-700 bg-stone-900 px-3 py-1.5 text-xs font-medium text-stone-200 transition hover:border-amber-500/40 hover:text-amber-200"
          >
            <FileJson className="h-3.5 w-3.5" />
            Manifest
          </button>

          <button
            type="button"
            onClick={onToggleTelemetry}
            className={`inline-flex items-center gap-1.5 rounded-full border px-3 py-1.5 text-xs font-semibold transition ${
              telemetryOpen
                ? "border-emerald-400/50 bg-emerald-500/20 text-emerald-200"
                : "border-amber-500/30 bg-amber-500/10 text-amber-200 hover:bg-amber-500/20"
            }`}
          >
            <Activity className={`h-3.5 w-3.5 ${telemetryOpen ? "animate-pulse" : ""}`} />
            Telemetry
          </button>
        </div>
      </div>
    </header>
  );
}
