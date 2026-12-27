import { useEffect, useState } from "react";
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

  useEffect(() => {
    if (!open) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, onClose]);

  if (!open || !manifest || !network) return null;

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-[#1F1915]/55 p-4 backdrop-blur-sm"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby="manifest-inspector-title"
        className="bistro-card flex max-h-[85vh] w-full max-w-2xl flex-col rounded-3xl p-6 shadow-2xl"
      >
        <div className="flex items-start justify-between gap-2">
          <div>
            <h3 id="manifest-inspector-title" className="font-serif-display flex items-center gap-2 text-xl font-semibold text-[#1F1915]">
              <FileJson className="h-5 w-5 text-[#B8431B]" />
              WWAW MVP Profile 0.3 Artifacts
            </h3>
            <p className="text-xs text-[#6B5D53]">
              Machine-readable manifest and portable browser agent graph powering MasalaMesh.
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-full p-2 text-[#6B5D53] hover:bg-[#EFE6D8] hover:text-[#1F1915]"
            aria-label="Close manifest inspector"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="mt-4 flex flex-wrap gap-2">
          <button
            type="button"
            onClick={() => setTab("manifest")}
            className={`rounded-full px-3.5 py-1.5 text-xs font-semibold transition ${
              tab === "manifest"
                ? "bg-[#1F1915] text-[#FAF6F0]"
                : "border border-[#DDD0BE] bg-[#FAF6F0] text-[#5A4D44]"
            }`}
          >
            /.well-known/agent-manifest.json
          </button>
          <button
            type="button"
            onClick={() => setTab("network")}
            className={`rounded-full px-3.5 py-1.5 text-xs font-semibold transition ${
              tab === "network"
                ? "bg-[#1F1915] text-[#FAF6F0]"
                : "border border-[#DDD0BE] bg-[#FAF6F0] text-[#5A4D44]"
            }`}
          >
            /agents/masala-mesh.network.json
          </button>
        </div>

        <pre className="mt-3 flex-1 overflow-auto rounded-xl border border-[#2B241E] bg-[#181310] p-4 text-[11px] text-[#F5EFE6]">
          {JSON.stringify(tab === "manifest" ? manifest : network, null, 2)}
        </pre>
      </div>
    </div>
  );
}
