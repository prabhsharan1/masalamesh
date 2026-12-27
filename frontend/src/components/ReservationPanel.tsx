import { useEffect, useState } from "react";
import { CalendarCheck, CheckCircle2, RefreshCw, Repeat } from "lucide-react";
import {
  formatLocalDateStr,
  formatTime12h,
  getDefaultReservationSlot,
  getOperatingHoursForDate,
  toLocalRFC3339,
  validateReservationTime,
} from "../runtime/hours";
import { create_reservation } from "../runtime/site-actions";
import type { ReservationResponse } from "../runtime/types";

interface ReservationPanelProps {
  apiBase: string;
  engineMode: boolean;
}

const TIME_SLOTS = [
  { label: "5:30 PM", value: "17:30" },
  { label: "6:15 PM", value: "18:15" },
  { label: "7:00 PM", value: "19:00" },
  { label: "7:45 PM", value: "19:45" },
  { label: "8:30 PM", value: "20:30" },
];

const QUICK_PARTIES = [2, 4, 6, 8];

function makeKey(): string {
  return `idem_${crypto.randomUUID().slice(0, 12)}`;
}

export function ReservationPanel({ apiBase, engineMode }: ReservationPanelProps) {
  const [initialSlot] = useState(() =>
    getDefaultReservationSlot(TIME_SLOTS.map((s) => s.value))
  );
  const [guestName, setGuestName] = useState("Aarav Patel");
  const [partySize, setPartySize] = useState(4);
  const [partySizeInput, setPartySizeInput] = useState("4");
  const [dateStr, setDateStr] = useState(initialSlot.dateStr);
  const [slotTime, setSlotTime] = useState(initialSlot.slotTime);
  const [dietaryNotes, setDietaryNotes] = useState("1 guest nut-free Jain");
  const [idempotencyKey, setIdempotencyKey] = useState<string>(makeKey);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [nowTick, setNowTick] = useState(() => new Date());
  const [result, setResult] = useState<{
    status: number;
    data: ReservationResponse;
    bookedSlotLabel: string;
  } | null>(null);

  // Keep preset availability live if tab stays open across a minute boundary.
  useEffect(() => {
    const id = window.setInterval(() => setNowTick(new Date()), 30_000);
    return () => window.clearInterval(id);
  }, []);

  const now = nowTick;
  const todayStr = formatLocalDateStr(now);
  const hoursWindow = getOperatingHoursForDate(dateStr);
  const timeCheck = validateReservationTime(dateStr, slotTime, now);
  const isPresetTime = TIME_SLOTS.some((s) => s.value === slotTime);

  const markFormEdited = () => {
    setError(null);
    if (result) {
      setResult(null);
      setIdempotencyKey(makeKey());
    }
  };

  const commitPartySize = (raw: string) => {
    const parsed = Math.floor(Number(raw));
    const clamped = Number.isFinite(parsed) && parsed >= 1 ? Math.min(20, parsed) : 1;
    setPartySize(clamped);
    setPartySizeInput(String(clamped));
    return clamped;
  };

  const submit = async (overrideKey?: string) => {
    const isReplay = Boolean(overrideKey);
    const keyToUse = overrideKey || idempotencyKey;
    const trimmedName = guestName.trim();
    if (!trimmedName) {
      setError("Please enter a guest name for your reservation.");
      return;
    }
    const finalPartySize = isReplay ? result?.data.party_size ?? partySize : commitPartySize(partySizeInput);
    const check = validateReservationTime(dateStr, slotTime, new Date());
    if (!isReplay && !check.valid) {
      setError(check.error || "Please choose an upcoming time within restaurant hours.");
      return;
    }
    const slotTs = isReplay && result ? result.data.slot_ts : toLocalRFC3339(dateStr, slotTime);
    if (!slotTs) {
      setError("Please select a valid date and time slot.");
      return;
    }
    const bookedLabel =
      isReplay && result ? result.bookedSlotLabel : `${dateStr} · ${formatTime12h(slotTime)}`;

    setSubmitting(true);
    setError(null);
    try {
      const res = await create_reservation(apiBase, keyToUse, {
        guest_name: trimmedName,
        party_size: finalPartySize,
        slot_ts: slotTs,
        dietary_notes: dietaryNotes,
      });
      setResult({ ...res, bookedSlotLabel: bookedLabel });
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <section id="reserve" className="scroll-mt-24">
      <div className="bistro-card overflow-hidden rounded-3xl">
        <div className="grid lg:grid-cols-[340px_minmax(0,1fr)]">
          {/* Warm Editorial Left Column */}
          <div className="flex flex-col justify-between bg-[#1F1915] p-7 text-[#FAF6F0] sm:p-8">
            <div>
              <p className="text-[11px] font-semibold uppercase tracking-[0.22em] text-[#E6A15C]">
                Reservations
              </p>
              <h2 className="font-serif-display mt-2 text-3xl font-semibold leading-tight">
                Reserve Your Table
              </h2>
              <p className="mt-3 text-sm leading-relaxed text-[#D8CEC2]">
                Join us for oak-charred tandoor plates and slow-simmered regional curries. Parties up to 20 welcome online; dedicated Jain and nut-free pans prepared on request.
              </p>
            </div>
            <div className="mt-8 space-y-2 border-t border-white/10 pt-5 text-xs text-[#C7BBAE]">
              <p>Mon–Thu · 11:30 AM – 10:00 PM</p>
              <p>Fri–Sat · 11:30 AM – 11:00 PM</p>
              <p>Sunday · 12:00 PM – 9:30 PM</p>
              <p className="pt-1 text-[#E6A15C]">15-minute grace period on all bookings.</p>
            </div>
          </div>

          {/* Resy-Style Form Right Column */}
          <div className="p-6 sm:p-8">
            <div className="grid gap-4 sm:grid-cols-2">
              <label className="text-xs font-semibold text-[#5A4D44]">
                Guest Name
                <input
                  type="text"
                  value={guestName}
                  onChange={(e) => {
                    setGuestName(e.target.value);
                    markFormEdited();
                  }}
                  className="mt-1.5 w-full rounded-xl border border-[#DDD0BE] bg-[#FAF6F0]/60 px-3.5 py-2.5 text-sm font-normal text-[#1F1915] focus:border-[#B8431B] focus:bg-[#FFFDF9] focus:outline-none"
                />
              </label>

              <label className="text-xs font-semibold text-[#5A4D44]">
                Date
                <input
                  type="date"
                  min={todayStr}
                  value={dateStr}
                  onChange={(e) => {
                    setDateStr(e.target.value);
                    markFormEdited();
                  }}
                  className="mt-1.5 w-full rounded-xl border border-[#DDD0BE] bg-[#FAF6F0]/60 px-3.5 py-2.5 text-sm font-normal text-[#1F1915] focus:border-[#B8431B] focus:bg-[#FFFDF9] focus:outline-none"
                />
              </label>
            </div>

            <div className="mt-4">
              <div className="text-xs font-semibold text-[#5A4D44]">Party Size</div>
              <div className="mt-2 flex flex-wrap items-center gap-2">
                {QUICK_PARTIES.map((size) => (
                  <button
                    key={size}
                    type="button"
                    onClick={() => {
                      setPartySize(size);
                      setPartySizeInput(String(size));
                      markFormEdited();
                    }}
                    className={`rounded-full border px-4 py-2 text-xs font-semibold transition ${
                      partySize === size
                        ? "border-[#1F1915] bg-[#1F1915] text-[#FAF6F0]"
                        : "border-[#DDD0BE] bg-[#FFFDF9] text-[#5A4D44] hover:border-[#B8431B]"
                    }`}
                  >
                    {size} guests
                  </button>
                ))}
                <input
                  type="number"
                  min={1}
                  max={20}
                  value={partySizeInput}
                  onChange={(e) => {
                    setPartySizeInput(e.target.value);
                    const n = Math.floor(Number(e.target.value));
                    if (Number.isFinite(n) && n >= 1 && n <= 20) {
                      setPartySize(n);
                    }
                    markFormEdited();
                  }}
                  onBlur={() => commitPartySize(partySizeInput)}
                  aria-label="Custom party size"
                  className="w-20 rounded-full border border-[#DDD0BE] bg-[#FAF6F0]/60 px-3 py-2 text-center text-xs tabular-nums text-[#1F1915] focus:border-[#B8431B] focus:outline-none"
                />
              </div>
            </div>

            <div className="mt-4">
              <div className="flex flex-wrap items-baseline justify-between gap-2">
                <div className="text-xs font-semibold text-[#5A4D44]">Select Seating Time</div>
                {hoursWindow && (
                  <span className="text-[11px] text-[#6B5D53]">
                    {hoursWindow.dayGroupLabel} hours: {hoursWindow.hoursLabel}
                  </span>
                )}
              </div>
              <div className="mt-2 flex flex-wrap items-center gap-2">
                {TIME_SLOTS.map((slot) => {
                  const presetCheck = validateReservationTime(dateStr, slot.value, now);
                  const disabled = !presetCheck.valid;
                  return (
                    <button
                      key={slot.value}
                      type="button"
                      disabled={disabled}
                      title={disabled ? presetCheck.error : undefined}
                      onClick={() => {
                        setSlotTime(slot.value);
                        markFormEdited();
                      }}
                      className={`rounded-xl border px-3.5 py-2 text-xs font-semibold transition ${
                        disabled
                          ? "cursor-not-allowed border-[#E5DACE] bg-[#F3ECE2] text-[#A49485] line-through opacity-45"
                          : slotTime === slot.value
                            ? "border-[#B8431B] bg-[#B8431B] text-[#FFFDF9]"
                            : "border-[#DDD0BE] bg-[#FFFDF9] text-[#1F1915] hover:border-[#B8431B]/60"
                      }`}
                    >
                      {slot.label}
                    </button>
                  );
                })}
                <label className="inline-flex items-center gap-1.5 rounded-xl border border-transparent text-[11px] font-medium text-[#6B5D53]">
                  <span className="sr-only">Custom seating time</span>
                  <input
                    type="time"
                    value={slotTime}
                    onChange={(e) => {
                      setSlotTime(e.target.value);
                      markFormEdited();
                    }}
                    aria-label="Custom seating time"
                    aria-invalid={!timeCheck.valid}
                    className={`rounded-xl border px-3 py-1.5 text-xs font-semibold focus:outline-none ${
                      !timeCheck.valid
                        ? "border-[#C94A29] bg-[#FBECE8] text-[#8E2F10] focus:border-[#C94A29]"
                        : !isPresetTime
                          ? "border-[#B8431B] bg-[#FDF3EE] text-[#9C3715] focus:border-[#B8431B]"
                          : "border-[#DDD0BE] bg-[#FAF6F0]/60 text-[#1F1915] focus:border-[#B8431B] focus:bg-[#FFFDF9]"
                    }`}
                  />
                </label>
              </div>
              {!timeCheck.valid && timeCheck.error && (
                <p role="alert" className="mt-2 text-xs font-medium text-[#C94A29]">
                  {timeCheck.error}
                </p>
              )}
            </div>

            <label className="mt-4 block text-xs font-semibold text-[#5A4D44]">
              Dietary Notes or Occasion
              <input
                type="text"
                value={dietaryNotes}
                onChange={(e) => {
                  setDietaryNotes(e.target.value);
                  markFormEdited();
                }}
                placeholder="Allergies, Jain prep, birthday table…"
                className="mt-1.5 w-full rounded-xl border border-[#DDD0BE] bg-[#FAF6F0]/60 px-3.5 py-2.5 text-sm font-normal text-[#1F1915] placeholder:text-[#9A8C80] focus:border-[#B8431B] focus:bg-[#FFFDF9] focus:outline-none"
              />
            </label>

            {/* Judge / Engine X-Ray Strip: Idempotency Key Controls */}
            {engineMode && (
              <div className="mt-4 flex flex-wrap items-center gap-2 rounded-xl border border-[#E0D5C5] bg-[#FAF6F0] px-3 py-2 text-xs">
                <span className="font-medium text-[#6B5D53]">Idempotency-Key:</span>
                <code className="font-mono text-[#8E2F10]">{idempotencyKey}</code>
                <button
                  type="button"
                  onClick={() => {
                    setIdempotencyKey(makeKey());
                    setResult(null);
                  }}
                  className="ml-auto inline-flex items-center gap-1 rounded-lg border border-[#D4C5B2] bg-[#FFFDF9] px-2.5 py-1 text-[11px] font-medium text-[#4E4239] hover:border-[#B8431B]"
                >
                  <RefreshCw className="h-3 w-3" />
                  New Key
                </button>
              </div>
            )}

            <div className="mt-5 flex flex-wrap items-center gap-3">
              <button
                type="button"
                disabled={submitting}
                onClick={() => void submit()}
                className="inline-flex items-center gap-2 rounded-full bg-[#B8431B] px-6 py-2.5 text-sm font-semibold text-[#FFFDF9] shadow-sm transition hover:bg-[#9C3715] disabled:opacity-50"
              >
                <CalendarCheck className="h-4 w-4" />
                {submitting ? "Confirming…" : "Confirm Reservation"}
              </button>

              {engineMode && result && (
                <button
                  type="button"
                  disabled={submitting}
                  onClick={() => void submit(result.data.idempotency_key)}
                  className="inline-flex items-center gap-1.5 rounded-full border border-[#1A5173]/30 bg-[#E8F2F8] px-4 py-2 text-xs font-semibold text-[#1A5173] transition hover:bg-[#DCEAF4]"
                >
                  <Repeat className="h-3.5 w-3.5" />
                  Replay Same Key
                </button>
              )}
            </div>

            {error && (
              <div className="mt-4 rounded-xl border border-[#EBC0B5] bg-[#FBECE8] px-4 py-2.5 text-xs font-medium text-[#8E2F10]">
                {error}
              </div>
            )}

            {result && (
              <div className="mt-4 rounded-2xl border border-[#B8D8C6] bg-[#E7F3EC] p-4 text-xs text-[#1F563A]">
                <div className="flex flex-wrap items-center gap-2 font-semibold">
                  <CheckCircle2 className="h-4 w-4 text-[#2A6B4A]" />
                  <span>
                    {result.data.replayed
                      ? engineMode
                        ? `HTTP ${result.status} — Idempotent Replay (no duplicate table created)`
                        : "You're already confirmed for this table!"
                      : engineMode
                        ? `HTTP ${result.status} — Table Confirmed (Created)`
                        : "Table Confirmed — we look forward to hosting you."}
                  </span>
                </div>
                <div className="mt-1.5 font-mono text-[11px] tabular-nums text-[#2A6B4A]">
                  Ref: {result.data.reservation_id.slice(0, 12)}… · {result.data.guest_name} · {result.data.party_size} guests · {result.bookedSlotLabel}
                </div>
              </div>
            )}
          </div>
        </div>
      </div>
    </section>
  );
}
