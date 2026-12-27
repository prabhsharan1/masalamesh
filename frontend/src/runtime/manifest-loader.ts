import type { AgentManifest, AgentNetwork, MenuCorpus, PeerDiscovery } from "./types";

export interface FlagshipBundle {
  manifest: AgentManifest;
  network: AgentNetwork;
  corpus: MenuCorpus;
}

export async function loadFlagshipBundle(): Promise<FlagshipBundle> {
  const [manifestRes, networkRes, corpusRes] = await Promise.all([
    fetch("/.well-known/agent-manifest.json"),
    fetch("/agents/masala-mesh.network.json"),
    fetch("/data/menu-corpus.json"),
  ]);

  if (!manifestRes.ok) {
    throw new Error(`Failed to load agent-manifest.json (${manifestRes.status})`);
  }
  if (!networkRes.ok) {
    throw new Error(`Failed to load masala-mesh.network.json (${networkRes.status})`);
  }
  if (!corpusRes.ok) {
    throw new Error(`Failed to load menu-corpus.json (${corpusRes.status})`);
  }

  const [manifest, network, corpus] = (await Promise.all([
    manifestRes.json(),
    networkRes.json(),
    corpusRes.json(),
  ])) as [AgentManifest, AgentNetwork, MenuCorpus];

  return { manifest, network, corpus };
}

const BARE_HOST_RE = /^[a-z0-9.-]+(:\d+)?$/i;
const BARE_HOST_URL_RE = /^[a-z0-9.-]+(:\d+)?(\/.*)?$/i;

/**
 * Normalizes API base URLs (including bare hostnames injected by Render's
 * fromService property: host) while preserving empty strings and relative paths.
 */
export function normalizeBaseUrl(raw: string | undefined): string {
  const cleaned = (raw || "").trim().replace(/\/+$/, "");
  if (!cleaned) return "";
  if (cleaned.startsWith("/")) return cleaned;
  if (/^https?:\/\//i.test(cleaned)) return cleaned;
  if (BARE_HOST_URL_RE.test(cleaned)) {
    return `https://${cleaned}`;
  }
  return cleaned;
}

function normalizeOrigin(raw: string): string {
  let cleaned = raw.trim().replace(/\/+$/, "");
  if (BARE_HOST_RE.test(cleaned)) {
    cleaned = `https://${cleaned}`;
  }
  try {
    return new URL(cleaned).origin;
  } catch {
    return cleaned;
  }
}

/**
 * Strictly enforces peer_policy ("closed" vs "open") before any cross-origin
 * discovery fetch or dynamic module import.
 */
export function isPeerAllowed(peerOrigin: string, manifest: AgentManifest): boolean {
  const normalized = normalizeOrigin(peerOrigin);
  if (!normalized || !/^https?:\/\//.test(normalized)) {
    return false;
  }
  const policy = manifest.peer_policy;
  if (!policy) return false;
  if (policy.mode === "open") {
    return policy.allowed_peers.includes("*") || policy.allowed_peers.some((p) => normalizeOrigin(p) === normalized);
  }
  return policy.allowed_peers.some((allowed) => normalizeOrigin(allowed) === normalized);
}

/**
 * Resolves the active peer origin (env override or local/prod default from manifest).
 */
export function defaultPeerOrigin(manifest: AgentManifest): string {
  const envOrigin = (import.meta.env.VITE_PEER_AGENT_URL as string | undefined)?.trim();
  if (envOrigin && isPeerAllowed(envOrigin, manifest)) {
    return normalizeOrigin(envOrigin);
  }
  if (typeof window !== "undefined") {
    const isLocal = window.location.hostname === "localhost" || window.location.hostname === "127.0.0.1";
    if (isLocal) {
      const localPeer = manifest.peer_policy.allowed_peers.find((p) => p.includes("localhost"));
      if (localPeer) return normalizeOrigin(localPeer);
    }
  }
  return normalizeOrigin(manifest.peer_policy.allowed_peers[0] || "http://localhost:4174");
}

/**
 * Discovers an independent WWAW MVP 0.3 peer agent over HTTPS/CORS after
 * verifying the origin against peer_policy.
 */
export async function discoverPeer(
  peerOrigin: string,
  manifest: AgentManifest
): Promise<PeerDiscovery> {
  const origin = normalizeOrigin(peerOrigin);
  if (!isPeerAllowed(origin, manifest)) {
    throw new Error(`Peer origin "${origin}" is blocked by closed peer_policy.`);
  }

  const manifestRes = await fetch(`${origin}/.well-known/agent-manifest.json`, {
    mode: "cors",
  });
  if (!manifestRes.ok) {
    throw new Error(`Peer manifest fetch failed (${manifestRes.status}) from ${origin}`);
  }
  const peerManifest = (await manifestRes.json()) as AgentManifest;
  const networkPath = peerManifest.networks?.[0]?.network_json || "/agents/nutrition-verifier.network.json";
  const networkUrl = resolveSameOrigin(networkPath, origin, "network_json");

  const networkRes = await fetch(networkUrl, { mode: "cors" });
  if (!networkRes.ok) {
    throw new Error(`Peer network fetch failed (${networkRes.status}) from ${networkUrl}`);
  }
  const peerNetwork = (await networkRes.json()) as AgentNetwork;
  const modulePath = peerManifest.actions?.module || "/src/verifier-actions.js";
  // The allowlist vouches for the peer ORIGIN, not for whatever URL its manifest names.
  // Refuse any module/network URL that resolves outside that origin before fetch/import().
  const moduleUrl = resolveSameOrigin(modulePath, origin, "actions.module");

  return {
    origin,
    manifest: peerManifest,
    network: peerNetwork,
    moduleUrl,
  };
}

/**
 * Resolves a manifest-supplied path against the vetted peer origin and rejects
 * absolute/protocol-relative URLs that point anywhere else.
 */
export function resolveSameOrigin(pathOrUrl: string, origin: string, field: string): string {
  let resolved: URL;
  try {
    resolved = new URL(pathOrUrl, `${origin}/`);
  } catch {
    throw new Error(`Peer manifest ${field} "${pathOrUrl}" is not a valid URL.`);
  }
  if (resolved.origin !== origin) {
    throw new Error(
      `Peer manifest ${field} resolves to ${resolved.origin}, outside the approved peer origin ${origin}; refusing to load.`
    );
  }
  return resolved.href;
}
