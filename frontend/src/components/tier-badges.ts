import type { CacheTier } from "../runtime/types";

export interface TierMeta {
  label: string;
  classes: string;
}

export const CACHE_TIER_META: Record<CacheTier, TierMeta> = {
  L1_EXACT: {
    label: "L1 EXACT HIT",
    classes: "bg-emerald-500/15 text-emerald-300 border-emerald-500/30",
  },
  L1_SEMANTIC: {
    label: "L1 SEMANTIC ≥0.96",
    classes: "bg-teal-500/15 text-teal-300 border-teal-500/30",
  },
  L2_REDIS: {
    label: "L2 REDIS HIT",
    classes: "bg-cyan-500/15 text-cyan-300 border-cyan-500/30",
  },
  GUARDRAIL_REFUSAL: {
    label: "0-TOK GUARDRAIL",
    classes: "bg-rose-500/15 text-rose-300 border-rose-500/30",
  },
  LLM_LIVE: {
    label: "LLM LIVE",
    classes: "bg-amber-500/15 text-amber-300 border-amber-500/30",
  },
  CIRCUIT_FALLBACK: {
    label: "CIRCUIT FALLBACK",
    classes: "bg-orange-500/15 text-orange-300 border-orange-500/30",
  },
  BYOK_DIRECT: {
    label: "BYOK DIRECT",
    classes: "bg-violet-500/15 text-violet-300 border-violet-500/30",
  },
  LOCAL_GROUNDED: {
    label: "LOCAL CORPUS",
    classes: "bg-stone-500/20 text-stone-200 border-stone-400/30",
  },
};

export function formatFacetLabel(facet: string): string {
  return facet
    .replace(/_available$/, "")
    .replace(/_/g, " ")
    .replace(/\b\w/g, (c) => c.toUpperCase());
}
