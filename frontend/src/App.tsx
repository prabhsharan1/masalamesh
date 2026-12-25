import { useEffect, useRef, useState } from "react";
import { Clock, MapPin, ShieldCheck } from "lucide-react";
import { ConciergeChat } from "./components/ConciergeChat";
import { HeaderBar } from "./components/HeaderBar";
import { ManifestInspectorModal } from "./components/ManifestInspectorModal";
import { MenuExplorer } from "./components/MenuExplorer";
import { PeerConsentModal } from "./components/PeerConsentModal";
import { ReservationPanel } from "./components/ReservationPanel";
import { TelemetryDrawer } from "./components/TelemetryDrawer";
import { BYOK_PRESETS, loadBYOKKey } from "./runtime/byok-providers";
import { BrowserAgentRuntime } from "./runtime/browser-agent";
import { loadFlagshipBundle } from "./runtime/manifest-loader";
import type {
  AgentManifest,
  AgentMessage,
  AgentNetwork,
  BYOKConfig,
  Dish,
  GatewayHealth,
  InferenceMode,
  MenuCorpus,
  PeerConsentRequest,
} from "./runtime/types";

const API_BASE = ((import.meta.env.VITE_API_BASE_URL as string | undefined) || "").replace(/\/+$/, "");

export default function App() {
  const [manifest, setManifest] = useState<AgentManifest | null>(null);
  const [network, setNetwork] = useState<AgentNetwork | null>(null);
  const [corpus, setCorpus] = useState<MenuCorpus | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);

  const [health, setHealth] = useState<GatewayHealth>({ status: "warming" });
  const [mode, setMode] = useState<InferenceMode>("mode_a");
  const [byokConfig, setByokConfig] = useState<BYOKConfig>({
    provider: "otari",
    model: BYOK_PRESETS.otari.defaultModel,
    baseUrl: BYOK_PRESETS.otari.defaultBaseUrl,
    apiKey: loadBYOKKey("otari"),
  });

  const [messages, setMessages] = useState<AgentMessage[]>([
    {
      id: "welcome",
      role: "assistant",
      content:
        "Welcome to MasalaMesh Kitchen. I run inside your browser using our WWAW MVP 0.3 agent graph. Ask about dishes, spice levels, allergens, Jain/halal prep, or click \"Verify w/ Peer\" to trigger a consent-gated cross-origin nutrition check.",
      timestamp: new Date().toISOString(),
      cacheTier: "LOCAL_GROUNDED",
      provider: "browser-runtime",
    },
  ]);
  const [sending, setSending] = useState(false);

  const [telemetryOpen, setTelemetryOpen] = useState(false);
  const [manifestOpen, setManifestOpen] = useState(false);
  const [consentReq, setConsentReq] = useState<PeerConsentRequest | null>(null);
  const [peerBusy, setPeerBusy] = useState(false);
  const [peerError, setPeerError] = useState<string | null>(null);

  const runtimeRef = useRef<BrowserAgentRuntime | null>(null);

  useEffect(() => {
    let active = true;
    loadFlagshipBundle()
      .then((bundle) => {
        if (!active) return;
        setManifest(bundle.manifest);
        setNetwork(bundle.network);
        setCorpus(bundle.corpus);
        runtimeRef.current = new BrowserAgentRuntime({
          apiBase: API_BASE,
          manifest: bundle.manifest,
          network: bundle.network,
          corpus: bundle.corpus,
          mode,
          byokConfig,
        });
      })
      .catch((err) => {
        if (!active) return;
        setLoadError(err instanceof Error ? err.message : String(err));
      });
    return () => {
      active = false;
    };
  }, []);

  // Warm-up ping on mount to wake Render free tier without blocking static rendering.
  useEffect(() => {
    const ctrl = new AbortController();
    const timer = window.setTimeout(() => ctrl.abort(), 8000);
    fetch(`${API_BASE}/healthz`, { signal: ctrl.signal })
      .then(async (res) => {
        if (!res.ok) throw new Error("unhealthy");
        const data = await res.json();
        setHealth({
          status: "ready",
          replicaId: data.replica_id,
          corpusVersion: data.corpus_version,
          redis: data.redis,
          postgres: data.postgres,
          l1Faqs: data.l1_faqs,
          l1Vectors: data.l1_vectors,
        });
      })
      .catch(() => {
        setHealth({ status: "offline" });
      })
      .finally(() => window.clearTimeout(timer));
    return () => {
      window.clearTimeout(timer);
      ctrl.abort();
    };
  }, []);

  // Re-sync after the async bundle load too: the runtime is created once with the first-render
  // mode/BYOK snapshot, so a toggle made while the manifest was still loading would be lost.
  useEffect(() => {
    runtimeRef.current?.updateOptions({ mode, byokConfig });
  }, [mode, byokConfig, corpus]);

  const handleSend = async (query: string) => {
    if (!runtimeRef.current) return;
    const userMsg: AgentMessage = {
      id: `user_${crypto.randomUUID()}`,
      role: "user",
      content: query,
      timestamp: new Date().toISOString(),
    };
    setMessages((prev) => [...prev, userMsg]);
    setSending(true);
    try {
      const reply = await runtimeRef.current.sendMessage(query);
      setMessages((prev) => [...prev, reply]);
    } finally {
      setSending(false);
    }
  };

  const handleAskDish = (dish: Dish) => {
    void handleSend(
      `Tell me about ${dish.name}: is it nut-free, gluten-free, and available Jain-style?`
    );
  };

  const handleVerifyPeer = (dish: Dish) => {
    if (!runtimeRef.current) return;
    setPeerError(null);
    const req = runtimeRef.current.preparePeerConsent(
      dish,
      ["nuts"],
      ["jain_available"],
      `Verify ${dish.name} with peer nutrition agent`
    );
    setConsentReq(req);
  };

  const handleApprovePeer = async () => {
    if (!runtimeRef.current || !consentReq) return;
    setPeerBusy(true);
    setPeerError(null);
    try {
      const result = await runtimeRef.current.executePeerVerification(consentReq);
      setMessages((prev) => [
        ...prev,
        {
          id: `peer_${crypto.randomUUID()}`,
          role: "assistant",
          content: `Cross-origin verification completed for ${result.matrix.name}. ${result.matrix.cross_contamination_warning}`,
          timestamp: new Date().toISOString(),
          mode,
          agentTrace: ["masala_concierge", `peer:${result.peerAgent}`],
          cacheTier: "LOCAL_GROUNDED",
          provider: result.origin,
          peerResult: result,
        },
      ]);
      setConsentReq(null);
    } catch (err) {
      setPeerError(
        `Could not reach peer agent at ${consentReq.peerOrigin}. Start it with "make dev-peer" (port 4174). Details: ${
          err instanceof Error ? err.message : String(err)
        }`
      );
    } finally {
      setPeerBusy(false);
    }
  };

  if (loadError) {
    return (
      <div className="flex min-h-screen items-center justify-center p-6 text-center">
        <div className="glass-panel max-w-md rounded-2xl p-6">
          <h1 className="text-lg font-bold text-rose-300">Failed to load WWAW bundle</h1>
          <p className="mt-2 text-xs text-stone-300">{loadError}</p>
        </div>
      </div>
    );
  }

  if (!corpus || !manifest || !network) {
    return (
      <div className="flex min-h-screen items-center justify-center text-sm text-amber-200">
        Loading MasalaMesh agent manifest and menu corpus…
      </div>
    );
  }

  return (
    <div className="min-h-screen bg-[radial-gradient(ellipse_at_top,_rgba(245,158,11,0.12),_transparent_55%)] pb-24">
      <HeaderBar
        health={health}
        mode={mode}
        onModeChange={setMode}
        telemetryOpen={telemetryOpen}
        onToggleTelemetry={() => setTelemetryOpen((o) => !o)}
        onOpenManifest={() => setManifestOpen(true)}
      />

      <main className="mx-auto max-w-7xl px-4 py-6 sm:px-6">
        <section className="mb-6 rounded-3xl border border-amber-500/20 bg-gradient-to-br from-[#1d140e] via-[#140f0c] to-[#0f1713] p-6 sm:p-8">
          <div className="flex flex-wrap items-center justify-between gap-6">
            <div className="max-w-2xl">
              <p className="text-xs font-semibold uppercase tracking-[0.2em] text-amber-400">
                {corpus.restaurant.tagline}
              </p>
              <h2 className="mt-2 text-3xl font-bold tracking-tight text-amber-50 sm:text-4xl">
                Spice, Precision, and Open Agentic Federation.
              </h2>
              <p className="mt-3 text-sm leading-relaxed text-stone-300">
                Browse our allergen-tagged kitchen, run our multi-agent network directly in your browser (Mode A cached Go gateway or Mode B BYOK/Otari/Ollama), and cross-check dishes with an independent peer agent origin.
              </p>
              <div className="mt-4 flex flex-wrap gap-4 text-xs text-stone-300">
                <span className="inline-flex items-center gap-1.5">
                  <MapPin className="h-3.5 w-3.5 text-amber-400" />
                  {corpus.restaurant.address}
                </span>
                <span className="inline-flex items-center gap-1.5">
                  <Clock className="h-3.5 w-3.5 text-amber-400" />
                  Sun: {corpus.restaurant.hours.sun}
                </span>
                <span className="inline-flex items-center gap-1.5 text-emerald-300">
                  <ShieldCheck className="h-3.5 w-3.5" />
                  100% Zabiha Halal · Dedicated Jain Prep
                </span>
              </div>
            </div>
          </div>
        </section>

        <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_400px]">
          <div className="space-y-6">
            <MenuExplorer
              corpus={corpus}
              onAskDish={handleAskDish}
              onVerifyPeer={handleVerifyPeer}
            />
            <ReservationPanel apiBase={API_BASE} />
          </div>

          <ConciergeChat
            messages={messages}
            mode={mode}
            byokConfig={byokConfig}
            onBYOKChange={setByokConfig}
            sending={sending}
            onSend={(q) => void handleSend(q)}
            onTriggerPeerConsent={(req) => {
              setPeerError(null);
              setConsentReq(req);
            }}
          />
        </div>
      </main>

      <PeerConsentModal
        request={consentReq}
        busy={peerBusy}
        error={peerError}
        onApprove={() => void handleApprovePeer()}
        onCancel={() => {
          setConsentReq(null);
          setPeerError(null);
        }}
      />

      <ManifestInspectorModal
        open={manifestOpen}
        manifest={manifest}
        network={network}
        onClose={() => setManifestOpen(false)}
      />

      <TelemetryDrawer
        isOpen={telemetryOpen}
        apiBase={API_BASE}
        simulatorPrompts={corpus.simulator_prompts}
        onClose={() => setTelemetryOpen(false)}
      />
    </div>
  );
}
