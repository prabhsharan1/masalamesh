#!/usr/bin/env node
// Zero-dependency validator for WWAW MVP Profile 0.3 manifests, network graphs,
// peer CORS headers, and the single-source MasalaMesh menu corpus.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";

const ROOT = resolve(import.meta.dirname, "..");

function readJSON(relPath) {
  const full = resolve(ROOT, relPath);
  return JSON.parse(readFileSync(full, "utf8"));
}

function readText(relPath) {
  return readFileSync(resolve(ROOT, relPath), "utf8");
}

function assert(cond, msg) {
  if (!cond) {
    throw new Error(`VALIDATION FAILED: ${msg}`);
  }
}

function validateManifest(relPath, networkPath, expectedMode) {
  const m = readJSON(relPath);
  assert(m.schema_version === "0.3", `${relPath}: schema_version must be "0.3"`);
  assert(typeof m.site_name === "string" && m.site_name.length > 0, `${relPath}: missing site_name`);
  assert(Array.isArray(m.networks) && m.networks.length > 0, `${relPath}: networks must be non-empty array`);
  assert(m.actions && Array.isArray(m.actions.agentTools) && m.actions.agentTools.length > 0, `${relPath}: actions.agentTools must be non-empty`);
  assert(m.peer_policy && m.peer_policy.mode === expectedMode, `${relPath}: peer_policy.mode must be "${expectedMode}"`);
  assert(Array.isArray(m.peer_policy.allowed_peers) && m.peer_policy.allowed_peers.length > 0, `${relPath}: peer_policy.allowed_peers must be non-empty`);
  assert(m.sly_data_policy && m.sly_data_policy.strip_credentials_on_peer_call === true, `${relPath}: sly_data_policy.strip_credentials_on_peer_call must be true`);
  assert(m.sly_data_policy.never_transmit_api_keys_to_backend === true, `${relPath}: sly_data_policy.never_transmit_api_keys_to_backend must be true`);

  const net = readJSON(networkPath);
  assert(net.schema_version === "0.3", `${networkPath}: schema_version must be "0.3"`);
  assert(typeof net.max_steps === "number" && net.max_steps >= 1 && net.max_steps <= 20, `${networkPath}: max_steps must be between 1 and 20`);
  assert(net.agents && typeof net.agents === "object", `${networkPath}: missing agents map`);
  const frontAgent = m.networks[0].front_agent;
  assert(net.front_agent === frontAgent, `${networkPath}: front_agent mismatch with manifest`);
  assert(Object.hasOwn(net.agents, frontAgent), `${networkPath}: front_agent "${frontAgent}" missing from agents`);

  const allowedTools = new Set([...m.actions.agentTools, ...Object.keys(net.agents)]);
  for (const [agentName, agent] of Object.entries(net.agents)) {
    assert(typeof agent.description === "string" && agent.description.length > 0, `${networkPath}: agent ${agentName} missing description`);
    assert(typeof agent.instructions === "string" && agent.instructions.length > 0, `${networkPath}: agent ${agentName} missing instructions`);
    assert(Array.isArray(agent.tools), `${networkPath}: agent ${agentName} tools must be an array`);
    for (const tool of agent.tools) {
      assert(allowedTools.has(tool), `${networkPath}: agent ${agentName} references undeclared tool "${tool}"`);
    }
  }
}

function validateMenuCorpus(relPath) {
  const c = readJSON(relPath);
  assert(Number.isInteger(c.corpus_version) && c.corpus_version >= 1, `${relPath}: corpus_version must be positive int`);
  assert(Array.isArray(c.valid_dietary_facets) && c.valid_dietary_facets.length > 0, `${relPath}: missing valid_dietary_facets`);
  const facetSet = new Set(c.valid_dietary_facets);

  assert(Array.isArray(c.dishes) && c.dishes.length >= 15, `${relPath}: expected at least 15 dishes`);
  const dishIds = new Set();
  for (const d of c.dishes) {
    assert(typeof d.dish_id === "string" && d.dish_id.length > 0, `${relPath}: dish missing dish_id`);
    assert(!dishIds.has(d.dish_id), `${relPath}: duplicate dish_id "${d.dish_id}"`);
    dishIds.add(d.dish_id);
    assert(typeof d.price_usd === "number" && d.price_usd >= 0, `${relPath}: invalid price for ${d.dish_id}`);
    assert(Number.isInteger(d.spice_level) && d.spice_level >= 0 && d.spice_level <= 5, `${relPath}: invalid spice_level for ${d.dish_id}`);
    assert(Array.isArray(d.allergens), `${relPath}: missing allergens array for ${d.dish_id}`);
    assert(Array.isArray(d.dietary_facets), `${relPath}: missing dietary_facets for ${d.dish_id}`);
    for (const f of d.dietary_facets) {
      assert(facetSet.has(f), `${relPath}: unknown dietary facet "${f}" on ${d.dish_id}`);
    }
    assert(d.nutrition && d.nutrition.calories > 0, `${relPath}: missing nutrition calories for ${d.dish_id}`);
  }

  assert(Array.isArray(c.policies) && c.policies.length >= 6, `${relPath}: expected at least 6 policy entries`);
  assert(Array.isArray(c.simulator_prompts) && c.simulator_prompts.length === 4, `${relPath}: expected exactly 4 allowlisted simulator_prompts`);
  for (const sp of c.simulator_prompts) {
    assert(typeof sp.prompt_id === "string" && sp.prompt_id.startsWith("sim_"), `${relPath}: invalid simulator prompt_id`);
    assert(typeof sp.query === "string" && sp.query.length > 0, `${relPath}: empty simulator prompt query`);
    for (const f of sp.expected_facets || []) {
      assert(facetSet.has(f), `${relPath}: simulator prompt ${sp.prompt_id} has unknown facet "${f}"`);
    }
    for (const id of sp.expected_dish_ids || []) {
      assert(dishIds.has(id), `${relPath}: simulator prompt ${sp.prompt_id} references unknown dish "${id}"`);
    }
  }
}

function validatePeerHeaders(relPath) {
  const txt = readText(relPath);
  assert(txt.includes("Access-Control-Allow-Origin: *"), `${relPath}: must contain Access-Control-Allow-Origin: *`);
  assert(txt.includes("Access-Control-Allow-Methods:"), `${relPath}: must contain Access-Control-Allow-Methods`);
}

validateManifest(
  "frontend/public/.well-known/agent-manifest.json",
  "frontend/public/agents/masala-mesh.network.json",
  "closed"
);
validateManifest(
  "peer-nutrition-agent/public/.well-known/agent-manifest.json",
  "peer-nutrition-agent/public/agents/nutrition-verifier.network.json",
  "open"
);
validateMenuCorpus("frontend/public/data/menu-corpus.json");
validatePeerHeaders("peer-nutrition-agent/public/_headers");

console.log("ALL WWAW MVP 0.3 MANIFESTS, NETWORKS, HEADERS, AND MENU CORPUS VALID");
