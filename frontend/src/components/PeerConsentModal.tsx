import { useEffect } from "react";
import { ExternalLink, ShieldCheck, X } from "lucide-react";
import type { PeerConsentRequest } from "../runtime/types";
import { formatFacetLabel } from "./tier-badges";

interface PeerConsentModalProps {
  request: PeerConsentRequest | null;
  busy: boolean;
  error: string | null;
  avoidAllergens: string[];
  requireFacets: string[];
  onConstraintsChange: (avoid: string[], require: string[]) => void;
  onApprove: () => void;
  onCancel: () => void;
}

const ALLERGEN_OPTIONS = ["nuts", "dairy", "gluten"];
const REQUIRE_OPTIONS = ["jain_available", "vegan", "gluten_free", "vegetarian"];

export function PeerConsentModal({
  request,
  busy,
  error,
  avoidAllergens,
  requireFacets,
  onConstraintsChange,
  onApprove,
  onCancel,
}: PeerConsentModalProps) {
  useEffect(() => {
    if (!request) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !busy) {
        onCancel();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [request, busy, onCancel]);

  if (!request) return null;

  const toggleAllergen = (a: string) => {
    const next = avoidAllergens.includes(a)
      ? avoidAllergens.filter((x) => x !== a)
      : [...avoidAllergens, a];
    onConstraintsChange(next, requireFacets);
  };

  const toggleFacet = (f: string) => {
    const next = requireFacets.includes(f)
      ? requireFacets.filter((x) => x !== f)
      : [...requireFacets, f];
    onConstraintsChange(avoidAllergens, next);
  };

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-[#1F1915]/55 p-4 backdrop-blur-sm"
      onClick={(e) => {
        if (e.target === e.currentTarget && !busy) onCancel();
      }}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby="peer-consent-title"
        className="bistro-card max-h-[90vh] w-full max-w-lg overflow-y-auto rounded-3xl p-6 shadow-2xl"
      >
        <div className="flex items-start justify-between gap-2">
          <div>
            <span className="inline-flex items-center gap-1 rounded-full border border-[#B8D8C6] bg-[#E7F3EC] px-2.5 py-0.5 text-[10px] font-semibold uppercase tracking-wider text-[#1F563A]">
              <ShieldCheck className="h-3 w-3" />
              WWAW Explicit Origin Consent
            </span>
            <h3 id="peer-consent-title" className="font-serif-display mt-2 text-xl font-semibold text-[#1F1915]">
              Verify with NutriVerify Peer Agent?
            </h3>
            <p className="mt-1 text-xs text-[#6B5D53]">
              We'll send only this dish's ingredients and dietary constraints to our independent verifier. Personal credentials are always stripped first.
            </p>
          </div>
          <button
            type="button"
            disabled={busy}
            onClick={onCancel}
            className="rounded-full p-2 text-[#6B5D53] hover:bg-[#EFE6D8] hover:text-[#1F1915] disabled:opacity-40"
            aria-label="Close modal"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="mt-4 space-y-2 text-xs">
          <div className="flex items-center justify-between rounded-xl border border-[#EAE0D2] bg-[#FAF6F0] px-3.5 py-2">
            <span className="text-[#6B5D53]">Destination Origin</span>
            <a
              href={request.peerOrigin}
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1 font-mono font-medium text-[#2A6B4A] hover:underline"
            >
              {request.peerOrigin}
              <ExternalLink className="h-3 w-3" />
            </a>
          </div>
          <div className="flex items-center justify-between rounded-xl border border-[#EAE0D2] bg-[#FAF6F0] px-3.5 py-2">
            <span className="text-[#6B5D53]">sly_data Firewall</span>
            <span className="font-mono font-medium text-[#2A6B4A]">
              {request.strippedKeys.length} secret field(s) stripped
            </span>
          </div>
          {request.strippedKeys.length > 0 && (
            <p className="px-1 text-[11px] text-[#6B5D53]">
              Removed before cross-origin dispatch:{" "}
              <code className="text-[#8E2F10]">{request.strippedKeys.join(", ")}</code>
            </p>
          )}
        </div>

        {/* Interactive Constraint Toggles */}
        <div className="mt-4 space-y-2.5 rounded-2xl border border-[#EAE0D2] bg-[#FAF6F0]/70 p-3.5 text-xs">
          <div>
            <span className="text-[10px] font-semibold uppercase tracking-wider text-[#6B5D53]">
              Avoid allergens
            </span>
            <div className="mt-1.5 flex flex-wrap gap-1.5">
              {ALLERGEN_OPTIONS.map((a) => {
                const active = avoidAllergens.includes(a);
                return (
                  <button
                    key={a}
                    type="button"
                    disabled={busy}
                    onClick={() => toggleAllergen(a)}
                    className={`rounded-full border px-3 py-1 text-[11px] font-medium transition ${
                      active
                        ? "border-[#C94A29] bg-[#FBECE8] text-[#8E2F10]"
                        : "border-[#DDD0BE] bg-[#FFFDF9] text-[#5A4D44] hover:border-[#B8431B]/50"
                    }`}
                  >
                    {active ? "× " : ""}
                    {a[0].toUpperCase() + a.slice(1)}
                  </button>
                );
              })}
            </div>
          </div>
          <div>
            <span className="text-[10px] font-semibold uppercase tracking-wider text-[#6B5D53]">
              Require dietary
            </span>
            <div className="mt-1.5 flex flex-wrap gap-1.5">
              {REQUIRE_OPTIONS.map((f) => {
                const active = requireFacets.includes(f);
                return (
                  <button
                    key={f}
                    type="button"
                    disabled={busy}
                    onClick={() => toggleFacet(f)}
                    className={`rounded-full border px-3 py-1 text-[11px] font-medium transition ${
                      active
                        ? "border-[#2A6B4A] bg-[#E7F3EC] text-[#1F563A]"
                        : "border-[#DDD0BE] bg-[#FFFDF9] text-[#5A4D44] hover:border-[#2A6B4A]/50"
                    }`}
                  >
                    {active ? "✓ " : ""}
                    {formatFacetLabel(f)}
                  </button>
                );
              })}
            </div>
          </div>
        </div>

        <div className="mt-4">
          <div className="mb-1 text-[11px] font-semibold text-[#5A4D44]">
            Outgoing Sanitized Payload Preview
          </div>
          <pre className="max-h-44 overflow-auto rounded-xl border border-[#2B241E] bg-[#181310] p-3 text-[11px] text-[#E7F3EC]">
            {JSON.stringify(request.sanitizedPayload, null, 2)}
          </pre>
        </div>

        {error && (
          <div className="mt-3 rounded-xl border border-[#EBC0B5] bg-[#FBECE8] px-3.5 py-2 text-xs text-[#8E2F10]">
            {error}
          </div>
        )}

        <div className="mt-5 flex justify-end gap-2">
          <button
            type="button"
            disabled={busy}
            onClick={onCancel}
            className="rounded-full border border-[#DDD0BE] bg-[#FFFDF9] px-4 py-2 text-xs font-semibold text-[#4E4239] hover:bg-[#FAF6F0] disabled:opacity-50"
          >
            Cancel
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={onApprove}
            className="rounded-full bg-[#2A6B4A] px-5 py-2 text-xs font-semibold text-white transition hover:bg-[#1F563A] disabled:opacity-50"
          >
            {busy ? "Calling Peer Agent…" : "Approve Check"}
          </button>
        </div>
      </div>
    </div>
  );
}
