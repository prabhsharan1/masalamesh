import { Activity, FileJson, MessageCircle, Shield, SlidersHorizontal, Sparkles } from "lucide-react";
import type { GatewayHealth, InferenceMode } from "../runtime/types";

interface HeaderBarProps {
  health: GatewayHealth;
  mode: InferenceMode;
  byokProviderLabel: string;
  onOpenRouterSettings: () => void;
  onRetryHealth: () => void;
  engineMode: boolean;
  onToggleEngine: () => void;
  telemetryOpen: boolean;
  onToggleTelemetry: () => void;
  onOpenManifest: () => void;
  onOpenHost: () => void;
}

export function HeaderBar({
  health,
  mode,
  byokProviderLabel,
  onOpenRouterSettings,
  onRetryHealth,
  engineMode,
  onToggleEngine,
  telemetryOpen,
  onToggleTelemetry,
  onOpenManifest,
  onOpenHost,
}: HeaderBarProps) {
  const pillStyle =
    health.status === "ready"
      ? "bg-emerald-500/15 text-emerald-300 border-emerald-500/30"
      : health.status === "warming"
        ? "bg-amber-500/15 text-amber-300 border-amber-500/30"
        : "bg-stone-700/60 text-stone-300 border-stone-600/60";

  const pillText =
    health.status === "ready"
      ? `Gateway Ready · v${health.corpusVersion ?? 1} · ${health.replicaId ?? "api"}`
      : health.status === "warming"
        ? "Warming up gateway…"
        : "Gateway Offline · Local Fallback";

  return (
    <header className="sticky top-0 z-30">
      {/* Layer 1: Warm Cream Hospitality Navbar */}
      <div className="border-b border-[#EAE0D2] bg-[#FAF6F0]/95 backdrop-blur-md">
        <div className="mx-auto flex max-w-6xl items-center justify-between gap-4 px-4 py-3.5 sm:px-6">
          <a href="#top" className="group flex flex-col leading-none">
            <span className="font-serif-display text-xl font-semibold tracking-tight text-[#1F1915] sm:text-2xl">
              MasalaMesh
            </span>
            <span className="mt-0.5 text-[10px] font-semibold uppercase tracking-[0.22em] text-[#B8431B]">
              Kitchen · Jersey City
            </span>
          </a>

          <nav className="hidden items-center gap-7 text-sm font-medium text-[#5A4D44] md:flex">
            <a href="#signatures" className="transition hover:text-[#B8431B]">Signatures</a>
            <a href="#menu" className="transition hover:text-[#B8431B]">Menu</a>
            <a href="#reserve" className="transition hover:text-[#B8431B]">Reserve</a>
            <a href="#hours" className="transition hover:text-[#B8431B]">Hours</a>
          </nav>

          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={onToggleEngine}
              className={`inline-flex items-center gap-1.5 rounded-full border px-3 py-2 text-xs font-medium transition ${
                engineMode
                  ? "border-[#1F1915] bg-[#1F1915] text-[#FAF6F0]"
                  : "border-[#D9CBBB] bg-[#FFFDF9] text-[#5A4D44] hover:border-[#B8431B]/50 hover:text-[#1F1915]"
              }`}
              title="Toggle WWAW 0.3 & Distributed Cache X-Ray View"
            >
              <SlidersHorizontal className="h-3.5 w-3.5" />
              <span className="hidden sm:inline">{engineMode ? "Hide Engine" : "Inspect Engine"}</span>
            </button>

            <button
              type="button"
              onClick={onOpenHost}
              className="inline-flex items-center gap-1.5 rounded-full bg-[#B8431B] px-3.5 py-2 text-xs font-semibold text-[#FFFDF9] shadow-sm transition hover:bg-[#9C3715]"
            >
              <MessageCircle className="h-3.5 w-3.5" />
              <span>Ask Host</span>
            </button>
          </div>
        </div>

        {/* Compact Mobile Section Nav (Trunk Test on <md viewports) */}
        <nav
          aria-label="Mobile sections"
          className="flex items-center gap-4 overflow-x-auto border-t border-[#EAE0D2]/70 px-4 py-2 text-xs font-medium text-[#5A4D44] md:hidden"
        >
          <a href="#signatures" className="shrink-0 py-1 transition hover:text-[#B8431B]">Signatures</a>
          <a href="#menu" className="shrink-0 py-1 transition hover:text-[#B8431B]">Menu</a>
          <a href="#reserve" className="shrink-0 py-1 transition hover:text-[#B8431B]">Reserve</a>
          <a href="#hours" className="shrink-0 py-1 transition hover:text-[#B8431B]">Hours</a>
        </nav>
      </div>

      {/* Layer 2: Revealable Engineering / Judge X-Ray Strip */}
      {engineMode && (
        <div className="border-b border-stone-800 bg-[#181310] text-stone-100">
          <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-2.5 px-4 py-2 text-xs sm:px-6">
            <div className="flex flex-wrap items-center gap-2">
              <span className="rounded bg-amber-500/15 px-2 py-0.5 font-mono text-[10px] font-semibold uppercase tracking-wider text-amber-300">
                WWAW MVP 0.3
              </span>
              <span className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-[11px] font-medium ${pillStyle}`}>
                <span
                  className={`h-1.5 w-1.5 rounded-full ${
                    health.status === "ready"
                      ? "bg-emerald-400"
                      : health.status === "warming"
                        ? "animate-pulse bg-amber-400"
                        : "bg-stone-400"
                  }`}
                />
                {pillText}
              </span>
              {health.status === "offline" && (
                <button
                  type="button"
                  onClick={onRetryHealth}
                  className="rounded-full border border-stone-600 bg-stone-900 px-2.5 py-0.5 text-[11px] font-medium text-amber-200 transition hover:border-amber-400 hover:text-amber-100"
                >
                  Retry
                </button>
              )}
            </div>

            <div className="flex flex-wrap items-center gap-2">
              <button
                type="button"
                onClick={onOpenRouterSettings}
                className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-[11px] font-medium transition ${
                  mode === "mode_a"
                    ? "border-amber-500/40 bg-amber-500/15 text-amber-200 hover:bg-amber-500/25"
                    : "border-violet-400/50 bg-violet-500/20 text-violet-200 hover:bg-violet-500/30"
                }`}
                title="Open LLM / router settings in the host concierge"
              >
                {mode === "mode_a" ? (
                  <>
                    <Sparkles className="h-3 w-3" />
                    <span>Router: Managed Gateway</span>
                  </>
                ) : (
                  <>
                    <Shield className="h-3 w-3" />
                    <span>Router: BYOK · {byokProviderLabel}</span>
                  </>
                )}
              </button>

              <button
                type="button"
                onClick={onOpenManifest}
                className="inline-flex items-center gap-1 rounded-full border border-stone-700 bg-stone-900 px-2.5 py-1 text-[11px] font-medium text-stone-200 transition hover:border-amber-500/50 hover:text-amber-200"
              >
                <FileJson className="h-3 w-3" />
                Manifest
              </button>

              <button
                type="button"
                onClick={onToggleTelemetry}
                className={`inline-flex items-center gap-1 rounded-full border px-2.5 py-1 text-[11px] font-semibold transition ${
                  telemetryOpen
                    ? "border-emerald-400/60 bg-emerald-500/20 text-emerald-200"
                    : "border-amber-500/35 bg-amber-500/10 text-amber-200 hover:bg-amber-500/20"
                }`}
              >
                <Activity className={`h-3 w-3 ${telemetryOpen ? "animate-pulse" : ""}`} />
                Telemetry Stream
              </button>
            </div>
          </div>
        </div>
      )}
    </header>
  );
}
