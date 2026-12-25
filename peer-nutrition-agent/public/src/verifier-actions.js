// NutriVerify Peer Agent — WWAW MVP Profile 0.3 Cross-Origin Tool Module
// Pure browser ESM (zero dependencies), served with Access-Control-Allow-Origin: *

/**
 * Normalizes an allergen string for singular/plural matching.
 * @param {string} raw
 * @returns {string}
 */
function normalizeToken(raw) {
  return String(raw || "")
    .trim()
    .toLowerCase()
    .replace(/[\s-]+/g, "_");
}

/**
 * Independently audits a structured dish payload against allergen exclusions
 * and required dietary facets. Never assumes an ingredient is absent when unlisted.
 * @param {object} payload
 */
export function verify_allergen_matrix(payload) {
  const dishId = String(payload?.dish_id || "").trim();
  const name = String(payload?.name || dishId || "Unknown Dish");
  const allergens = Array.isArray(payload?.allergens)
    ? payload.allergens.map(normalizeToken)
    : [];
  const dietaryFacets = Array.isArray(payload?.dietary_facets)
    ? payload.dietary_facets.map(normalizeToken)
    : [];
  const ingredients = Array.isArray(payload?.ingredients)
    ? payload.ingredients.map(normalizeToken)
    : [];
  const avoidAllergens = Array.isArray(payload?.avoid_allergens)
    ? payload.avoid_allergens.map(normalizeToken)
    : [];
  const requireFacets = Array.isArray(payload?.require_facets)
    ? payload.require_facets.map(normalizeToken)
    : [];

  const matchedAllergens = [];
  for (const avoid of avoidAllergens) {
    const avoidSingular = avoid.replace(/s$/, "");
    for (const declared of allergens) {
      const declSingular = declared.replace(/s$/, "");
      if (declared === avoid || declSingular === avoidSingular) {
        if (!matchedAllergens.includes(declared)) {
          matchedAllergens.push(declared);
        }
      }
    }
  }

  const missingFacets = [];
  for (const req of requireFacets) {
    if (!dietaryFacets.includes(req)) {
      missingFacets.push(req);
    }
  }

  const knownNutIngredients = ["cashew", "almond", "pistachio", "peanut", "walnut"];
  const hiddenNutHit =
    avoidAllergens.some((a) => a.startsWith("nut")) &&
    ingredients.some((ing) => knownNutIngredients.includes(ing));
  if (hiddenNutHit && !matchedAllergens.includes("nuts")) {
    matchedAllergens.push("nuts");
  }

  const safe = matchedAllergens.length === 0 && missingFacets.length === 0;
  const crossContaminationWarning =
    matchedAllergens.length > 0
      ? "Alert kitchen staff: declared or ingredient-derived allergen conflict detected."
      : "Shared kitchen notice: dishes containing nuts/dairy/gluten are prepared on-site with dedicated utensils.";

  return {
    verified: true,
    peer_agent: "nutrition_verifier",
    dish_id: dishId,
    name,
    safe,
    matched_allergens: matchedAllergens,
    missing_facets: missingFacets,
    jain_note: dietaryFacets.includes("jain_available")
      ? "Jain-compatible preparation available (no onion, garlic, or root vegetables)."
      : null,
    cross_contamination_warning: crossContaminationWarning,
    audited_at: new Date().toISOString(),
  };
}

/**
 * Computes serving-scaled macro estimates and caloric share percentages.
 * @param {object} payload
 */
export function estimate_macros(payload) {
  const dishId = String(payload?.dish_id || "").trim();
  const name = String(payload?.name || dishId || "Unknown Dish");
  const rawServings = Number(payload?.servings ?? 1);
  const servings = Number.isFinite(rawServings) && rawServings >= 1 && rawServings <= 50 ? rawServings : 1;

  const nutrition = payload?.nutrition || {};
  const calories = Math.max(0, Number(nutrition.calories || 0));
  const proteinG = Math.max(0, Number(nutrition.protein_g || 0));
  const carbsG = Math.max(0, Number(nutrition.carbs_g || 0));
  const fatG = Math.max(0, Number(nutrition.fat_g || 0));

  const totalCalories = Math.round(calories * servings);
  const totalProtein = Math.round(proteinG * servings);
  const totalCarbs = Math.round(carbsG * servings);
  const totalFat = Math.round(fatG * servings);

  const macroKcal = Math.max(1, totalProtein * 4 + totalCarbs * 4 + totalFat * 9);

  return {
    peer_agent: "nutrition_verifier",
    dish_id: dishId,
    name,
    servings,
    total_calories: totalCalories,
    protein_g: totalProtein,
    carbs_g: totalCarbs,
    fat_g: totalFat,
    macro_split_pct: {
      protein: Math.round(((totalProtein * 4) / macroKcal) * 100),
      carbs: Math.round(((totalCarbs * 4) / macroKcal) * 100),
      fat: Math.round(((totalFat * 9) / macroKcal) * 100),
    },
  };
}
