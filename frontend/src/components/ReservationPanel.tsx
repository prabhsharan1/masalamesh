import { useState } from "react";
import { CalendarCheck, CheckCircle2, RefreshCw, Repeat } from "lucide-react";
import { create_reservation } from "../runtime/site-actions";
import type { ReservationResponse } from "../runtime/types";

interface ReservationPanelProps {
  apiBase: string;
}

function makeKey(): string {
  return `idem_${crypto.randomUUID().slice(0, 12)}`;
}

export function ReservationPanel({ apiBase }: ReservationPanelProps) {
  const [guestName, setGuestName] = useState("Aarav Patel");
  const [partySize, setPartySize] = useState(4);
  const [slotTS, setSlotTS] = useState("2027-01-10T19:00");
  const [dietaryNotes, setDietaryNotes] = useState("1 guest nut-free Jain");
  const [idempotencyKey, setIdempotencyKey] = useState<string>(makeKey);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [result, setResult] = useState<{ status: number; data: ReservationResponse } | null>(null);

  const submit = async (overrideKey?: string) => {
    const keyToUse = overrideKey || idempotencyKey;
    setSubmitting(true);
    setError(null);
    try {
      const normalized = slotTS.endsWith("Z") ? slotTS : `${slotTS}Z`;
      const parsed = new Date(normalized);
      if (Number.isNaN(parsed.getTime())) {
        throw new Error("Please select a valid date and time slot.");
      }
      const res = await create_reservation(apiBase, keyToUse, {
        guest_name: guestName,
        party_size: partySize,
        slot_ts: parsed.toISOString(),
        dietary_notes: dietaryNotes,
      });
      setResult(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <section className="glass-panel rounded-2xl p-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="flex items-center gap-2 text-base font-semibold text-amber-50">
            <CalendarCheck className="h-4 w-4 text-amber-400" />
            Idempotent Table Reservations
          </h2>
          <p className="text-xs text-stone-400">
            Protected by PostgreSQL <code className="text-amber-300">UNIQUE(idempotency_key)</code> — double-clicks replay the exact same booking.
          </p>
        </div>
      </div>

      <div className="mt-4 grid gap-3 sm:grid-cols-2">
        <label className="text-xs text-stone-300">
          Guest Name
          <input
            type="text"
            value={guestName}
            onChange={(e) => setGuestName(e.target.value)}
            className="mt-1 w-full rounded-xl border border-stone-700 bg-stone-950/70 px-3 py-2 text-sm text-stone-100 focus:border-amber-500 focus:outline-none"
          />
        </label>
        <label className="text-xs text-stone-300">
          Party Size (1–20)
          <input
            type="number"
            min={1}
            max={20}
            value={partySize}
            onChange={(e) => setPartySize(Number(e.target.value))}
            className="mt-1 w-full rounded-xl border border-stone-700 bg-stone-950/70 px-3 py-2 text-sm text-stone-100 focus:border-amber-500 focus:outline-none"
          />
        </label>
        <label className="text-xs text-stone-300">
          Time Slot (UTC)
          <input
            type="datetime-local"
            value={slotTS}
            onChange={(e) => setSlotTS(e.target.value)}
            className="mt-1 w-full rounded-xl border border-stone-700 bg-stone-950/70 px-3 py-2 text-sm text-stone-100 focus:border-amber-500 focus:outline-none"
          />
        </label>
        <label className="text-xs text-stone-300">
          Dietary Notes
          <input
            type="text"
            value={dietaryNotes}
            onChange={(e) => setDietaryNotes(e.target.value)}
            className="mt-1 w-full rounded-xl border border-stone-700 bg-stone-950/70 px-3 py-2 text-sm text-stone-100 focus:border-amber-500 focus:outline-none"
          />
        </label>
      </div>

      <div className="mt-3 flex flex-wrap items-center gap-2 rounded-xl border border-stone-800 bg-stone-950/60 px-3 py-2 text-xs">
        <span className="text-stone-400">Idempotency-Key:</span>
        <code className="font-mono text-amber-300">{idempotencyKey}</code>
        <button
          type="button"
          onClick={() => {
            setIdempotencyKey(makeKey());
            setResult(null);
          }}
          className="ml-auto inline-flex items-center gap-1 rounded-lg border border-stone-700 px-2 py-1 text-[11px] text-stone-300 hover:border-amber-500/40"
        >
          <RefreshCw className="h-3 w-3" />
          New Key
        </button>
      </div>

      <div className="mt-4 flex flex-wrap gap-2">
        <button
          type="button"
          disabled={submitting}
          onClick={() => void submit()}
          className="inline-flex items-center gap-1.5 rounded-xl bg-amber-500 px-4 py-2 text-xs font-bold text-stone-950 transition hover:bg-amber-400 disabled:opacity-50"
        >
          {submitting ? "Booking..." : "Book Table"}
        </button>
        {result && (
          <button
            type="button"
            disabled={submitting}
            onClick={() => void submit(result.data.idempotency_key)}
            className="inline-flex items-center gap-1.5 rounded-xl border border-cyan-500/35 bg-cyan-500/10 px-3 py-2 text-xs font-semibold text-cyan-200 transition hover:bg-cyan-500/20"
          >
            <Repeat className="h-3.5 w-3.5" />
            Replay Same Key
          </button>
        )}
      </div>

      {error && (
        <div className="mt-3 rounded-xl border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
          {error}
        </div>
      )}

      {result && (
        <div className="mt-3 rounded-xl border border-emerald-500/30 bg-emerald-500/10 p-3 text-xs text-emerald-100">
          <div className="flex flex-wrap items-center gap-2 font-semibold">
            <CheckCircle2 className="h-4 w-4 text-emerald-400" />
            <span>
              HTTP {result.status} — {result.data.replayed ? "IDEMPOTENT REPLAY (No Duplicate Created)" : "CONFIRMED (Created)"}
            </span>
          </div>
          <div className="mt-1 font-mono text-[11px] text-emerald-200/90">
            ID: {result.data.reservation_id} · {result.data.guest_name} ({result.data.party_size} guests)
          </div>
        </div>
      )}
    </section>
  );
}
