import type { CacheTier } from "../runtime/types";

export interface TierMeta {
  label: string;
  classes: string;
  darkClasses: string;
}

export const CACHE_TIER_META: Record<CacheTier, TierMeta> = {
  L1_EXACT: {
    label: "L1 EXACT HIT",
    classes: "bg-[#E7F3EC] text-[#1F563A] border-[#B8D8C6]",
    darkClasses: "bg-emerald-500/15 text-emerald-300 border-emerald-500/30",
  },
  L1_SEMANTIC: {
    label: "L1 SEMANTIC ≥0.96",
    classes: "bg-[#E6F4F1] text-[#175B51] border-[#B5DCD5]",
    darkClasses: "bg-teal-500/15 text-teal-300 border-teal-500/30",
  },
  L2_REDIS: {
    label: "L2 REDIS HIT",
    classes: "bg-[#E8F2F8] text-[#1A5173] border-[#B8D5E8]",
    darkClasses: "bg-cyan-500/15 text-cyan-300 border-cyan-500/30",
  },
  GUARDRAIL_REFUSAL: {
    label: "0-TOK GUARDRAIL",
    classes: "bg-[#FBECE8] text-[#8E2F10] border-[#EBC0B5]",
    darkClasses: "bg-rose-500/15 text-rose-300 border-rose-500/30",
  },
  LLM_LIVE: {
    label: "LLM LIVE",
    classes: "bg-[#FDF3E3] text-[#8B5510] border-[#ECD2A4]",
    darkClasses: "bg-amber-500/15 text-amber-300 border-amber-500/30",
  },
  CIRCUIT_FALLBACK: {
    label: "CIRCUIT FALLBACK",
    classes: "bg-[#FCEEE4] text-[#9A3E12] border-[#EBC7AF]",
    darkClasses: "bg-orange-500/15 text-orange-300 border-orange-500/30",
  },
  BYOK_DIRECT: {
    label: "BYOK DIRECT",
    classes: "bg-[#F1ECFA] text-[#55318E] border-[#D3C4ED]",
    darkClasses: "bg-violet-500/15 text-violet-300 border-violet-500/30",
  },
  LOCAL_GROUNDED: {
    label: "LOCAL MENU",
    classes: "bg-[#F3ECE2] text-[#4E4239] border-[#DDD0BE]",
    darkClasses: "bg-stone-500/20 text-stone-200 border-stone-400/30",
  },
};

export function formatFacetLabel(facet: string): string {
  const labels: Record<string, string> = {
    vegetarian: "Vegetarian",
    vegan: "Vegan",
    gluten_free: "Gluten-Free",
    nut_free: "Nut-Free",
    dairy_free: "Dairy-Free",
    egg_free: "Egg-Free",
    halal: "Halal",
    jain_available: "Jain",
  };
  return (
    labels[facet] ||
    facet
      .replace(/_available$/, "")
      .replace(/_/g, " ")
      .replace(/\b\w/g, (c) => c.toUpperCase())
  );
}
