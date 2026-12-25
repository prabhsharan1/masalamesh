import { useMemo, useState } from "react";
import { AlertTriangle, Flame, MessageSquare, Search, ShieldCheck } from "lucide-react";
import type { Dish, MenuCorpus } from "../runtime/types";
import { formatFacetLabel } from "./tier-badges";

interface MenuExplorerProps {
  corpus: MenuCorpus;
  onAskDish: (dish: Dish) => void;
  onVerifyPeer: (dish: Dish) => void;
}

const FILTER_FACETS = [
  "vegetarian",
  "vegan",
  "gluten_free",
  "nut_free",
  "dairy_free",
  "halal",
  "jain_available",
];

export function MenuExplorer({ corpus, onAskDish, onVerifyPeer }: MenuExplorerProps) {
  const [search, setSearch] = useState("");
  const [category, setCategory] = useState("All");
  const [selectedFacets, setSelectedFacets] = useState<string[]>([]);
  const [maxSpice, setMaxSpice] = useState(5);

  const categories = useMemo(
    () => ["All", ...new Set(corpus.dishes.map((d) => d.category))],
    [corpus.dishes]
  );

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    return corpus.dishes.filter((d) => {
      if (category !== "All" && d.category !== category) return false;
      if (d.spice_level > maxSpice) return false;
      if (selectedFacets.length > 0 && !selectedFacets.every((f) => d.dietary_facets.includes(f))) {
        return false;
      }
      if (q) {
        const hay = `${d.name} ${d.description} ${d.ingredients.join(" ")} ${d.category}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  }, [corpus.dishes, search, category, selectedFacets, maxSpice]);

  const toggleFacet = (facet: string) => {
    setSelectedFacets((prev) =>
      prev.includes(facet) ? prev.filter((f) => f !== facet) : [...prev, facet]
    );
  };

  return (
    <section className="space-y-4">
      <div className="glass-panel rounded-2xl p-4 sm:p-5">
        <div className="flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
          <div>
            <h2 className="text-lg font-semibold text-amber-50">Seasonal Menu & Allergen Matrix</h2>
            <p className="text-xs text-stone-400">
              Single-source corpus v{corpus.corpus_version} · {corpus.dishes.length} dishes · Deterministic client-side grounding for Mode B
            </p>
          </div>
          <div className="relative w-full md:w-72">
            <Search className="pointer-events-none absolute left-3 top-2.5 h-4 w-4 text-stone-400" />
            <input
              type="text"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Search dishes or ingredients..."
              className="w-full rounded-xl border border-stone-700 bg-stone-950/70 py-2 pl-9 pr-3 text-sm text-stone-100 placeholder:text-stone-500 focus:border-amber-500 focus:outline-none"
            />
          </div>
        </div>

        <div className="mt-4 flex flex-wrap gap-2">
          {categories.map((cat) => (
            <button
              key={cat}
              type="button"
              onClick={() => setCategory(cat)}
              className={`rounded-full border px-3 py-1 text-xs font-medium transition ${
                category === cat
                  ? "border-amber-400 bg-amber-500 text-stone-950"
                  : "border-stone-700 bg-stone-900/70 text-stone-300 hover:border-amber-500/40"
              }`}
            >
              {cat}
            </button>
          ))}
        </div>

        <div className="mt-3 flex flex-wrap items-center gap-2">
          {FILTER_FACETS.map((facet) => {
            const active = selectedFacets.includes(facet);
            return (
              <button
                key={facet}
                type="button"
                onClick={() => toggleFacet(facet)}
                className={`rounded-lg border px-2.5 py-1 text-[11px] font-medium transition ${
                  active
                    ? "border-emerald-400/60 bg-emerald-500/20 text-emerald-200"
                    : "border-stone-800 bg-stone-950/60 text-stone-400 hover:border-stone-600 hover:text-stone-200"
                }`}
              >
                {active ? "✓ " : ""}
                {formatFacetLabel(facet)}
              </button>
            );
          })}
          <label className="ml-auto flex items-center gap-2 text-xs text-stone-400">
            Max Spice: <span className="font-mono text-amber-300">{maxSpice}/5</span>
            <input
              type="range"
              min={0}
              max={5}
              value={maxSpice}
              onChange={(e) => setMaxSpice(Number(e.target.value))}
              className="w-24 accent-amber-500"
            />
          </label>
        </div>
      </div>

      {filtered.length === 0 ? (
        <div className="glass-panel rounded-2xl p-8 text-center text-sm text-stone-400">
          No dishes match those exact dietary and spice filters. Try clearing a filter chip.
        </div>
      ) : (
        <div className="grid gap-4 sm:grid-cols-2">
          {filtered.map((dish) => (
            <article
              key={dish.dish_id}
              className="glass-panel flex flex-col justify-between rounded-2xl p-4 transition hover:border-amber-500/35"
            >
              <div>
                <div className="flex items-start justify-between gap-2">
                  <div>
                    <span className="text-[10px] font-semibold uppercase tracking-wider text-amber-400/90">
                      {dish.category}
                    </span>
                    <h3 className="text-base font-semibold text-amber-50">{dish.name}</h3>
                  </div>
                  <span className="font-mono text-sm font-bold text-amber-300">
                    ${dish.price_usd.toFixed(2)}
                  </span>
                </div>

                <p className="mt-2 text-xs leading-relaxed text-stone-300">{dish.description}</p>

                <div className="mt-3 flex flex-wrap items-center gap-2 text-[11px]">
                  <span className="inline-flex items-center gap-0.5 text-orange-300" title={`Spice level ${dish.spice_level}/5`}>
                    {dish.spice_level === 0 ? (
                      <span className="text-stone-400">Mild 0/5</span>
                    ) : (
                      Array.from({ length: dish.spice_level }).map((_, idx) => (
                        <Flame key={idx} className="h-3 w-3 fill-orange-400 text-orange-400" />
                      ))
                    )}
                  </span>
                  <span className="text-stone-600">·</span>
                  <span className="font-mono text-stone-400">
                    {dish.nutrition.calories} kcal · {dish.nutrition.protein_g}g P · {dish.nutrition.carbs_g}g C · {dish.nutrition.fat_g}g F
                  </span>
                </div>

                <div className="mt-3 flex flex-wrap gap-1.5">
                  {dish.dietary_facets.map((f) => (
                    <span
                      key={f}
                      className="rounded-md border border-emerald-500/20 bg-emerald-500/10 px-2 py-0.5 text-[10px] font-medium text-emerald-300"
                    >
                      {formatFacetLabel(f)}
                    </span>
                  ))}
                  {dish.allergens.map((a) => (
                    <span
                      key={a}
                      className="inline-flex items-center gap-1 rounded-md border border-rose-500/25 bg-rose-500/10 px-2 py-0.5 text-[10px] font-medium text-rose-300"
                    >
                      <AlertTriangle className="h-2.5 w-2.5" />
                      {a}
                    </span>
                  ))}
                </div>
              </div>

              <div className="mt-4 flex flex-wrap gap-2 border-t border-stone-800/80 pt-3">
                <button
                  type="button"
                  onClick={() => onAskDish(dish)}
                  className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-xl border border-amber-500/30 bg-amber-500/10 px-3 py-1.5 text-xs font-medium text-amber-200 transition hover:bg-amber-500/20"
                >
                  <MessageSquare className="h-3.5 w-3.5" />
                  Ask Concierge
                </button>
                <button
                  type="button"
                  onClick={() => onVerifyPeer(dish)}
                  className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-xl border border-emerald-500/30 bg-emerald-500/10 px-3 py-1.5 text-xs font-medium text-emerald-200 transition hover:bg-emerald-500/20"
                >
                  <ShieldCheck className="h-3.5 w-3.5" />
                  Verify w/ Peer
                </button>
              </div>
            </article>
          ))}
        </div>
      )}
    </section>
  );
}
