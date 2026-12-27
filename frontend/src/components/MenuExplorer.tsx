import { useMemo, useState } from "react";
import { Flame, MessageCircle, Search, ShieldCheck, X } from "lucide-react";
import type { Dish, MenuCorpus } from "../runtime/types";
import { formatFacetLabel } from "./tier-badges";

interface MenuExplorerProps {
  corpus: MenuCorpus;
  onAskDish: (dish: Dish) => void;
  onVerifyPeer: (dish: Dish, activeFacets: string[]) => void;
}

const DISH_PHOTOS: Record<string, string> = {
  paneer_tikka: "/images/paneer-tikka.jpg",
  butter_chicken: "/images/butter-chicken.jpg",
  chicken_dum_biryani: "/images/biryani.jpg",
  hyderabadi_veg_biryani: "/images/biryani.jpg",
  samosa_chaat: "/images/samosa-chaat.jpg",
  mango_lassi: "/images/mango-lassi.jpg",
};

const SIGNATURE_IDS = [
  "paneer_tikka",
  "butter_chicken",
  "chicken_dum_biryani",
  "samosa_chaat",
  "mango_lassi",
];

const FILTER_FACETS = [
  "vegetarian",
  "vegan",
  "jain_available",
  "gluten_free",
  "nut_free",
  "halal",
];

function DietaryDot({ isVeg }: { isVeg: boolean }) {
  return (
    <span
      className={`inline-flex h-3.5 w-3.5 shrink-0 items-center justify-center rounded-[3px] border ${
        isVeg ? "border-[#2A6B4A]" : "border-[#9C3715]"
      }`}
      title={isVeg ? "Vegetarian" : "Non-Vegetarian"}
      aria-label={isVeg ? "Vegetarian" : "Non-Vegetarian"}
    >
      <span
        className={`h-1.5 w-1.5 rounded-full ${isVeg ? "bg-[#2A6B4A]" : "bg-[#9C3715]"}`}
      />
    </span>
  );
}

export function MenuExplorer({ corpus, onAskDish, onVerifyPeer }: MenuExplorerProps) {
  const [search, setSearch] = useState("");
  const [category, setCategory] = useState("All");
  const [selectedFacets, setSelectedFacets] = useState<string[]>([]);

  const categories = useMemo(
    () => ["All", ...new Set(corpus.dishes.map((d) => d.category))],
    [corpus.dishes]
  );

  const signatures = useMemo(
    () =>
      SIGNATURE_IDS.map((id) => corpus.dishes.find((d) => d.dish_id === id)).filter(
        (d): d is Dish => Boolean(d)
      ),
    [corpus.dishes]
  );

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    return corpus.dishes.filter((d) => {
      if (category !== "All" && d.category !== category) return false;
      if (selectedFacets.length > 0 && !selectedFacets.every((f) => d.dietary_facets.includes(f))) {
        return false;
      }
      if (q) {
        const hay = `${d.name} ${d.description} ${d.ingredients.join(" ")} ${d.category}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  }, [corpus.dishes, search, category, selectedFacets]);

  const toggleFacet = (facet: string) => {
    setSelectedFacets((prev) =>
      prev.includes(facet) ? prev.filter((f) => f !== facet) : [...prev, facet]
    );
  };

  return (
    <div className="space-y-14">
      {/* Chef's Signatures Visual Strip */}
      <section id="signatures" className="scroll-mt-24">
        <div className="mb-6 flex flex-wrap items-end justify-between gap-2">
          <div>
            <p className="text-[11px] font-semibold uppercase tracking-[0.22em] text-[#B8431B]">
              From the Clay Oven & Copper Pot
            </p>
            <h2 className="font-serif-display mt-1 text-3xl font-semibold text-[#1F1915]">
              House Signatures
            </h2>
          </div>
          <a href="#menu" className="text-xs font-semibold text-[#B8431B] underline-offset-4 hover:underline">
            View full menu →
          </a>
        </div>

        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-5">
          {signatures.map((dish) => (
            <article
              key={dish.dish_id}
              className="bistro-card bistro-card-hover group flex flex-col overflow-hidden rounded-2xl"
            >
              <div className="aspect-square overflow-hidden bg-[#F1E8DC]">
                <img
                  src={DISH_PHOTOS[dish.dish_id]}
                  alt={dish.name}
                  loading="lazy"
                  className="h-full w-full object-cover transition duration-500 group-hover:scale-105"
                />
              </div>
              <div className="flex flex-1 flex-col justify-between p-3.5">
                <div>
                  <div className="flex items-center justify-between gap-1">
                    <DietaryDot isVeg={dish.dietary_facets.includes("vegetarian")} />
                    <span className="tabular-nums text-xs font-semibold text-[#8B5510]">
                      ${dish.price_usd.toFixed(2)}
                    </span>
                  </div>
                  <h3 className="font-serif-display mt-1.5 text-base font-semibold leading-snug text-[#1F1915]">
                    {dish.name}
                  </h3>
                </div>
                <button
                  type="button"
                  onClick={() => onVerifyPeer(dish, selectedFacets)}
                  className="mt-2.5 inline-flex items-center gap-1 py-1.5 text-[11px] font-semibold text-[#2A6B4A] transition hover:text-[#1F563A]"
                >
                  <ShieldCheck className="h-3.5 w-3.5" />
                  Check allergens
                </button>
              </div>
            </article>
          ))}
        </div>
      </section>

      {/* Full Printed-Style Menu */}
      <section id="menu" className="scroll-mt-24 space-y-6">
        <div className="flex flex-col gap-4 border-b border-[#EAE0D2] pb-5 md:flex-row md:items-end md:justify-between">
          <div>
            <p className="text-[11px] font-semibold uppercase tracking-[0.22em] text-[#B8431B]">
              All-Day Dining
            </p>
            <h2 className="font-serif-display mt-1 text-3xl font-semibold text-[#1F1915] sm:text-4xl">
              Our Menu
            </h2>
            <p className="mt-1 text-sm text-[#6B5D53]">
              Every dish lists declared allergens and notes whether dedicated Jain preparation is available.
            </p>
          </div>
          <div className="relative w-full md:w-72">
            <Search className="pointer-events-none absolute left-3.5 top-2.5 h-4 w-4 text-[#8E7F73]" />
            <input
              type="text"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Search dishes or ingredients…"
              className="w-full rounded-full border border-[#DDD0BE] bg-[#FFFDF9] py-2 pl-10 pr-9 text-sm text-[#1F1915] placeholder:text-[#9A8C80] focus:border-[#B8431B] focus:outline-none"
            />
            {search.length > 0 && (
              <button
                type="button"
                onClick={() => setSearch("")}
                aria-label="Clear search"
                className="absolute right-2.5 top-1/2 -translate-y-1/2 rounded-full p-1 text-[#8E7F73] hover:bg-[#EFE6D8] hover:text-[#1F1915]"
              >
                <X className="h-3.5 w-3.5" />
              </button>
            )}
          </div>
        </div>

        {/* Clean Category Tabs & Subtle Dietary Chips */}
        <div className="flex flex-col gap-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap gap-2">
              {categories.map((cat) => (
                <button
                  key={cat}
                  type="button"
                  onClick={() => setCategory(cat)}
                  className={`rounded-full px-4 py-1.5 text-xs font-semibold transition ${
                    category === cat
                      ? "bg-[#1F1915] text-[#FAF6F0]"
                      : "border border-[#DDD0BE] bg-[#FFFDF9] text-[#5A4D44] hover:border-[#B8431B]/50 hover:text-[#1F1915]"
                  }`}
                >
                  {cat}
                </button>
              ))}
            </div>
            <span className="tabular-nums text-xs text-[#6B5D53]">
              Showing {filtered.length} of {corpus.dishes.length} dishes
            </span>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <span className="text-[11px] font-semibold uppercase tracking-wider text-[#8E7F73]">
              Dietary:
            </span>
            {FILTER_FACETS.map((facet) => {
              const active = selectedFacets.includes(facet);
              return (
                <button
                  key={facet}
                  type="button"
                  onClick={() => toggleFacet(facet)}
                  className={`rounded-full border px-3 py-1.5 text-xs font-medium transition ${
                    active
                      ? "border-[#2A6B4A] bg-[#E7F3EC] text-[#1F563A]"
                      : "border-[#E6DBCC] bg-transparent text-[#6B5D53] hover:border-[#2A6B4A]/50 hover:text-[#1F1915]"
                  }`}
                >
                  {active ? "✓ " : ""}
                  {formatFacetLabel(facet)}
                </button>
              );
            })}
            {selectedFacets.length > 0 && (
              <button
                type="button"
                onClick={() => setSelectedFacets([])}
                className="ml-1 py-1.5 text-xs font-medium text-[#B8431B] hover:underline"
              >
                Clear
              </button>
            )}
          </div>
        </div>

        {/* 2-Column Uniform Editorial Menu Grid */}
        {filtered.length === 0 ? (
          <div className="bistro-card flex flex-col items-center gap-3 rounded-2xl p-10 text-center text-sm text-[#6B5D53]">
            <p>No dishes match that combination of filters. Try clearing a dietary preference or search term.</p>
            <button
              type="button"
              onClick={() => {
                setSearch("");
                setCategory("All");
                setSelectedFacets([]);
              }}
              className="rounded-full bg-[#B8431B] px-5 py-2 text-xs font-semibold text-[#FFFDF9] transition hover:bg-[#9C3715]"
            >
              Reset all filters
            </button>
          </div>
        ) : (
          <div className="grid gap-4 md:grid-cols-2">
            {filtered.map((dish) => {
              const isVeg = dish.dietary_facets.includes("vegetarian");
              const isJain = dish.dietary_facets.includes("jain_available");
              const isVegan = dish.dietary_facets.includes("vegan");

              return (
                <article
                  key={dish.dish_id}
                  className="bistro-card bistro-card-hover flex flex-col justify-between rounded-2xl p-5"
                >
                  <div>
                    <div className="flex items-start justify-between gap-2">
                      <div className="flex min-w-0 items-center gap-2">
                        <DietaryDot isVeg={isVeg} />
                        <h3 className="font-serif-display truncate text-lg font-semibold text-[#1F1915]">
                          {dish.name}
                        </h3>
                      </div>
                      <span className="tabular-nums shrink-0 text-sm font-semibold text-[#1F1915]">
                        ${dish.price_usd.toFixed(2)}
                      </span>
                    </div>

                    <p className="mt-1.5 text-[13px] leading-relaxed text-[#5A4D44] line-clamp-2">
                      {dish.description}
                    </p>

                    <div className="mt-2.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-[#7A6B5E]">
                      <span className="inline-flex items-center gap-0.5" title={`Spice level ${dish.spice_level}/5`}>
                        {dish.spice_level === 0 ? (
                          <span>No heat</span>
                        ) : (
                          Array.from({ length: Math.min(dish.spice_level, 5) }).map((_, i) => (
                            <Flame key={i} className="h-3 w-3 fill-[#C25A1C] text-[#C25A1C]" />
                          ))
                        )}
                      </span>
                      {isVegan && <span className="font-medium text-[#2A6B4A]">Vegan</span>}
                      {isJain && <span className="font-medium text-[#2A6B4A]">Jain prep available</span>}
                      <span>
                        {dish.allergens.length > 0
                          ? `Contains: ${dish.allergens.map((a) => a[0].toUpperCase() + a.slice(1)).join(", ")}`
                          : "Top-allergen free"}
                      </span>
                    </div>
                  </div>

                  <div className="mt-3 flex flex-wrap items-center gap-4 border-t border-[#F0E8DC] pt-2 text-xs">
                    <button
                      type="button"
                      onClick={() => onAskDish(dish)}
                      className="inline-flex items-center gap-1 py-1.5 font-medium text-[#B8431B] transition hover:text-[#8E2F10]"
                    >
                      <MessageCircle className="h-3.5 w-3.5" />
                      Ask host
                    </button>
                    <button
                      type="button"
                      onClick={() => onVerifyPeer(dish, selectedFacets)}
                      className="inline-flex items-center gap-1 py-1.5 font-medium text-[#2A6B4A] transition hover:text-[#1F563A]"
                    >
                      <ShieldCheck className="h-3.5 w-3.5" />
                      Allergen &amp; nutrition check
                    </button>
                  </div>
                </article>
              );
            })}
          </div>
        )}
      </section>
    </div>
  );
}
