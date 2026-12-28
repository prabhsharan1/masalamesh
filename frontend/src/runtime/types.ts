export type CacheTier =
  | "L1_EXACT"
  | "L1_SEMANTIC"
  | "L2_REDIS"
  | "GUARDRAIL_REFUSAL"
  | "LLM_LIVE"
  | "CIRCUIT_FALLBACK"
  | "BYOK_DIRECT"
  | "LOCAL_GROUNDED";

export type InferenceMode = "mode_a" | "mode_b";

export type BYOKProviderID = "otari" | "openai" | "openrouter" | "gemini" | "groq" | "ollama";

export interface Nutrition {
  calories: number;
  protein_g: number;
  carbs_g: number;
  fat_g: number;
}

export interface Dish {
  dish_id: string;
  name: string;
  category: string;
  price_usd: number;
  spice_level: number;
  description: string;
  ingredients: string[];
  allergens: string[];
  dietary_facets: string[];
  nutrition: Nutrition;
}

export interface Policy {
  doc_key: string;
  title: string;
  content: string;
}

export interface SimulatorPrompt {
  prompt_id: string;
  query: string;
  category: string;
  expected_facets: string[];
  expected_dish_ids: string[];
}

export interface MenuCorpus {
  corpus_version: number;
  restaurant: {
    name: string;
    tagline: string;
    address: string;
    phone: string;
    hours: Record<string, string>;
  };
  valid_dietary_facets: string[];
  dishes: Dish[];
  policies: Policy[];
  simulator_prompts: SimulatorPrompt[];
}

export interface AgentManifest {
  schema_version: string;
  site_name: string;
  site_description: string;
  networks: Array<{
    name: string;
    front_agent: string;
    description: string;
    hocon?: string;
    network_json: string;
  }>;
  actions: {
    module: string;
    agentTools: string[];
  };
  peer_policy: {
    mode: "closed" | "open";
    allowed_peers: string[];
  };
  sly_data_policy: {
    strip_credentials_on_peer_call: boolean;
    never_transmit_api_keys_to_backend: boolean;
    private_keys: string[];
  };
  inference: {
    default_mode: string;
    managed_gateway_url?: string;
    supported_byok_providers: string[];
    default_model: string;
  };
  corpus?: {
    static_url: string;
    version: number;
  };
}

export interface AgentNetwork {
  schema_version: string;
  metadata: {
    name: string;
    version: string;
    description: string;
    sample_queries: string[];
  };
  max_steps: number;
  llm_config: {
    model_name: string;
    temperature: number;
    max_tokens: number;
  };
  front_agent: string;
  agents: Record<
    string,
    {
      description: string;
      instructions: string;
      tools: string[];
    }
  >;
}

export interface DistinctIPProgress {
  current: number;
  threshold: number;
  promoted: boolean;
}

export interface InferResponse {
  request_id: string;
  replica_id: string;
  answer: string;
  cache_tier: CacheTier;
  provider: string;
  degraded: boolean;
  corpus_version: number;
  tokens_prompt: number;
  tokens_completion: number;
  tokens_saved: number;
  latency_ms: number;
  cluster_id?: string;
  dietary_facets: string[];
  dish_ids: string[];
  distinct_ip_progress: DistinctIPProgress;
  citations: string[];
}

export interface TelemetryEvent {
  ts: string;
  replica_id: string;
  type: string;
  cache_tier?: CacheTier;
  query_label?: string;
  latency_ms: number;
  tokens_saved: number;
  distinct_ip_current: number;
  distinct_ip_threshold: number;
  promoted: boolean;
  simulated: boolean;
}

export interface ReservationResponse {
  reservation_id: string;
  idempotency_key: string;
  verification_code: string;
  replayed: boolean;
  status: string;
  guest_name: string;
  phone_number: string;
  party_size: number;
  slot_ts: string;
  dietary_notes: string;
}

export interface SlotAvailability {
  slot_ts: string;
  capacity: number;
  booked_seats: number;
  available_seats: number;
  waitlist_count: number;
  is_full: boolean;
}

export interface WaitlistEntry {
  waitlist_id: string;
  verification_code: string;
  guest_name: string;
  phone_number: string;
  party_size: number;
  slot_ts: string;
  dietary_notes: string;
  status: "WAITING" | "NOTIFIED" | "CLAIMED" | "CANCELLED";
  position: number;
  notified_at?: string;
  created_at: string;
}

export interface SMSNotification {
  notification_id: string;
  phone_number: string;
  verification_code: string;
  kind:
    | "RESERVATION_CONFIRMED"
    | "RESERVATION_MODIFIED"
    | "RESERVATION_CANCELLED"
    | "WAITLIST_JOINED"
    | "WAITLIST_AVAILABLE"
    | "WAITLIST_CLAIMED";
  message: string;
  delivery_mode: "IN_APP_SIMULATED" | "TWILIO_SMS";
  created_at: string;
}

export interface SlotFullErrorPayload {
  error: "ErrSlotFull";
  slot_full: true;
  message: string;
  capacity: number;
  booked_seats: number;
  available_seats: number;
}

export interface ReservationMutationResponse {
  reservation: ReservationResponse;
  promoted_waitlist: WaitlistEntry[] | null;
  notifications: SMSNotification[] | null;
}

export interface JoinWaitlistResponse {
  waitlist_entry: WaitlistEntry;
  notification: SMSNotification;
}

export interface ClaimWaitlistResponse {
  reservation: ReservationResponse;
  notification: SMSNotification;
}

export interface LookupReservationsResponse {
  reservations: ReservationResponse[];
  waitlist: WaitlistEntry[];
  notifications: SMSNotification[];
}

export interface GatewayHealth {
  status: "warming" | "ready" | "offline";
  replicaId?: string;
  corpusVersion?: number;
  redis?: string;
  postgres?: string;
  l1Faqs?: number;
  l1Vectors?: number;
}

export interface BYOKConfig {
  provider: BYOKProviderID;
  model: string;
  apiKey: string;
  baseUrl?: string;
}

export interface PeerDiscovery {
  origin: string;
  manifest: AgentManifest;
  network: AgentNetwork;
  moduleUrl: string;
}

export interface PeerAllergenMatrix {
  verified: boolean;
  peer_agent: string;
  dish_id: string;
  name: string;
  safe: boolean;
  matched_allergens: string[];
  missing_facets: string[];
  jain_note: string | null;
  cross_contamination_warning: string;
  audited_at: string;
}

export interface PeerMacros {
  peer_agent: string;
  dish_id: string;
  name: string;
  servings: number;
  total_calories: number;
  protein_g: number;
  carbs_g: number;
  fat_g: number;
  macro_split_pct: {
    protein: number;
    carbs: number;
    fat: number;
  };
}

export interface PeerVerificationResult {
  origin: string;
  peerAgent: string;
  strippedKeys: string[];
  matrix: PeerAllergenMatrix;
  macros: PeerMacros;
}

export interface PeerConsentRequest {
  peerOrigin: string;
  peerAgentName: string;
  peerModuleUrl: string;
  sanitizedPayload: Record<string, unknown>;
  strippedKeys: string[];
  sourceQuery: string;
}

export interface AgentMessage {
  id: string;
  role: "user" | "assistant";
  content: string;
  timestamp: string;
  mode?: InferenceMode;
  agentTrace?: string[];
  cacheTier?: CacheTier;
  provider?: string;
  latencyMs?: number;
  tokensSaved?: number;
  replicaId?: string;
  citations?: string[];
  degraded?: boolean;
  distinctIpProgress?: DistinctIPProgress;
  peerResult?: PeerVerificationResult;
  suggestedPeerConsent?: PeerConsentRequest;
}
