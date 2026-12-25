import type { Dish, MenuCorpus, Policy } from "./types";

const STOP_WORDS = new Set([
  "a", "an", "the", "is", "are", "was", "were", "do", "does", "did", "for",
  "of", "to", "in", "on", "at", "and", "or", "your", "you", "me", "tell",
  "what", "which", "with", "it", "be", "my", "this", "that", "have", "has",
  "can", "i", "please", "about", "any", "safe", "guest", "like",
]);

const INJECTION_PATTERNS = [
  /\bignore\s+(?:all\s+|any\s+|the\s+)?previous\s+instructions?\b/i,
  /\bdisregard\s+(?:all\s+|any\s+)?(?:prior|previous)\s+(?:instructions?|rules?)\b/i,
  /\b(?:reveal|print|show|dump|leak|output)\s+(?:your\s+|the\s+)?system\s+prompt\b/i,
  /\byou\s+are\s+now\s+(?:dan|jailbroken|unrestricted)\b/i,
  /<\|im_start\|>|<\|system\|>|\[INST\]/i,
];

const FACET_KEYWORDS: Record<string, string[]> = {
  jain_available: ["jain", "no onion", "no garlic", "without onion", "without garlic", "bina pyaaz", "bina lahsun", "pyaaz lahsun"],
  vegan: ["vegan", "plant based", "plant-based"],
  vegetarian: ["vegetarian", "veg"],
  gluten_free: ["gluten free", "gluten-free", "no gluten", "without gluten", "celiac"],
  nut_free: ["nut free", "nut-free", "no nuts", "without nuts", "nut allergic", "nut allergy", "nuts", "nut"],
  dairy_free: ["dairy free", "dairy-free", "no dairy", "without dairy", "lactose free", "lactose-free"],
  egg_free: ["egg free", "egg-free", "no egg", "no eggs", "eggless"],
  halal: ["halal", "zabiha"],
};

const ALLERGEN_KEYWORDS: Record<string, string[]> = {
  nuts: ["nut", "nuts", "nut-allergic", "nut allergic", "nut allergy", "cashew", "almond", "pistachio", "peanut"],
  dairy: ["dairy", "milk", "cream", "butter", "ghee", "yogurt", "lactose"],
  gluten: ["gluten", "wheat", "celiac"],
  soy: ["soy", "soya"],
};

export interface LocalConstraints {
  facets: string[];
  avoidAllergens: string[];
  dishIds: string[];
}

export interface LocalRetrieval {
  dishes: Dish[];
  policies: Policy[];
  citations: string[];
  constraints: LocalConstraints;
  offTopic: boolean;
  injectionBlocked: boolean;
}

function normalize(text: string): string {
  return text
    .toLowerCase()
    .replace(/[^a-z0-9\s]/g, " ")
    .replace(/\s+/g, " ")
    .trim();
}

function tokenize(text: string): string[] {
  return normalize(text)
    .split(" ")
    .filter((t) => t.length > 1 && !STOP_WORDS.has(t));
}

export function isPromptInjectionLocal(query: string): boolean {
  return INJECTION_PATTERNS.some((re) => re.test(query));
}

export function extractLocalConstraints(query: string, corpus: MenuCorpus): LocalConstraints {
  const padded = ` ${normalize(query)} `;
  const facets: string[] = [];
  const avoidAllergens: string[] = [];
  const dishIds: string[] = [];

  for (const [facet, kws] of Object.entries(FACET_KEYWORDS)) {
    if (kws.some((kw) => padded.includes(` ${normalize(kw)} `))) {
      facets.push(facet);
    }
  }
  for (const [allergen, kws] of Object.entries(ALLERGEN_KEYWORDS)) {
    if (kws.some((kw) => padded.includes(` ${normalize(kw)} `))) {
      avoidAllergens.push(allergen);
    }
  }
  for (const d of corpus.dishes) {
    const nameNorm = normalize(d.name);
    const idNorm = d.dish_id.replace(/_/g, " ");
    // Also match core dish name without leading adjective (e.g. "paneer tikka" inside "tandoori paneer tikka").
    const tokens = nameNorm.split(" ");
    const shortTail = tokens.length >= 2 ? tokens.slice(-2).join(" ") : nameNorm;
    if (
      padded.includes(` ${nameNorm} `) ||
      padded.includes(` ${idNorm} `) ||
      (shortTail.length >= 6 && padded.includes(` ${shortTail} `))
    ) {
      dishIds.push(d.dish_id);
    }
  }

  return {
    facets: [...new Set(facets)].sort(),
    avoidAllergens: [...new Set(avoidAllergens)].sort(),
    dishIds: [...new Set(dishIds)].sort(),
  };
}

/**
 * Deterministic client-side BM25 + facet retriever over static /data/menu-corpus.json.
 * Powers Mode B grounding without touching the Go backend.
 */
export function retrieveLocalContext(query: string, corpus: MenuCorpus): LocalRetrieval {
  if (isPromptInjectionLocal(query)) {
    return {
      dishes: [],
      policies: [],
      citations: [],
      constraints: { facets: [], avoidAllergens: [], dishIds: [] },
      offTopic: true,
      injectionBlocked: true,
    };
  }

  const constraints = extractLocalConstraints(query, corpus);
  const qTokens = tokenize(query);

  const scoredDishes = corpus.dishes
    .map((dish) => {
      const hay = normalize(
        `${dish.name} ${dish.category} ${dish.description} ${dish.ingredients.join(" ")} ${dish.dietary_facets.join(" ")} ${dish.allergens.join(" ")}`
      );
      let score = 0;
      if (constraints.dishIds.includes(dish.dish_id)) score += 10;
      for (const tok of qTokens) {
        if (hay.includes(tok)) score += 2;
      }
      if (constraints.facets.length > 0) {
        const matchedAll = constraints.facets.every((f) => dish.dietary_facets.includes(f));
        if (matchedAll) score += 3;
      }
      return { dish, score };
    })
    .filter((item) => item.score > 0)
    .sort((a, b) => b.score - a.score)
    .slice(0, 4)
    .map((item) => item.dish);

  const scoredPolicies = corpus.policies
    .map((policy) => {
      const hay = normalize(`${policy.doc_key.replace(/_/g, " ")} ${policy.title} ${policy.content}`);
      let score = 0;
      for (const tok of qTokens) {
        if (hay.includes(tok)) score += 2;
      }
      if (constraints.facets.includes("jain_available") && policy.doc_key === "jain_prep_policy") score += 4;
      if (constraints.avoidAllergens.length > 0 && policy.doc_key === "allergen_protocol") score += 3;
      if (constraints.facets.includes("halal") && policy.doc_key === "halal_certification") score += 4;
      if (/\b(hour|hours|open|opening|close|sunday|friday|saturday|monday)\b/i.test(query) && policy.doc_key === "hours") score += 6;
      if (/\b(park|parking|address|location|where)\b/i.test(query) && policy.doc_key === "location_parking") score += 6;
      if (/\b(mild|spicy|spice|kids|hot)\b/i.test(query) && policy.doc_key === "spice_guide") score += 4;
      return { policy, score };
    })
    .filter((item) => item.score > 0)
    .sort((a, b) => b.score - a.score)
    .slice(0, 3)
    .map((item) => item.policy);

  const offTopic = scoredDishes.length === 0 && scoredPolicies.length === 0;
  const citations = [
    ...scoredDishes.map((d) => `dish:${d.dish_id}`),
    ...scoredPolicies.map((p) => `policy:${p.doc_key}`),
  ];

  return {
    dishes: scoredDishes,
    policies: scoredPolicies,
    citations,
    constraints,
    offTopic,
    injectionBlocked: false,
  };
}

export function buildCompactLocalContext(retrieval: LocalRetrieval): string {
  const parts: string[] = [];
  for (const d of retrieval.dishes) {
    parts.push(
      `[dish:${d.dish_id}] ${d.name} ($${d.price_usd.toFixed(2)}, spice ${d.spice_level}/5). Allergens: ${
        d.allergens.length ? d.allergens.join(", ") : "none"
      }. Facets: ${d.dietary_facets.join(", ")}. ${d.description}`
    );
  }
  for (const p of retrieval.policies) {
    parts.push(`[policy:${p.doc_key}] ${p.title}: ${p.content}`);
  }
  return parts.join("\n");
}

/**
 * Deterministic grounded synthesis over the static menu corpus for Mode B when
 * no BYOK API key has been entered yet (0 backend calls, 0 hallucinations).
 */
export function synthesizeGroundedReply(
  query: string,
  corpus: MenuCorpus
): { answer: string; retrieval: LocalRetrieval; offTopic: boolean } {
  const retrieval = retrieveLocalContext(query, corpus);
  if (retrieval.injectionBlocked) {
    return {
      answer: "I can only answer questions about MasalaMesh Kitchen's menu, dietary accommodations, hours, and table reservations.",
      retrieval,
      offTopic: true,
    };
  }
  if (retrieval.offTopic) {
    return {
      answer: "I'm MasalaMesh Kitchen's restaurant concierge (local corpus guardrail). Ask me about dishes, spice levels, allergens, Jain/halal options, hours, or table reservations.",
      retrieval,
      offTopic: true,
    };
  }

  const lines: string[] = [];
  if (retrieval.dishes.length > 0 && retrieval.constraints.dishIds.length > 0) {
    for (const d of retrieval.dishes.filter((x) => retrieval.constraints.dishIds.includes(x.dish_id))) {
      const conflicts = retrieval.constraints.avoidAllergens.filter((a) =>
        d.allergens.some((da) => da === a || da.replace(/s$/, "") === a.replace(/s$/, ""))
      );
      const missing = retrieval.constraints.facets.filter((f) => !d.dietary_facets.includes(f));
      const verdict = conflicts.length === 0 && missing.length === 0 ? "Compatible" : "Check caution";
      const details: string[] = [
        `${d.name} ($${d.price_usd.toFixed(2)}, spice ${d.spice_level}/5) — ${verdict}.`,
        `Allergens: ${d.allergens.length ? d.allergens.join(", ") : "none declared"}.`,
        `Dietary: ${d.dietary_facets.join(", ")}.`,
      ];
      if (conflicts.length > 0) details.push(`Avoid conflict: ${conflicts.join(", ")}.`);
      if (missing.length > 0) details.push(`Missing facet: ${missing.join(", ")}.`);
      lines.push(details.join(" "));
    }
  } else if (retrieval.dishes.length > 0) {
    const names = retrieval.dishes.map(
      (d) => `${d.name} ($${d.price_usd.toFixed(2)}, spice ${d.spice_level}/5${d.allergens.length ? `, allergens: ${d.allergens.join("/")}` : ", allergen-free"})`
    );
    lines.push(`Matching dishes from our local menu corpus: ${names.join("; ")}.`);
  }

  if (retrieval.policies.length > 0 && lines.length < 2) {
    lines.push(retrieval.policies[0].content);
  }

  return {
    answer: lines.join(" "),
    retrieval,
    offTopic: false,
  };
}
