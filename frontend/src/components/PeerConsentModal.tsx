import { ExternalLink, ShieldCheck, X } from "lucide-react";
import type { PeerConsentRequest } from "../runtime/types";

interface PeerConsentModalProps {
  request: PeerConsentRequest | null;
  busy: boolean;
  error: string | null;
  onApprove: () => void;
  onCancel: () => void;
}

export function PeerConsentModal({
  request,
  busy,
  error,
  onApprove,
  onCancel,
}: PeerConsentModalProps) {
  if (!request) return null;

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm">
      <div className="glass-panel w-full max-w-lg rounded-2xl border border-emerald-500/30 p-5 shadow-2xl">
        <div className="flex items-start justify-between gap-2">
          <div>
            <span className="inline-flex items-center gap-1 rounded-full border border-emerald-500/35 bg-emerald-500/10 px-2.5 py-0.5 text-[10px] font-semibold uppercase tracking-wider text-emerald-300">
              <ShieldCheck className="h-3 w-3" />
              WWAW Explicit Origin Consent
            </span>
            <h3 className="mt-2 text-base font-bold text-amber-50">
              Delegate to Peer Nutrition Verifier?
            </h3>
          </div>
          <button
            type="button"
            onClick={onCancel}
            className="rounded-lg p-1 text-stone-400 hover:bg-stone-800 hover:text-stone-100"
            aria-label="Close modal"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="mt-3 space-y-2 text-xs text-stone-300">
          <div className="flex items-center justify-between rounded-xl border border-stone-800 bg-stone-950/70 px-3 py-2">
            <span className="text-stone-400">Destination Origin</span>
            <a
              href={request.peerOrigin}
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1 font-mono text-emerald-300 hover:underline"
            >
              {request.peerOrigin}
              <ExternalLink className="h-3 w-3" />
            </a>
          </div>
          <div className="flex items-center justify-between rounded-xl border border-stone-800 bg-stone-950/70 px-3 py-2">
            <span className="text-stone-400">sly_data Firewall</span>
            <span className="font-mono text-emerald-300">
              {request.strippedKeys.length} secret field(s) stripped
            </span>
          </div>
          {request.strippedKeys.length > 0 && (
            <p className="text-[11px] text-stone-400">
              Removed before cross-origin dispatch:{" "}
              <code className="text-amber-300">{request.strippedKeys.join(", ")}</code>
            </p>
          )}
        </div>

        <div className="mt-3">
          <div className="mb-1 text-[11px] font-medium text-stone-400">
            Outgoing Sanitized Payload Preview
          </div>
          <pre className="max-h-52 overflow-auto rounded-xl border border-stone-800 bg-stone-950 p-3 text-[11px] text-emerald-100/90">
            {JSON.stringify(request.sanitizedPayload, null, 2)}
          </pre>
        </div>

        {error && (
          <div className="mt-3 rounded-xl border border-rose-500/35 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
            {error}
          </div>
        )}

        <div className="mt-4 flex justify-end gap-2">
          <button
            type="button"
            onClick={onCancel}
            className="rounded-xl border border-stone-700 bg-stone-900 px-4 py-2 text-xs font-medium text-stone-200 hover:bg-stone-800"
          >
            Cancel
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={onApprove}
            className="rounded-xl bg-emerald-500 px-4 py-2 text-xs font-bold text-stone-950 transition hover:bg-emerald-400 disabled:opacity-50"
          >
            {busy ? "Calling Peer Agent…" : "Approve Cross-Site Call"}
          </button>
        </div>
      </div>
    </div>
  );
}
