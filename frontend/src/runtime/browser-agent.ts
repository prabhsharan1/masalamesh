import { callBYOKProvider } from "./byok-providers";
import { buildCompactLocalContext, retrieveLocalContext, synthesizeGroundedReply } from "./local-grounder";
import { defaultPeerOrigin, discoverPeer } from "./manifest-loader";
import { verify_nutrition_with_peer } from "./site-actions";
import { stripSlyData } from "./sly-data";
import type {
  AgentManifest,
  AgentMessage,
  AgentNetwork,
  BYOKConfig,
  Dish,
  InferResponse,
  InferenceMode,
  MenuCorpus,
  PeerConsentRequest,
  PeerVerificationResult,
} from "./types";

export interface RuntimeOptions {
  apiBase: string;
  manifest: AgentManifest;
  network: AgentNetwork;
  corpus: MenuCorpus;
  mode: InferenceMode;
  byokConfig: BYOKConfig;
}

/**
 * Unified WWAW MVP 0.3 Browser Agent Runtime.
 * Orchestrates BOTH Mode A (managed Go cache/guardrail gateway) and Mode B
 * (strict browser-direct BYOK/Otari/Ollama grounded against static menu-corpus.json).
 */
export class BrowserAgentRuntime {
  private opts: RuntimeOptions;

  constructor(opts: RuntimeOptions) {
    this.opts = opts;
  }

  updateOptions(partial: Partial<RuntimeOptions>): void {
    this.opts = { ...this.opts, ...partial };
  }

  /**
   * Builds a consent-gated cross-origin peer request with sly_data credentials stripped.
   */
  preparePeerConsent(
    dish: Dish,
    avoidAllergens: string[],
    requireFacets: string[],
    sourceQuery: string
  ): PeerConsentRequest {
    const peerOrigin = defaultPeerOrigin(this.opts.manifest);
    const rawPayload: Record<string, unknown> = {
      dish_id: dish.dish_id,
      name: dish.name,
      ingredients: dish.ingredients,
      allergens: dish.allergens,
      dietary_facets: dish.dietary_facets,
      avoid_allergens: avoidAllergens,
      require_facets: requireFacets,
      nutrition: dish.nutrition,
      servings: 1,
      // Sentinel fields prove sly_data_policy strips private keys without ever touching the real BYOK secret.
      api_key: "__redacted_by_sly_data__",
      byok_token: "__never_crosses_origin__",
    };

    const { sanitized, strippedKeys } = stripSlyData(
      rawPayload,
      this.opts.manifest.sly_data_policy.private_keys
    );

    return {
      peerOrigin,
      peerAgentName: "nutrition_verifier",
      peerModuleUrl: `${peerOrigin}/src/verifier-actions.js`,
      sanitizedPayload: sanitized,
      strippedKeys,
      sourceQuery,
    };
  }

  /**
   * Executes the cross-origin WWAW peer discovery + tool call ONLY after visitor approval.
   */
  async executePeerVerification(req: PeerConsentRequest): Promise<PeerVerificationResult> {
    const discovered = await discoverPeer(req.peerOrigin, this.opts.manifest);
    const { sanitized, strippedKeys } = stripSlyData(
      req.sanitizedPayload,
      this.opts.manifest.sly_data_policy.private_keys
    );
    const { matrix, macros } = await verify_nutrition_with_peer(discovered.moduleUrl, sanitized);
    return {
      origin: discovered.origin,
      peerAgent: discovered.network.front_agent,
      strippedKeys: [...new Set([...req.strippedKeys, ...strippedKeys])],
      matrix,
      macros,
    };
  }

  /**
   * Dispatches a user query through the browser-orchestrated .network.json graph.
   */
  async sendMessage(rawQuery: string): Promise<AgentMessage> {
    const query = rawQuery.trim();
    const id = `msg_${crypto.randomUUID()}`;
    const timestamp = new Date().toISOString();
    const localRet = retrieveLocalContext(query, this.opts.corpus);

    let suggestedPeerConsent: PeerConsentRequest | undefined;
    if (
      localRet.constraints.dishIds.length > 0 &&
      (localRet.constraints.avoidAllergens.length > 0 ||
        localRet.constraints.facets.length > 0 ||
        /allergen|macro|calorie|protein|nutrition|safe/i.test(query))
    ) {
      const targetDish = this.opts.corpus.dishes.find(
        (d) => d.dish_id === localRet.constraints.dishIds[0]
      );
      if (targetDish) {
        suggestedPeerConsent = this.preparePeerConsent(
          targetDish,
          localRet.constraints.avoidAllergens,
          localRet.constraints.facets,
          query
        );
      }
    }

    // Mode B: Strictly browser-direct BYOK/Otari/Ollama + static corpus grounding.
    // Zero requests sent to the Go backend!
    if (this.opts.mode === "mode_b") {
      if (localRet.injectionBlocked || localRet.offTopic) {
        const local = synthesizeGroundedReply(query, this.opts.corpus);
        return {
          id,
          role: "assistant",
          content: local.answer,
          timestamp,
          mode: "mode_b",
          agentTrace: [this.opts.network.front_agent, "local_guardrail"],
          cacheTier: "GUARDRAIL_REFUSAL",
          provider: "browser-guardrail",
          latencyMs: 0.4,
          tokensSaved: 420,
          citations: [],
          suggestedPeerConsent,
        };
      }

      const hasUsableBYOK =
        this.opts.byokConfig.provider === "ollama" ||
        this.opts.byokConfig.apiKey.trim().length > 0;

      if (hasUsableBYOK) {
        const systemPrompt = this.opts.network.agents[this.opts.network.front_agent].instructions;
        const userPrompt = `Menu Corpus Context:\n${buildCompactLocalContext(localRet)}\n\nQuestion: ${query}`;
        try {
          const byokRes = await callBYOKProvider(this.opts.byokConfig, systemPrompt, userPrompt);
          return {
            id,
            role: "assistant",
            content: byokRes.text,
            timestamp,
            mode: "mode_b",
            agentTrace: [this.opts.network.front_agent, "menu_rag_specialist", byokRes.providerLabel],
            cacheTier: "BYOK_DIRECT",
            provider: byokRes.providerLabel,
            latencyMs: byokRes.latencyMs,
            tokensSaved: 0,
            citations: localRet.citations,
            suggestedPeerConsent,
          };
        } catch (err) {
          const fallback = synthesizeGroundedReply(query, this.opts.corpus);
          return {
            id,
            role: "assistant",
            content: `${fallback.answer}\n\n[BYOK notice: ${err instanceof Error ? err.message : String(err)}]`,
            timestamp,
            mode: "mode_b",
            agentTrace: [this.opts.network.front_agent, "local_corpus_fallback"],
            cacheTier: "LOCAL_GROUNDED",
            provider: "static-corpus",
            latencyMs: 1.0,
            tokensSaved: 420,
            degraded: true,
            citations: fallback.retrieval.citations,
            suggestedPeerConsent,
          };
        }
      }

      const grounded = synthesizeGroundedReply(query, this.opts.corpus);
      return {
        id,
        role: "assistant",
        content: `${grounded.answer}\n\n[Local grounded mode — paste your API key in BYOK / router settings for live LLM prose.]`,
        timestamp,
        mode: "mode_b",
        agentTrace: [this.opts.network.front_agent, "menu_rag_specialist", "static_corpus"],
        cacheTier: "LOCAL_GROUNDED",
        provider: "static-corpus (enter BYOK key for LLM prose)",
        latencyMs: 0.8,
        tokensSaved: 420,
        citations: grounded.retrieval.citations,
        suggestedPeerConsent,
      };
    }

    // Mode A: Browser orchestrates the graph and swaps only the inference URL
    // to our Go distributed cache/guardrail gateway.
    try {
      const res = await fetch(`${this.opts.apiBase}/v1/agent/infer`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          query,
          agent_name: this.opts.network.front_agent,
          include_trace: true,
        }),
      });
      if (res.status === 429) {
        const body = await res.json().catch(() => ({}));
        return {
          id,
          role: "assistant",
          content: body?.message || "Rate limit reached on the managed gateway. Switch to a BYOK / Local provider in BYOK / router settings or retry shortly.",
          timestamp,
          mode: "mode_a",
          agentTrace: [this.opts.network.front_agent, "redis_token_bucket_429"],
          cacheTier: "GUARDRAIL_REFUSAL",
          provider: "rate-limiter",
          degraded: true,
        };
      }
      if (!res.ok) {
        throw new Error(`Gateway HTTP ${res.status}`);
      }
      const data = (await res.json()) as InferResponse;
      return {
        id,
        role: "assistant",
        content: data.answer,
        timestamp,
        mode: "mode_a",
        agentTrace: [this.opts.network.front_agent, data.replica_id, data.cache_tier],
        cacheTier: data.cache_tier,
        provider: data.provider,
        latencyMs: data.latency_ms,
        tokensSaved: data.tokens_saved,
        replicaId: data.replica_id,
        citations: data.citations,
        degraded: data.degraded,
        distinctIpProgress: data.distinct_ip_progress,
        suggestedPeerConsent,
      };
    } catch {
      // Graceful fallback to static local corpus when Render is cold/offline.
      const grounded = synthesizeGroundedReply(query, this.opts.corpus);
      return {
        id,
        role: "assistant",
        content: `${grounded.answer}\n\n[Gateway offline/warming up — answered locally from /data/menu-corpus.json]`,
        timestamp,
        mode: "mode_a",
        agentTrace: [this.opts.network.front_agent, "static_corpus_fallback"],
        cacheTier: grounded.offTopic ? "GUARDRAIL_REFUSAL" : "LOCAL_GROUNDED",
        provider: "local-fallback",
        latencyMs: 1.1,
        tokensSaved: 420,
        degraded: true,
        citations: grounded.retrieval.citations,
        suggestedPeerConsent,
      };
    }
  }
}
