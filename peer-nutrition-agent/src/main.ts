// Standalone dashboard for the independent NutriVerify Peer Agent origin (:4174).
// Renders everything with textContent (zero innerHTML XSS exposure).

const app = document.getElementById("app");

function el<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  attrs?: Record<string, string>,
  text?: string
): HTMLElementTagNameMap[K] {
  const node = document.createElement(tag);
  if (attrs) {
    for (const [k, v] of Object.entries(attrs)) {
      node.setAttribute(k, v);
    }
  }
  if (text !== undefined) node.textContent = text;
  return node;
}

async function init() {
  if (!app) return;

  const badge = el("span", { class: "badge" }, "WWAW MVP 0.3 · Independent Peer Origin · CORS Open");
  const title = el("h1", {}, "NutriVerify Peer Agent");
  const desc = el(
    "p",
    {},
    `Read-only cross-origin verifier hosted on its own independent origin (${window.location.origin}). Calling agents discover /.well-known/agent-manifest.json and dynamically import /src/verifier-actions.js with credentials stripped via sly_data_policy.`
  );

  const links = el("div", { class: "links", style: "margin-bottom: 20px;" });
  const manifestLink = el("a", { href: "/.well-known/agent-manifest.json", target: "_blank" }, "agent-manifest.json");
  const netLink = el("a", { href: "/agents/nutrition-verifier.network.json", target: "_blank" }, "nutrition-verifier.network.json");
  const modLink = el("a", { href: "/src/verifier-actions.js", target: "_blank" }, "verifier-actions.js");
  links.append(manifestLink, netLink, modLink);

  const grid = el("div", { class: "grid" });

  const manifestCard = el("div", { class: "card" });
  manifestCard.append(el("h2", {}, "Published Agent Manifest"));
  const manifestPre = el("pre", {}, "Loading /.well-known/agent-manifest.json...");
  manifestCard.append(manifestPre);

  const runnerCard = el("div", { class: "card" });
  runnerCard.append(el("h2", {}, "Interactive Tool Runner"));
  const btnSafe = el("button", {}, "Test Paneer Tikka (Nut-Free + Jain)");
  const btnConflict = el("button", { class: "secondary" }, "Test Malai Kofta (Nut Conflict)");
  const outputPre = el("pre", {}, "Click a button to invoke /src/verifier-actions.js locally.");
  runnerCard.append(btnSafe, btnConflict, outputPre);

  grid.append(manifestCard, runnerCard);
  app.append(badge, title, desc, links, grid);

  try {
    const res = await fetch("/.well-known/agent-manifest.json");
    const json = await res.json();
    manifestPre.textContent = JSON.stringify(json, null, 2);
  } catch (err) {
    manifestPre.textContent = `Failed to load manifest: ${String(err)}`;
  }

  const runCheck = async (sample: Record<string, unknown>) => {
    try {
      const modPath = "/src/verifier-actions.js";
      const mod = await import(/* @vite-ignore */ modPath);
      const matrix = mod.verify_allergen_matrix(sample);
      const macros = mod.estimate_macros(sample);
      outputPre.textContent = JSON.stringify({ matrix, macros }, null, 2);
    } catch (err) {
      outputPre.textContent = `Tool invocation failed: ${String(err)}`;
    }
  };

  btnSafe.addEventListener("click", () => {
    void runCheck({
      dish_id: "paneer_tikka",
      name: "Tandoori Paneer Tikka",
      ingredients: ["paneer", "yogurt", "kashmiri_chili", "cumin"],
      allergens: ["dairy"],
      dietary_facets: ["vegetarian", "gluten_free", "nut_free", "jain_available"],
      avoid_allergens: ["nuts"],
      require_facets: ["jain_available"],
      nutrition: { calories: 380, protein_g: 22, carbs_g: 11, fat_g: 28 },
      servings: 1,
    });
  });

  btnConflict.addEventListener("click", () => {
    void runCheck({
      dish_id: "malai_kofta",
      name: "Royal Malai Kofta",
      ingredients: ["paneer", "potato", "cashew", "almond", "cream"],
      allergens: ["dairy", "nuts", "gluten"],
      dietary_facets: ["vegetarian", "egg_free", "halal"],
      avoid_allergens: ["nuts"],
      require_facets: ["jain_available"],
      nutrition: { calories: 610, protein_g: 15, carbs_g: 42, fat_g: 43 },
      servings: 1,
    });
  });
}

void init();
