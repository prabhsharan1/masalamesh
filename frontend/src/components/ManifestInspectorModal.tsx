import { useState } from "react";
import { FileJson, X } from "lucide-react";
import type { AgentManifest, AgentNetwork } from "../runtime/types";

interface ManifestInspectorModalProps {
  open: boolean;
  manifest: AgentManifest | null;
  network: AgentNetwork | null;
  onClose: () => void;
}

export function ManifestInspectorModal({
  open,
  manifest,
  network,
  onClose,
}: ManifestInspectorModalProps) {
  const [tab, setTab] = useState<"manifest" | "network">("manifest");
  if (!open || !manifest || !network) return null;

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm">
      <div className="glass-panel flex max-h-[85vh] w-full max-w-2xl flex-col rounded-2xl border border-amber-500/25 p-5 shadow-2xl">
        <div className="flex items-start justify-between gap-2">
          <div>
            <h3 className="flex items-center gap-2 text-base font-bold text-amber-50">
              <FileJson className="h-4 w-4 text-amber-400" />
              WWAW MVP Profile 0.3 Artifacts
            </h3>
            <p className="text-xs text-stone-400">
              Published machine-readable manifest & data-only browser agent graph.
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg p-1 text-stone-400 hover:bg-stone-800 hover:text-stone-100"
            aria-label="Close manifest inspector"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="mt-3 flex gap-2">
          <button
            type="button"
            onClick={() => setTab("manifest")}
            className={`rounded-lg px-3 py-1.5 text-xs font-semibold ${
              tab === "manifest"
                ? "bg-amber-500 text-stone-950"
                : "border border-stone-700 bg-stone-900 text-stone-300"
            }`}
          >
            /.well-known/agent-manifest.json
          </button>
          <button
            type="button"
            onClick={() => setTab("network")}
            className={`rounded-lg px-3 py-1.5 text-xs font-semibold ${
              tab === "network"
                ? "bg-amber-500 text-stone-950"
                : "border border-stone-700 bg-stone-900 text-stone-300"
            }`}
          >
            /agents/masala-mesh.network.json
          </button>
        </div>

        <pre className="mt-3 flex-1 overflow-auto rounded-xl border border-stone-800 bg-stone-950 p-3 text-[11px] text-amber-100/90">
          {JSON.stringify(tab === "manifest" ? manifest : network, null, 2)}
        </pre>
      </div>
    </div>
  );
}
