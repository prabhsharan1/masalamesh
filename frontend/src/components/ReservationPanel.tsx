import { useCallback, useEffect, useState } from "react";
import {
  Bell,
  CalendarCheck,
  CheckCircle2,
  Clock,
  MessageSquare,
  Phone,
  RefreshCw,
  Repeat,
  Search,
  Users,
  XCircle,
} from "lucide-react";
import {
  formatLocalDateStr,
  formatLocalSlotDisplay,
  formatLocalTimeHHMM,
  formatTime12h,
  getDefaultReservationSlot,
  getOperatingHoursForDate,
  toLocalRFC3339,
  validateReservationTime,
} from "../runtime/hours";
import {
  cancel_reservation,
  claim_waitlist,
  create_reservation,
  get_slot_availability,
  join_waitlist,
  lookup_reservations,
  modify_reservation,
  SlotFullError,
} from "../runtime/site-actions";
import type {
  ReservationResponse,
  SlotAvailability,
  SMSNotification,
  WaitlistEntry,
} from "../runtime/types";

interface ReservationPanelProps {
  apiBase: string;
  engineMode: boolean;
  externalRefresh?: { phone?: string; code?: string; nonce: number } | null;
  onBookingActivity?: (code: string, phone: string) => void;
}

const TIME_SLOTS = [
  { label: "5:30 PM", value: "17:30" },
  { label: "6:15 PM", value: "18:15" },
  { label: "7:00 PM", value: "19:00" },
  { label: "7:45 PM", value: "19:45" },
  { label: "8:30 PM", value: "20:30" },
];

const QUICK_PARTIES = [2, 4, 6, 8];

type TabID = "book" | "manage" | "sms";

function makeKey(): string {
  return `idem_${crypto.randomUUID().slice(0, 12)}`;
}

function isValidPhoneClient(raw: string): boolean {
  const digits = raw.replace(/\D/g, "");
  return digits.length >= 10 && digits.length <= 15;
}

const KIND_BADGE: Record<SMSNotification["kind"], { label: string; classes: string }> = {
  RESERVATION_CONFIRMED: { label: "CONFIRMED", classes: "border-[#B8D8C6] bg-[#E7F3EC] text-[#1F563A]" },
  RESERVATION_MODIFIED: { label: "UPDATED", classes: "border-[#B8CBE0] bg-[#E8F2F8] text-[#1A5173]" },
  RESERVATION_CANCELLED: { label: "CANCELLED", classes: "border-[#EBC0B5] bg-[#FBECE8] text-[#8E2F10]" },
  WAITLIST_JOINED: { label: "WAITLISTED", classes: "border-[#E6D4B8] bg-[#FDF3E3] text-[#8B5510]" },
  WAITLIST_AVAILABLE: { label: "TABLE OPEN", classes: "border-[#2A6B4A] bg-[#2A6B4A] text-white" },
  WAITLIST_CLAIMED: { label: "CLAIMED", classes: "border-[#B8D8C6] bg-[#E7F3EC] text-[#1F563A]" },
};

export function ReservationPanel({
  apiBase,
  engineMode,
  externalRefresh,
  onBookingActivity,
}: ReservationPanelProps) {
  const [tab, setTab] = useState<TabID>("book");

  // Book tab state
  const [initialSlot] = useState(() =>
    getDefaultReservationSlot(TIME_SLOTS.map((s) => s.value))
  );
  const [guestName, setGuestName] = useState("Aarav Patel");
  const [phoneNumber, setPhoneNumber] = useState("(201) 555-0192");
  const [partySize, setPartySize] = useState(4);
  const [partySizeInput, setPartySizeInput] = useState("4");
  const [dateStr, setDateStr] = useState(initialSlot.dateStr);
  const [slotTime, setSlotTime] = useState(initialSlot.slotTime);
  const [dietaryNotes, setDietaryNotes] = useState("1 guest nut-free Jain");
  const [idempotencyKey, setIdempotencyKey] = useState<string>(makeKey);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [slotFullPrompt, setSlotFullPrompt] = useState<string | null>(null);
  const [waitlistJoined, setWaitlistJoined] = useState<WaitlistEntry | null>(null);
  const [nowTick, setNowTick] = useState(() => new Date());
  const [availability, setAvailability] = useState<SlotAvailability | null>(null);
  const [result, setResult] = useState<{
    status: number;
    data: ReservationResponse;
    bookedSlotLabel: string;
    bookedSlotTs: string;
  } | null>(null);
  const [lastConfirmed, setLastConfirmed] = useState<{
    idempotencyKey: string;
    guestName: string;
    phoneNumber: string;
    partySize: number;
    slotTs: string;
    dietaryNotes: string;
    bookedSlotLabel: string;
  } | null>(null);

  // Manage & SMS state
  const [lookupCode, setLookupCode] = useState("");
  const [lookupPhone, setLookupPhone] = useState("(201) 555-0192");
  const [managedRes, setManagedRes] = useState<ReservationResponse[]>([]);
  const [managedWL, setManagedWL] = useState<WaitlistEntry[]>([]);
  const [smsList, setSmsList] = useState<SMSNotification[]>([]);
  const [manageBusy, setManageBusy] = useState(false);
  const [manageMsg, setManageMsg] = useState<{ ok: boolean; text: string } | null>(null);

  // Inline reschedule state for Manage tab
  const [reschedCode, setReschedCode] = useState<string | null>(null);
  const [reschedDate, setReschedDate] = useState(initialSlot.dateStr);
  const [reschedTime, setReschedTime] = useState("20:30");
  const [reschedParty, setReschedParty] = useState(4);

  useEffect(() => {
    const id = window.setInterval(() => setNowTick(new Date()), 30_000);
    return () => window.clearInterval(id);
  }, []);

  const now = nowTick;
  const todayStr = formatLocalDateStr(now);
  const hoursWindow = getOperatingHoursForDate(dateStr);
  const timeCheck = validateReservationTime(dateStr, slotTime, now);
  const isPresetTime = TIME_SLOTS.some((s) => s.value === slotTime);

  const refreshAvailability = useCallback(
    async (d: string, t: string) => {
      const ts = toLocalRFC3339(d, t);
      if (!ts) {
        setAvailability(null);
        return;
      }
      try {
        const av = await get_slot_availability(apiBase, ts);
        setAvailability(av);
      } catch {
        setAvailability(null);
      }
    },
    [apiBase]
  );

  useEffect(() => {
    if (timeCheck.valid) {
      void refreshAvailability(dateStr, slotTime);
    } else {
      setAvailability(null);
    }
  }, [dateStr, slotTime, timeCheck.valid, refreshAvailability]);

  const fetchInbox = useCallback(
    async (phone: string, codeFilter = "") => {
      if (!isValidPhoneClient(phone)) return;
      setManageBusy(true);
      try {
        const data = await lookup_reservations(apiBase, phone, codeFilter);
        setManagedRes(data.reservations);
        setManagedWL(data.waitlist);
        setSmsList(data.notifications);
      } catch (err) {
        setManageMsg({
          ok: false,
          text: err instanceof Error ? err.message : String(err),
        });
      } finally {
        setManageBusy(false);
      }
    },
    [apiBase]
  );

  // Sync updates performed from the Ask Our Host chatbot.
  useEffect(() => {
    if (!externalRefresh) return;
    if (externalRefresh.phone) {
      setLookupPhone(externalRefresh.phone);
      void fetchInbox(externalRefresh.phone);
    }
    if (externalRefresh.code) setLookupCode(externalRefresh.code);
    if (timeCheck.valid) void refreshAvailability(dateStr, slotTime);
  }, [externalRefresh]);

  const markFormEdited = () => {
    setError(null);
    setSlotFullPrompt(null);
    setWaitlistJoined(null);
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

  const submitBooking = async (overrideKey?: string) => {
    const isReplay = Boolean(overrideKey);
    const keyToUse = overrideKey || idempotencyKey;
    const trimmedName = guestName.trim();
    if (!trimmedName) {
      setError("Please enter a guest name for your reservation.");
      return;
    }
    if (!isValidPhoneClient(phoneNumber)) {
      setError("Please enter a valid 10–15 digit phone number for verification & waitlist alerts.");
      return;
    }
    const finalPartySize = isReplay
      ? result?.data.party_size ?? partySize
      : commitPartySize(partySizeInput);
    const check = validateReservationTime(dateStr, slotTime, new Date());
    if (!isReplay && !check.valid) {
      setError(check.error || "Please choose an upcoming time within restaurant hours.");
      return;
    }
    const slotTs = isReplay && result ? result.bookedSlotTs : toLocalRFC3339(dateStr, slotTime);
    if (!slotTs) {
      setError("Please select a valid date and time slot.");
      return;
    }
    const bookedLabel =
      isReplay && result ? result.bookedSlotLabel : `${dateStr} · ${formatTime12h(slotTime)}`;

    setSubmitting(true);
    setError(null);
    setSlotFullPrompt(null);
    setWaitlistJoined(null);
    try {
      const res = await create_reservation(apiBase, keyToUse, {
        guest_name: trimmedName,
        phone_number: phoneNumber,
        party_size: finalPartySize,
        slot_ts: slotTs,
        dietary_notes: dietaryNotes,
      });
      setResult({ ...res, bookedSlotLabel: bookedLabel, bookedSlotTs: slotTs });
      setLastConfirmed({
        idempotencyKey: keyToUse,
        guestName: trimmedName,
        phoneNumber,
        partySize: finalPartySize,
        slotTs,
        dietaryNotes,
        bookedSlotLabel: bookedLabel,
      });
      setLookupCode(res.data.verification_code);
      setLookupPhone(res.data.phone_number);
      onBookingActivity?.(res.data.verification_code, res.data.phone_number);
      void refreshAvailability(dateStr, slotTime);
      void fetchInbox(res.data.phone_number);
    } catch (err) {
      if (err instanceof SlotFullError) {
        setSlotFullPrompt(err.message);
        void refreshAvailability(dateStr, slotTime);
      } else {
        setError(err instanceof Error ? err.message : String(err));
      }
    } finally {
      setSubmitting(false);
    }
  };

  const replayLastConfirmed = async () => {
    if (!lastConfirmed) return;
    setSubmitting(true);
    setError(null);
    setSlotFullPrompt(null);
    setWaitlistJoined(null);
    setIdempotencyKey(lastConfirmed.idempotencyKey);
    try {
      const res = await create_reservation(apiBase, lastConfirmed.idempotencyKey, {
        guest_name: lastConfirmed.guestName,
        phone_number: lastConfirmed.phoneNumber,
        party_size: lastConfirmed.partySize,
        slot_ts: lastConfirmed.slotTs,
        dietary_notes: lastConfirmed.dietaryNotes,
      });
      setResult({
        ...res,
        bookedSlotLabel: lastConfirmed.bookedSlotLabel,
        bookedSlotTs: lastConfirmed.slotTs,
      });
      setLookupCode(res.data.verification_code);
      setLookupPhone(res.data.phone_number);
      onBookingActivity?.(res.data.verification_code, res.data.phone_number);
      void refreshAvailability(dateStr, slotTime);
      void fetchInbox(res.data.phone_number);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSubmitting(false);
    }
  };

  const handleJoinWaitlist = async () => {
    const trimmedName = guestName.trim();
    if (!trimmedName || !isValidPhoneClient(phoneNumber)) {
      setError("Enter your name and a valid phone number to join the waitlist.");
      return;
    }
    const slotTs = toLocalRFC3339(dateStr, slotTime);
    if (!slotTs) return;
    setSubmitting(true);
    setError(null);
    try {
      const res = await join_waitlist(apiBase, {
        guest_name: trimmedName,
        phone_number: phoneNumber,
        party_size: commitPartySize(partySizeInput),
        slot_ts: slotTs,
        dietary_notes: dietaryNotes,
      });
      setWaitlistJoined(res.waitlist_entry);
      setSlotFullPrompt(null);
      setLookupCode(res.waitlist_entry.verification_code);
      setLookupPhone(res.waitlist_entry.phone_number);
      onBookingActivity?.(res.waitlist_entry.verification_code, res.waitlist_entry.phone_number);
      void refreshAvailability(dateStr, slotTime);
      void fetchInbox(res.waitlist_entry.phone_number);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSubmitting(false);
    }
  };

  const handleCancel = async (code: string, phone: string) => {
    setManageBusy(true);
    setManageMsg(null);
    try {
      const res = await cancel_reservation(apiBase, code, phone);
      const promoted = res.promoted_waitlist?.length || 0;
      setManageMsg({
        ok: true,
        text: `Cancelled ${res.reservation.verification_code}.${
          promoted > 0 ? ` Notified ${promoted} waitlisted guest(s) via SMS Alerts!` : ""
        }`,
      });
      onBookingActivity?.(code, phone);
      await fetchInbox(phone);
      void refreshAvailability(dateStr, slotTime);
    } catch (err) {
      setManageMsg({ ok: false, text: err instanceof Error ? err.message : String(err) });
    } finally {
      setManageBusy(false);
    }
  };

  const handleModifySave = async (code: string, phone: string) => {
    const check = validateReservationTime(reschedDate, reschedTime, new Date());
    if (!check.valid) {
      setManageMsg({ ok: false, text: check.error || "Invalid seating time." });
      return;
    }
    const newSlotTs = toLocalRFC3339(reschedDate, reschedTime);
    if (!newSlotTs) return;
    setManageBusy(true);
    setManageMsg(null);
    try {
      const res = await modify_reservation(apiBase, {
        verification_code: code,
        phone_number: phone,
        new_slot_ts: newSlotTs,
        new_party_size: reschedParty,
      });
      const promoted = res.promoted_waitlist?.length || 0;
      setManageMsg({
        ok: true,
        text: `Updated ${res.reservation.verification_code} to ${res.reservation.party_size} guests on ${reschedDate} · ${formatTime12h(reschedTime)}.${
          promoted > 0 ? ` Notified ${promoted} waitlisted guest(s) for freed seats.` : ""
        }`,
      });
      setReschedCode(null);
      onBookingActivity?.(code, phone);
      await fetchInbox(phone);
      void refreshAvailability(dateStr, slotTime);
    } catch (err) {
      setManageMsg({ ok: false, text: err instanceof Error ? err.message : String(err) });
    } finally {
      setManageBusy(false);
    }
  };

  const handleClaimWaitlist = async (code: string, phone: string) => {
    setManageBusy(true);
    setManageMsg(null);
    try {
      const res = await claim_waitlist(apiBase, code, phone);
      setManageMsg({
        ok: true,
        text: `Waitlist claimed! New confirmed code: ${res.reservation.verification_code}.`,
      });
      setLookupCode(res.reservation.verification_code);
      onBookingActivity?.(res.reservation.verification_code, phone);
      await fetchInbox(phone);
      void refreshAvailability(dateStr, slotTime);
    } catch (err) {
      setManageMsg({ ok: false, text: err instanceof Error ? err.message : String(err) });
    } finally {
      setManageBusy(false);
    }
  };

  const notifiedCount = managedWL.filter((w) => w.status === "NOTIFIED").length;
  const openSmsBadge = smsList.length;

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
                Every booking gets a verification code linked to your phone number so you can change, cancel, or join the waitlist with instant availability alerts.
              </p>
            </div>
            <div className="mt-8 space-y-2 border-t border-white/10 pt-5 text-xs text-[#C7BBAE]">
              <p>Mon–Thu · 11:30 AM – 10:00 PM</p>
              <p>Fri–Sat · 11:30 AM – 11:00 PM</p>
              <p>Sunday · 12:00 PM – 9:30 PM</p>
              <p className="pt-1 text-[#E6A15C]">
                12 seats max per seating slot · Auto-notified waitlist.
              </p>
            </div>
          </div>

          {/* Right Column with 3 Tabs */}
          <div className="p-6 sm:p-8">
            <div
              className="mb-6 flex flex-wrap gap-2 border-b border-[#EAE0D2] pb-3"
              role="tablist"
              aria-label="Reservation actions"
            >
              <button
                type="button"
                role="tab"
                aria-selected={tab === "book"}
                onClick={() => setTab("book")}
                className={`inline-flex items-center gap-1.5 rounded-full px-4 py-1.5 text-xs font-semibold transition ${
                  tab === "book"
                    ? "bg-[#1F1915] text-[#FAF6F0]"
                    : "border border-[#DDD0BE] bg-[#FFFDF9] text-[#5A4D44] hover:border-[#B8431B]"
                }`}
              >
                <CalendarCheck className="h-3.5 w-3.5" />
                Book a Table
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={tab === "manage"}
                onClick={() => {
                  setTab("manage");
                  if (isValidPhoneClient(lookupPhone)) void fetchInbox(lookupPhone);
                }}
                className={`inline-flex items-center gap-1.5 rounded-full px-4 py-1.5 text-xs font-semibold transition ${
                  tab === "manage"
                    ? "bg-[#1F1915] text-[#FAF6F0]"
                    : "border border-[#DDD0BE] bg-[#FFFDF9] text-[#5A4D44] hover:border-[#B8431B]"
                }`}
              >
                <Search className="h-3.5 w-3.5" />
                Manage / Cancel
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={tab === "sms"}
                onClick={() => {
                  setTab("sms");
                  if (isValidPhoneClient(lookupPhone)) void fetchInbox(lookupPhone);
                }}
                className={`inline-flex items-center gap-1.5 rounded-full px-4 py-1.5 text-xs font-semibold transition ${
                  tab === "sms"
                    ? "bg-[#1F1915] text-[#FAF6F0]"
                    : "border border-[#DDD0BE] bg-[#FFFDF9] text-[#5A4D44] hover:border-[#B8431B]"
                }`}
              >
                <MessageSquare className="h-3.5 w-3.5" />
                SMS Alerts
                {(notifiedCount > 0 || openSmsBadge > 0) && (
                  <span
                    className={`rounded-full px-1.5 py-0.5 text-[10px] font-bold ${
                      notifiedCount > 0
                        ? "bg-[#2A6B4A] text-white"
                        : "bg-[#B8431B]/15 text-[#9C3715]"
                    }`}
                  >
                    {notifiedCount > 0 ? `${notifiedCount} open!` : openSmsBadge}
                  </span>
                )}
              </button>
            </div>

            {tab === "book" && (
              <div>
                <div className="grid gap-4 sm:grid-cols-3">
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
                    Phone (Verification &amp; Waitlist)
                    <input
                      type="tel"
                      value={phoneNumber}
                      onChange={(e) => {
                        setPhoneNumber(e.target.value);
                        markFormEdited();
                      }}
                      placeholder="(201) 555-0192"
                      className="mt-1.5 w-full rounded-xl border border-[#DDD0BE] bg-[#FAF6F0]/60 px-3.5 py-2.5 text-sm font-normal text-[#1F1915] placeholder:text-[#9A8C80] focus:border-[#B8431B] focus:bg-[#FFFDF9] focus:outline-none"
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
                    <div className="flex flex-wrap items-center gap-2">
                      {hoursWindow && (
                        <span className="text-[11px] text-[#6B5D53]">
                          {hoursWindow.dayGroupLabel} hours: {hoursWindow.hoursLabel}
                        </span>
                      )}
                      {availability && (
                        <span
                          className={`inline-flex items-center gap-1 rounded-full border px-2.5 py-0.5 text-[10px] font-semibold tabular-nums ${
                            availability.available_seats >= partySize
                              ? "border-[#B8D8C6] bg-[#E7F3EC] text-[#1F563A]"
                              : "border-[#E6D4B8] bg-[#FDF3E3] text-[#8B5510]"
                          }`}
                        >
                          <Users className="h-3 w-3" />
                          {availability.is_full
                            ? `Slot full (${availability.capacity}/${availability.capacity}) · ${availability.waitlist_count} waiting`
                            : `${availability.available_seats} of ${availability.capacity} seats open`}
                        </span>
                      )}
                    </div>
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

                {engineMode && (
                  <div className="mt-4 flex flex-wrap items-center gap-2 rounded-xl border border-[#E0D5C5] bg-[#FAF6F0] px-3 py-2 text-xs">
                    <span className="font-medium text-[#6B5D53]">Idempotency-Key:</span>
                    <code className="font-mono text-[#8E2F10]">{idempotencyKey}</code>
                    <div className="ml-auto flex flex-wrap items-center gap-2">
                      {lastConfirmed && (
                        <button
                          type="button"
                          disabled={submitting}
                          onClick={() => void replayLastConfirmed()}
                          className="inline-flex items-center gap-1 rounded-lg border border-[#1A5173]/30 bg-[#E8F2F8] px-2.5 py-1 text-[11px] font-semibold text-[#1A5173] transition hover:bg-[#DCEAF4] disabled:opacity-50"
                        >
                          <Repeat className="h-3 w-3" />
                          Replay Same Key
                        </button>
                      )}
                      <button
                        type="button"
                        onClick={() => {
                          setIdempotencyKey(makeKey());
                          setResult(null);
                        }}
                        className="inline-flex items-center gap-1 rounded-lg border border-[#D4C5B2] bg-[#FFFDF9] px-2.5 py-1 text-[11px] font-medium text-[#4E4239] hover:border-[#B8431B]"
                      >
                        <RefreshCw className="h-3 w-3" />
                        New Key
                      </button>
                    </div>
                  </div>
                )}

                <div className="mt-5 flex flex-wrap items-center gap-3">
                  <button
                    type="button"
                    disabled={submitting}
                    onClick={() => void submitBooking()}
                    className="inline-flex items-center gap-2 rounded-full bg-[#B8431B] px-6 py-2.5 text-sm font-semibold text-[#FFFDF9] shadow-sm transition hover:bg-[#9C3715] disabled:opacity-50"
                  >
                    <CalendarCheck className="h-4 w-4" />
                    {submitting ? "Confirming…" : "Confirm Reservation"}
                  </button>

                  {availability && availability.available_seats < partySize && !slotFullPrompt && !waitlistJoined && (
                    <button
                      type="button"
                      disabled={submitting}
                      onClick={() => void handleJoinWaitlist()}
                      className="inline-flex items-center gap-1.5 rounded-full border border-[#C27A1A]/50 bg-[#FDF3E3] px-5 py-2.5 text-xs font-semibold text-[#8B5510] transition hover:bg-[#FAE9CC] disabled:opacity-50"
                    >
                      <Bell className="h-3.5 w-3.5" />
                      Join Waitlist Instead
                    </button>
                  )}
                </div>

                {error && (
                  <div className="mt-4 rounded-xl border border-[#EBC0B5] bg-[#FBECE8] px-4 py-2.5 text-xs font-medium text-[#8E2F10]">
                    {error}
                  </div>
                )}

                {slotFullPrompt && (
                  <div className="mt-4 flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-[#E6D4B8] bg-[#FDF3E3] p-4 text-xs text-[#6B4A1E]">
                    <div>
                      <p className="font-semibold">This seating time is currently full.</p>
                      <p className="mt-0.5">{slotFullPrompt}</p>
                    </div>
                    <button
                      type="button"
                      disabled={submitting}
                      onClick={() => void handleJoinWaitlist()}
                      className="inline-flex shrink-0 items-center gap-1.5 rounded-full bg-[#B8431B] px-4 py-2 text-xs font-semibold text-white transition hover:bg-[#9C3715] disabled:opacity-50"
                    >
                      <Bell className="h-3.5 w-3.5" />
                      Join Waitlist for This Time
                    </button>
                  </div>
                )}

                {waitlistJoined && (
                  <div className="mt-4 rounded-2xl border border-[#E6D4B8] bg-[#FDF3E3] p-4 text-xs text-[#6B4A1E]">
                    <div className="flex flex-wrap items-center gap-2 font-semibold">
                      <Bell className="h-4 w-4 text-[#B8431B]" />
                      <span>You're #{waitlistJoined.position} on the waitlist!</span>
                    </div>
                    <p className="mt-1.5 font-mono text-[11px] tabular-nums">
                      Code: <strong>{waitlistJoined.verification_code}</strong> · {waitlistJoined.phone_number} · {waitlistJoined.party_size} guests
                    </p>
                    <p className="mt-1 text-[11px]">
                      As soon as another guest cancels or moves, you'll receive an alert inside <strong>SMS Alerts</strong>.
                    </p>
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
                      Verification Code: <strong>{result.data.verification_code}</strong> · {result.data.phone_number} · {result.data.party_size} guests · {result.bookedSlotLabel}
                    </div>
                    <div className="mt-2.5 flex flex-wrap gap-2">
                      <button
                        type="button"
                        onClick={() => setTab("manage")}
                        className="rounded-full border border-[#2A6B4A]/30 bg-white px-3 py-1 text-[11px] font-semibold text-[#1F563A] hover:bg-[#D8ECDF]"
                      >
                        Manage / Cancel
                      </button>
                      <button
                        type="button"
                        onClick={() => setTab("sms")}
                        className="rounded-full border border-[#2A6B4A]/30 bg-white px-3 py-1 text-[11px] font-semibold text-[#1F563A] hover:bg-[#D8ECDF]"
                      >
                        View SMS Confirmation
                      </button>
                    </div>
                  </div>
                )}
              </div>
            )}

            {tab === "manage" && (
              <div className="space-y-4">
                <div className="grid gap-3 sm:grid-cols-[1fr_1fr_auto] sm:items-end">
                  <label className="text-xs font-semibold text-[#5A4D44]">
                    Phone Number
                    <input
                      type="tel"
                      value={lookupPhone}
                      onChange={(e) => setLookupPhone(e.target.value)}
                      placeholder="(201) 555-0192"
                      className="mt-1.5 w-full rounded-xl border border-[#DDD0BE] bg-[#FAF6F0]/60 px-3.5 py-2 text-sm font-normal text-[#1F1915] focus:border-[#B8431B] focus:outline-none"
                    />
                  </label>
                  <label className="text-xs font-semibold text-[#5A4D44]">
                    Verification Code (optional filter)
                    <input
                      type="text"
                      value={lookupCode}
                      onChange={(e) => setLookupCode(e.target.value.toUpperCase())}
                      placeholder="MM-4K8P or WL-7Q2M"
                      className="mt-1.5 w-full rounded-xl border border-[#DDD0BE] bg-[#FAF6F0]/60 px-3.5 py-2 font-mono text-sm font-normal text-[#1F1915] focus:border-[#B8431B] focus:outline-none"
                    />
                  </label>
                  <button
                    type="button"
                    disabled={manageBusy}
                    onClick={() => void fetchInbox(lookupPhone, lookupCode)}
                    className="rounded-full bg-[#B8431B] px-5 py-2.5 text-xs font-semibold text-white hover:bg-[#9C3715] disabled:opacity-50"
                  >
                    {manageBusy ? "Searching…" : "Find Booking"}
                  </button>
                </div>

                {manageMsg && (
                  <div
                    className={`rounded-xl border px-4 py-2.5 text-xs font-medium ${
                      manageMsg.ok
                        ? "border-[#B8D8C6] bg-[#E7F3EC] text-[#1F563A]"
                        : "border-[#EBC0B5] bg-[#FBECE8] text-[#8E2F10]"
                    }`}
                  >
                    {manageMsg.text}
                  </div>
                )}

                {managedRes.length === 0 && managedWL.length === 0 ? (
                  <div className="rounded-2xl border border-[#EAE0D2] bg-[#FAF6F0]/60 p-6 text-center text-xs text-[#6B5D53]">
                    Enter your booking phone number above to view, reschedule, or cancel reservations.
                  </div>
                ) : (
                  <div className="space-y-3">
                    {managedRes.map((r) => (
                      <div
                        key={r.reservation_id}
                        className="rounded-2xl border border-[#EAE0D2] bg-[#FAF6F0]/60 p-4 text-xs"
                      >
                        <div className="flex flex-wrap items-center justify-between gap-2">
                          <div>
                            <span className="font-mono text-sm font-bold text-[#1F1915]">
                              {r.verification_code}
                            </span>
                            <span
                              className={`ml-2 rounded-full border px-2 py-0.5 text-[10px] font-semibold ${
                                r.status === "CONFIRMED"
                                  ? "border-[#B8D8C6] bg-[#E7F3EC] text-[#1F563A]"
                                  : "border-[#EBC0B5] bg-[#FBECE8] text-[#8E2F10]"
                              }`}
                            >
                              {r.status}
                            </span>
                          </div>
                          <span className="tabular-nums text-[#5A4D44]">
                            {r.guest_name} · {r.party_size} guests · {formatLocalSlotDisplay(r.slot_ts)}
                          </span>
                        </div>

                        {r.status === "CONFIRMED" && (
                          <div className="mt-3 flex flex-wrap gap-2">
                            <button
                              type="button"
                              disabled={manageBusy}
                              onClick={() => {
                                if (reschedCode === r.verification_code) {
                                  setReschedCode(null);
                                } else {
                                  const dt = new Date(r.slot_ts);
                                  setReschedCode(r.verification_code);
                                  setReschedDate(formatLocalDateStr(dt));
                                  setReschedTime(formatLocalTimeHHMM(dt));
                                  setReschedParty(r.party_size);
                                }
                              }}
                              className="inline-flex items-center gap-1 rounded-full border border-[#DDD0BE] bg-white px-3.5 py-1.5 text-[11px] font-semibold text-[#1F1915] hover:border-[#B8431B]"
                            >
                              <Clock className="h-3 w-3" />
                              Reschedule / Change Party
                            </button>
                            <button
                              type="button"
                              disabled={manageBusy}
                              onClick={() => void handleCancel(r.verification_code, r.phone_number)}
                              className="inline-flex items-center gap-1 rounded-full border border-[#EBC0B5] bg-[#FBECE8] px-3.5 py-1.5 text-[11px] font-semibold text-[#8E2F10] hover:bg-[#F6DDD6]"
                            >
                              <XCircle className="h-3 w-3" />
                              Cancel Reservation
                            </button>
                          </div>
                        )}

                        {reschedCode === r.verification_code && (
                          <div className="mt-3 grid gap-2 rounded-xl border border-[#DDD0BE] bg-white p-3 sm:grid-cols-4 sm:items-end">
                            <label className="text-[10px] font-semibold uppercase text-[#6B5D53]">
                              New Date
                              <input
                                type="date"
                                min={todayStr}
                                value={reschedDate}
                                onChange={(e) => setReschedDate(e.target.value)}
                                className="mt-1 w-full rounded-lg border border-[#DDD0BE] px-2 py-1.5 text-xs font-normal text-[#1F1915]"
                              />
                            </label>
                            <label className="text-[10px] font-semibold uppercase text-[#6B5D53]">
                              New Time
                              <input
                                type="time"
                                value={reschedTime}
                                onChange={(e) => setReschedTime(e.target.value)}
                                className="mt-1 w-full rounded-lg border border-[#DDD0BE] px-2 py-1.5 text-xs font-normal text-[#1F1915]"
                              />
                            </label>
                            <label className="text-[10px] font-semibold uppercase text-[#6B5D53]">
                              Party
                              <input
                                type="number"
                                min={1}
                                max={20}
                                value={reschedParty}
                                onChange={(e) => setReschedParty(Math.min(20, Math.max(1, Number(e.target.value) || 1)))}
                                className="mt-1 w-full rounded-lg border border-[#DDD0BE] px-2 py-1.5 text-xs font-normal text-[#1F1915]"
                              />
                            </label>
                            <button
                              type="button"
                              disabled={manageBusy}
                              onClick={() => void handleModifySave(r.verification_code, r.phone_number)}
                              className="rounded-lg bg-[#B8431B] px-3 py-1.5 text-xs font-semibold text-white hover:bg-[#9C3715]"
                            >
                              Save Changes
                            </button>
                          </div>
                        )}
                      </div>
                    ))}

                    {managedWL.map((w) => (
                      <div
                        key={w.waitlist_id}
                        className="rounded-2xl border border-[#E6D4B8] bg-[#FDF3E3]/70 p-4 text-xs"
                      >
                        <div className="flex flex-wrap items-center justify-between gap-2">
                          <div>
                            <span className="font-mono text-sm font-bold text-[#6B4A1E]">
                              {w.verification_code}
                            </span>
                            <span
                              className={`ml-2 rounded-full border px-2 py-0.5 text-[10px] font-semibold ${
                                w.status === "NOTIFIED"
                                  ? "border-[#2A6B4A] bg-[#2A6B4A] text-white"
                                  : "border-[#E6D4B8] bg-white text-[#8B5510]"
                              }`}
                            >
                              WAITLIST · {w.status}
                            </span>
                          </div>
                          <span className="tabular-nums text-[#6B4A1E]">
                            {w.party_size} guests · {formatLocalSlotDisplay(w.slot_ts)}
                          </span>
                        </div>
                        {w.status === "NOTIFIED" && (
                          <button
                            type="button"
                            disabled={manageBusy}
                            onClick={() => void handleClaimWaitlist(w.verification_code, w.phone_number)}
                            className="mt-3 rounded-full bg-[#2A6B4A] px-4 py-1.5 text-[11px] font-semibold text-white hover:bg-[#1F563A]"
                          >
                            Claim Table Now
                          </button>
                        )}
                      </div>
                    ))}
                  </div>
                )}
              </div>
            )}

            {tab === "sms" && (
              <div className="space-y-4">
                <div className="flex flex-wrap items-end gap-3">
                  <label className="min-w-[200px] flex-1 text-xs font-semibold text-[#5A4D44]">
                    Phone Number
                    <input
                      type="tel"
                      value={lookupPhone}
                      onChange={(e) => setLookupPhone(e.target.value)}
                      placeholder="(201) 555-0192"
                      className="mt-1.5 w-full rounded-xl border border-[#DDD0BE] bg-[#FAF6F0]/60 px-3.5 py-2 text-sm font-normal text-[#1F1915] focus:border-[#B8431B] focus:outline-none"
                    />
                  </label>
                  <button
                    type="button"
                    disabled={manageBusy}
                    onClick={() => void fetchInbox(lookupPhone)}
                    className="inline-flex items-center gap-1.5 rounded-full bg-[#1F1915] px-5 py-2.5 text-xs font-semibold text-[#FAF6F0] hover:bg-[#3A3029]"
                  >
                    <Phone className="h-3.5 w-3.5" />
                    {manageBusy ? "Checking…" : "Check Messages"}
                  </button>
                </div>

                <p className="text-[11px] text-[#6B5D53]">
                  Live in-app SMS inbox showing verification codes and instant waitlist availability alerts. (Optional Twilio env vars enable real carrier SMS.)
                </p>

                {smsList.length === 0 ? (
                  <div className="rounded-2xl border border-[#EAE0D2] bg-[#FAF6F0]/60 p-6 text-center text-xs text-[#6B5D53]">
                    No SMS alerts yet for this phone number. Book a table or join a waitlist to see verification messages here.
                  </div>
                ) : (
                  <ul className="space-y-2.5">
                    {smsList.map((n) => {
                      const badge = KIND_BADGE[n.kind];
                      const claimable =
                        n.kind === "WAITLIST_AVAILABLE" &&
                        managedWL.some(
                          (w) =>
                            w.verification_code === n.verification_code &&
                            w.status === "NOTIFIED"
                        );
                      return (
                        <li
                          key={n.notification_id}
                          className="rounded-2xl border border-[#EAE0D2] bg-[#FAF6F0]/80 p-3.5 text-xs"
                        >
                          <div className="flex flex-wrap items-center justify-between gap-2">
                            <div className="flex items-center gap-2">
                              <span className={`rounded-full border px-2 py-0.5 text-[10px] font-bold ${badge.classes}`}>
                                {badge.label}
                              </span>
                              {n.verification_code && (
                                <code className="font-mono text-[11px] font-semibold text-[#1F1915]">
                                  {n.verification_code}
                                </code>
                              )}
                            </div>
                            <span className="tabular-nums text-[10px] text-[#8E7F73]">
                              {new Date(n.created_at).toLocaleTimeString([], { hour: "numeric", minute: "2-digit" })}
                            </span>
                          </div>
                          <p className="mt-1.5 leading-relaxed text-[#2A221C]">{n.message}</p>
                          {claimable && (
                            <button
                              type="button"
                              disabled={manageBusy}
                              onClick={() => void handleClaimWaitlist(n.verification_code, n.phone_number)}
                              className="mt-2.5 rounded-full bg-[#2A6B4A] px-4 py-1.5 text-[11px] font-semibold text-white hover:bg-[#1F563A]"
                            >
                              Claim Table Now
                            </button>
                          )}
                        </li>
                      );
                    })}
                  </ul>
                )}
              </div>
            )}
          </div>
        </div>
      </div>
    </section>
  );
}
