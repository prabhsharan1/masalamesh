import type {
  Dish,
  MenuCorpus,
  PeerAllergenMatrix,
  PeerMacros,
  ReservationResponse,
} from "./types";

export interface SearchMenuParams {
  query?: string;
  dietary_facets?: string[];
  max_spice_level?: number;
  max_price_usd?: number;
}

/**
 * Tool 1/4 declared in agent-manifest.json: deterministic local menu search.
 */
export function search_menu(corpus: MenuCorpus, params: SearchMenuParams): Dish[] {
  const tokens = (params.query || "")
    .toLowerCase()
    .split(/\s+/)
    .filter(Boolean);

  return corpus.dishes.filter((d) => {
    if (params.max_spice_level !== undefined && d.spice_level > params.max_spice_level) {
      return false;
    }
    if (params.max_price_usd !== undefined && d.price_usd > params.max_price_usd) {
      return false;
    }
    if (params.dietary_facets && params.dietary_facets.length > 0) {
      if (!params.dietary_facets.every((f) => d.dietary_facets.includes(f))) {
        return false;
      }
    }
    if (tokens.length > 0) {
      const hay = `${d.name} ${d.category} ${d.description} ${d.ingredients.join(" ")}`.toLowerCase();
      if (!tokens.some((tok) => hay.includes(tok))) return false;
    }
    return true;
  });
}

export interface CheckDietaryParams {
  dish_ids: string[];
  avoid_allergens: string[];
  require_facets: string[];
}

/**
 * Tool 2/4 declared in agent-manifest.json: exact dietary & allergen matrix check.
 */
export function check_dietary(corpus: MenuCorpus, params: CheckDietaryParams) {
  return params.dish_ids.map((id) => {
    const dish = corpus.dishes.find((d) => d.dish_id === id);
    if (!dish) {
      return {
        dish_id: id,
        safe: false,
        matched_allergens: [] as string[],
        missing_facets: [] as string[],
        notes: "Unknown dish_id; cannot verify safety.",
      };
    }
    const matched_allergens = dish.allergens.filter((a) =>
      params.avoid_allergens.some((av) => av.replace(/s$/, "") === a.replace(/s$/, ""))
    );
    const missing_facets = params.require_facets.filter((f) => !dish.dietary_facets.includes(f));
    const safe = matched_allergens.length === 0 && missing_facets.length === 0;
    return {
      dish_id: dish.dish_id,
      safe,
      matched_allergens,
      missing_facets,
      notes: safe
        ? dish.dietary_facets.includes("jain_available")
          ? "Verified safe. Request Jain prep (no onion, garlic, or root vegetables)."
          : "Verified safe."
        : `Conflict detected (${[
            matched_allergens.length ? `allergens: ${matched_allergens.join(", ")}` : "",
            missing_facets.length ? `missing: ${missing_facets.join(", ")}` : "",
          ]
            .filter(Boolean)
            .join("; ")}).`,
    };
  });
}

export interface CreateReservationParams {
  guest_name: string;
  party_size: number;
  slot_ts: string;
  dietary_notes?: string;
}

/**
 * Tool 3/4 declared in agent-manifest.json: idempotent booking via Go backend.
 */
export async function create_reservation(
  apiBase: string,
  idempotencyKey: string,
  params: CreateReservationParams
): Promise<{ status: number; data: ReservationResponse }> {
  const res = await fetch(`${apiBase}/v1/tools/reservations`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "Idempotency-Key": idempotencyKey,
    },
    body: JSON.stringify(params),
  });
  const body = await res.json();
  if (!res.ok) {
    throw new Error(body?.message || body?.error || `Reservation failed (${res.status})`);
  }
  return { status: res.status, data: body as ReservationResponse };
}

interface PeerModule {
  verify_allergen_matrix: (payload: Record<string, unknown>) => PeerAllergenMatrix;
  estimate_macros: (payload: Record<string, unknown>) => PeerMacros;
}

/**
 * Tool 4/4 declared in agent-manifest.json: dynamically imports an approved
 * peer agent's CORS ESM tool module and runs allergen + macro verification.
 */
export async function verify_nutrition_with_peer(
  peerModuleUrl: string,
  sanitizedPayload: Record<string, unknown>
): Promise<{ matrix: PeerAllergenMatrix; macros: PeerMacros }> {
  const mod = (await import(/* @vite-ignore */ peerModuleUrl)) as PeerModule;
  if (typeof mod.verify_allergen_matrix !== "function" || typeof mod.estimate_macros !== "function") {
    throw new Error(`Peer module ${peerModuleUrl} missing required WWAW tool exports.`);
  }
  const matrix = mod.verify_allergen_matrix(sanitizedPayload);
  const macros = mod.estimate_macros(sanitizedPayload);
  return { matrix, macros };
}
