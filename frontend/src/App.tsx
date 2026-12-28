import { useCallback, useEffect, useRef, useState } from "react";
import { Clock, MapPin, Phone, ShieldCheck, SlidersHorizontal } from "lucide-react";
import { ConciergeChat } from "./components/ConciergeChat";
import { HeaderBar } from "./components/HeaderBar";
import { ManifestInspectorModal } from "./components/ManifestInspectorModal";
import { MenuExplorer } from "./components/MenuExplorer";
import { PeerConsentModal } from "./components/PeerConsentModal";
import { ReservationPanel } from "./components/ReservationPanel";
import { TelemetryDrawer } from "./components/TelemetryDrawer";
import { BYOK_PRESETS, loadBYOKKey } from "./runtime/byok-providers";
import { BrowserAgentRuntime } from "./runtime/browser-agent";
import { formatLocalDateStr, getOperatingHoursForDate } from "./runtime/hours";
import { loadFlagshipBundle, normalizeBaseUrl } from "./runtime/manifest-loader";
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

const API_BASE = normalizeBaseUrl(import.meta.env.VITE_API_BASE_URL as string | undefined);

function createWelcomeMessage(): AgentMessage {
  return {
    id: "welcome",
    role: "assistant",
    content:
      "Welcome to MasalaMesh Kitchen. Ask me about our dishes, spice levels, nut-free or Jain options, opening hours, or click \"Allergen & nutrition check\" on any plate for an independent verification.",
    timestamp: new Date().toISOString(),
    cacheTier: "LOCAL_GROUNDED",
    provider: "browser-runtime",
  };
}

export default function App() {
  const [manifest, setManifest] = useState<AgentManifest | null>(null);
  const [network, setNetwork] = useState<AgentNetwork | null>(null);
  const [corpus, setCorpus] = useState<MenuCorpus | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);

  const [health, setHealth] = useState<GatewayHealth>({ status: "warming" });
  const [mode, setMode] = useState<InferenceMode>("mode_a");
  const [engineMode, setEngineMode] = useState(false);
  const [chatOpen, setChatOpen] = useState(false);
  const [routerOpenSignal, setRouterOpenSignal] = useState(0);

  const [byokConfig, setByokConfig] = useState<BYOKConfig>({
    provider: "otari",
    model: BYOK_PRESETS.otari.defaultModel,
    baseUrl: BYOK_PRESETS.otari.defaultBaseUrl,
    apiKey: loadBYOKKey("otari"),
  });

  const [messages, setMessages] = useState<AgentMessage[]>(() => [createWelcomeMessage()]);
  const [sending, setSending] = useState(false);

  const [telemetryOpen, setTelemetryOpen] = useState(false);
  const [manifestOpen, setManifestOpen] = useState(false);
  const [consentReq, setConsentReq] = useState<PeerConsentRequest | null>(null);
  const [peerTarget, setPeerTarget] = useState<{
    dish: Dish;
    avoid: string[];
    require: string[];
  } | null>(null);
  const [peerBusy, setPeerBusy] = useState(false);
  const [peerError, setPeerError] = useState<string | null>(null);
  const [bookingRefresh, setBookingRefresh] = useState<{
    phone?: string;
    code?: string;
    nonce: number;
  } | null>(null);

  const runtimeRef = useRef<BrowserAgentRuntime | null>(null);
  const sendingRef = useRef(false);
  const healthRetryDoneRef = useRef(false);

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
          onBookingActivity: (phone, code) => {
            setBookingRefresh((prev) => ({
              phone,
              code,
              nonce: (prev?.nonce ?? 0) + 1,
            }));
          },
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

  // Warm-up ping on mount with 60s timeout (Render free tier cold start) + 1 retry after 6s.
  const checkHealth = useCallback((isRetry = false) => {
    setHealth((prev) => (prev.status === "ready" ? prev : { status: "warming" }));
    const ctrl = new AbortController();
    const timer = window.setTimeout(() => ctrl.abort(), 60000);
    fetch(`${API_BASE}/v1/status`, { signal: ctrl.signal })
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
        if (!isRetry && !healthRetryDoneRef.current) {
          healthRetryDoneRef.current = true;
          window.setTimeout(() => checkHealth(true), 6000);
        }
      })
      .finally(() => window.clearTimeout(timer));
  }, []);

  useEffect(() => {
    checkHealth(false);
  }, [checkHealth]);

  // Re-sync after the async bundle load too so early toggles are never lost.
  useEffect(() => {
    runtimeRef.current?.updateOptions({ mode, byokConfig });
  }, [mode, byokConfig, corpus]);

  const handleResetChat = () => {
    if (!sending) {
      setMessages([createWelcomeMessage()]);
    }
  };

  const handleSend = async (query: string) => {
    if (!runtimeRef.current || sendingRef.current) return;
    sendingRef.current = true;
    setChatOpen(true);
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
      sendingRef.current = false;
      setSending(false);
    }
  };

  const handleAskDish = (dish: Dish) => {
    void handleSend(
      `Tell me about ${dish.name}: is it nut-free, gluten-free, and available Jain-style?`
    );
  };

  const handleVerifyPeer = (dish: Dish, activeFacets: string[] = []) => {
    if (!runtimeRef.current) return;
    setPeerError(null);
    const defaultRequire =
      activeFacets.length > 0
        ? activeFacets.filter((f) => ["jain_available", "vegan", "gluten_free", "vegetarian"].includes(f))
        : dish.dietary_facets.includes("jain_available")
          ? ["jain_available"]
          : [];
    const defaultAvoid = ["nuts"];
    setPeerTarget({ dish, avoid: defaultAvoid, require: defaultRequire });
    const req = runtimeRef.current.preparePeerConsent(
      dish,
      defaultAvoid,
      defaultRequire,
      `Verify ${dish.name} with peer nutrition agent`
    );
    setConsentReq(req);
  };

  const handlePeerConstraintsChange = (avoid: string[], require: string[]) => {
    if (!runtimeRef.current || !peerTarget) return;
    setPeerTarget({ dish: peerTarget.dish, avoid, require });
    setConsentReq(
      runtimeRef.current.preparePeerConsent(
        peerTarget.dish,
        avoid,
        require,
        `Verify ${peerTarget.dish.name} with peer nutrition agent`
      )
    );
  };

  const handleApprovePeer = async () => {
    if (!runtimeRef.current || !consentReq) return;
    setPeerBusy(true);
    setPeerError(null);
    try {
      const result = await runtimeRef.current.executePeerVerification(consentReq);
      setChatOpen(true);
      setMessages((prev) => [
        ...prev,
        {
          id: `peer_${crypto.randomUUID()}`,
          role: "assistant",
          content: `Independent allergen check completed for ${result.matrix.name}. ${result.matrix.cross_contamination_warning}`,
          timestamp: new Date().toISOString(),
          mode,
          agentTrace: ["masala_concierge", `peer:${result.peerAgent}`],
          cacheTier: "LOCAL_GROUNDED",
          provider: result.origin,
          peerResult: result,
        },
      ]);
      setConsentReq(null);
      setPeerTarget(null);
    } catch (err) {
      setPeerError(
        `Could not reach peer agent at ${consentReq.peerOrigin}. Start it with "npm run dev:peer" (port 4174). Details: ${
          err instanceof Error ? err.message : String(err)
        }`
      );
    } finally {
      setPeerBusy(false);
    }
  };

  if (loadError) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-[#FAF6F0] p-6 text-center">
        <div className="bistro-card max-w-md rounded-3xl p-6">
          <h1 className="font-serif-display text-xl font-semibold text-[#8E2F10]">
            Couldn't load our menu
          </h1>
          <p className="mt-2 text-xs text-[#6B5D53]">{loadError}</p>
        </div>
      </div>
    );
  }

  if (!corpus || !manifest || !network) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-[#FAF6F0] font-serif-display text-lg text-[#6B5D53]">
        Setting the table…
      </div>
    );
  }

  const todayHours = getOperatingHoursForDate(formatLocalDateStr(new Date()));
  const streetAddress = corpus.restaurant.address.split(",")[0];

  return (
    <div id="top" className="min-h-screen bg-[#FAF6F0] text-[#1F1915]">
      <HeaderBar
        health={health}
        mode={mode}
        byokProviderLabel={BYOK_PRESETS[byokConfig.provider].label}
        onOpenRouterSettings={() => {
          setChatOpen(true);
          setRouterOpenSignal((n) => n + 1);
        }}
        onRetryHealth={() => checkHealth(false)}
        engineMode={engineMode}
        onToggleEngine={() => setEngineMode((v) => !v)}
        telemetryOpen={telemetryOpen}
        onToggleTelemetry={() => setTelemetryOpen((o) => !o)}
        onOpenManifest={() => setManifestOpen(true)}
        onOpenHost={() => setChatOpen(true)}
      />

      <main className="mx-auto max-w-6xl space-y-16 px-4 py-8 sm:px-6 sm:py-12">
        {/* Editorial Bistro Hero */}
        <section className="grid items-center gap-8 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.1fr)] lg:gap-12">
          <div>
            <p className="text-[11px] font-semibold uppercase tracking-[0.24em] text-[#B8431B]">
              Modern Indian Bistro · Grove Street
            </p>
            <h1 className="font-serif-display mt-3 text-4xl font-semibold leading-[1.08] tracking-tight text-[#1F1915] sm:text-5xl">
              Heirloom spices, oak-charred tandoor, and warm hospitality.
            </h1>
            <p className="mt-4 text-base leading-relaxed text-[#5A4D44]">
              Seasonal regional dishes crafted with 100% Zabiha Halal meats, dedicated Jain preparation pans, and transparent allergen care across every plate.
            </p>

            <div className="mt-7 flex flex-wrap gap-3">
              <a
                href="#reserve"
                className="inline-flex items-center justify-center rounded-full bg-[#B8431B] px-6 py-3 text-sm font-semibold text-[#FFFDF9] shadow-sm transition hover:bg-[#9C3715]"
              >
                Reserve a Table
              </a>
              <a
                href="#menu"
                className="inline-flex items-center justify-center rounded-full border border-[#C9B9A4] bg-[#FFFDF9] px-6 py-3 text-sm font-semibold text-[#1F1915] transition hover:border-[#1F1915]"
              >
                Explore Menu
              </a>
            </div>

            <div className="mt-8 flex flex-wrap gap-x-6 gap-y-2 border-t border-[#EAE0D2] pt-5 text-xs text-[#6B5D53]">
              <span className="inline-flex items-center gap-1.5">
                <Clock className="h-3.5 w-3.5 text-[#B8431B]" />
                {todayHours ? `Today · ${todayHours.hoursLabel}` : `Sun ${corpus.restaurant.hours.sun}`}
              </span>
              <span className="inline-flex items-center gap-1.5">
                <MapPin className="h-3.5 w-3.5 text-[#B8431B]" />
                {streetAddress}
              </span>
              <span className="inline-flex items-center gap-1.5 font-medium text-[#2A6B4A]">
                <ShieldCheck className="h-3.5 w-3.5" />
                Halal · Dedicated Jain Prep
              </span>
            </div>
          </div>

          <div className="relative overflow-hidden rounded-3xl border border-[#EAE0D2] bg-[#EFE6D8] shadow-xl shadow-[#1F1915]/10">
            <img
              src="/images/hero-table.jpg"
              alt="Overhead view of MasalaMesh Kitchen table with copper bowls of curry, garlic naan, saffron rice, and candlelight"
              className="aspect-[16/10] w-full object-cover"
            />
          </div>
        </section>

        <MenuExplorer
          corpus={corpus}
          onAskDish={handleAskDish}
          onVerifyPeer={handleVerifyPeer}
        />

        <ReservationPanel
          apiBase={API_BASE}
          engineMode={engineMode}
          externalRefresh={bookingRefresh}
          onBookingActivity={(code, phone) => runtimeRef.current?.rememberBooking(code, phone)}
        />
      </main>

      {/* Warm Footer with Discrete Judge / Engine Entry */}
      <footer id="hours" className="mt-20 border-t border-[#EAE0D2] bg-[#F3ECE2]">
        <div className="mx-auto flex max-w-6xl flex-col gap-6 px-4 py-12 sm:flex-row sm:items-end sm:justify-between sm:px-6">
          <div>
            <div className="font-serif-display text-2xl font-semibold text-[#1F1915]">
              MasalaMesh Kitchen
            </div>
            <div className="mt-2 flex flex-wrap gap-x-5 gap-y-1 text-xs text-[#5A4D44]">
              <span className="inline-flex items-center gap-1.5">
                <MapPin className="h-3.5 w-3.5 text-[#B8431B]" />
                {corpus.restaurant.address}
              </span>
              <span className="inline-flex items-center gap-1.5">
                <Phone className="h-3.5 w-3.5 text-[#B8431B]" />
                {corpus.restaurant.phone}
              </span>
            </div>
            <p className="mt-2 text-xs text-[#6B5D53]">
              Mon–Thu {corpus.restaurant.hours.mon_thu} · Fri–Sat {corpus.restaurant.hours.fri_sat} · Sun {corpus.restaurant.hours.sun}
            </p>
          </div>

          <button
            type="button"
            onClick={() => {
              setEngineMode(true);
              window.scrollTo({ top: 0, behavior: "smooth" });
            }}
            className="inline-flex items-center gap-1.5 self-start rounded-full border border-[#D4C5B2] bg-[#FFFDF9] px-4 py-2 text-xs font-medium text-[#5A4D44] transition hover:border-[#1F1915] hover:text-[#1F1915] sm:self-auto"
          >
            <SlidersHorizontal className="h-3.5 w-3.5" />
            Powered by WWAW 0.3 · Inspect Engine
          </button>
        </div>
      </footer>

      <ConciergeChat
        open={chatOpen}
        onOpen={() => setChatOpen(true)}
        onClose={() => setChatOpen(false)}
        engineMode={engineMode}
        messages={messages}
        mode={mode}
        onModeChange={setMode}
        agentTools={manifest.actions.agentTools}
        byokConfig={byokConfig}
        onBYOKChange={setByokConfig}
        sending={sending}
        onSend={(q) => void handleSend(q)}
        onResetChat={handleResetChat}
        openRouterSignal={routerOpenSignal}
        hideFloatingButton={telemetryOpen}
        onTriggerPeerConsent={(req) => {
          setPeerError(null);
          const dishId = String(req.sanitizedPayload.dish_id ?? "");
          const dish = corpus.dishes.find((d) => d.dish_id === dishId);
          if (dish) {
            const avoid = Array.isArray(req.sanitizedPayload.avoid_allergens)
              ? req.sanitizedPayload.avoid_allergens.map(String)
              : [];
            const require = Array.isArray(req.sanitizedPayload.require_facets)
              ? req.sanitizedPayload.require_facets.map(String)
              : [];
            setPeerTarget({ dish, avoid, require });
          } else {
            setPeerTarget(null);
          }
          setConsentReq(req);
        }}
      />

      <PeerConsentModal
        request={consentReq}
        busy={peerBusy}
        error={peerError}
        avoidAllergens={
          peerTarget?.avoid ??
          (Array.isArray(consentReq?.sanitizedPayload.avoid_allergens)
            ? consentReq.sanitizedPayload.avoid_allergens.map(String)
            : [])
        }
        requireFacets={
          peerTarget?.require ??
          (Array.isArray(consentReq?.sanitizedPayload.require_facets)
            ? consentReq.sanitizedPayload.require_facets.map(String)
            : [])
        }
        onConstraintsChange={handlePeerConstraintsChange}
        onApprove={() => void handleApprovePeer()}
        onCancel={() => {
          setConsentReq(null);
          setPeerTarget(null);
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
