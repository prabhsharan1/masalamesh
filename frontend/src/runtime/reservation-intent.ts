import { formatLocalDateStr, formatTime12h, toLocalRFC3339, validateReservationTime } from "./hours";

export type ReservationAction = "cancel" | "modify" | "claim" | "lookup";

export interface ParsedReservationIntent {
  action: ReservationAction;
  code?: string;
  phone?: string;
  newDateStr?: string;
  newTimeHHMM?: string;
  newPartySize?: number;
}

export interface PendingReservationState {
  action: ReservationAction;
  code?: string;
  phone?: string;
  newDateStr?: string;
  newTimeHHMM?: string;
  newPartySize?: number;
}

const CODE_RE = /\b((?:MM|WL)-[A-Z0-9]{4})\b/i;
const PHONE_RE = /(?:\+?1[-.\s]?)?(?:\(\d{3}\)|\d{3})[-.\s]?\d{3}[-.\s]?\d{4}\b/;
const ISO_DATE_RE = /\b(\d{4}-\d{2}-\d{2})\b/;
const TIME_12H_RE = /\b(1[0-2]|0?[1-9])(?::([0-5]\d))?\s*(am|pm)\b/i;
const TIME_24H_RE = /\b([01]?\d|2[0-3]):([0-5]\d)\b/;
const PARTY_RE = /\b(?:for|to|party(?:\s+of)?)\s+(\d{1,2})\b|\b(\d{1,2})\s*(?:guests?|people|persons?|seats?)\b/i;

function extractPhone(text: string): string | undefined {
  const m = PHONE_RE.exec(text);
  if (!m) return undefined;
  const digits = m[0].replace(/\D/g, "");
  if (digits.length === 10) return `+1${digits}`;
  if (digits.length === 11 && digits.startsWith("1")) return `+${digits}`;
  return `+${digits}`;
}

function extractTime(text: string): string | undefined {
  const m12 = TIME_12H_RE.exec(text);
  if (m12) {
    let h = Number(m12[1]);
    const min = m12[2] || "00";
    const ap = m12[3].toLowerCase();
    if (ap === "pm" && h !== 12) h += 12;
    if (ap === "am" && h === 12) h = 0;
    return `${String(h).padStart(2, "0")}:${min}`;
  }
  const m24 = TIME_24H_RE.exec(text);
  if (m24) {
    const h = String(Number(m24[1])).padStart(2, "0");
    return `${h}:${m24[2]}`;
  }
  return undefined;
}

function extractDate(text: string, now: Date): string | undefined {
  const iso = ISO_DATE_RE.exec(text);
  if (iso) return iso[1];
  if (/\btomorrow\b/i.test(text)) {
    const t = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1);
    return formatLocalDateStr(t);
  }
  if (/\btoday\b|\btonight\b/i.test(text)) {
    return formatLocalDateStr(now);
  }
  return undefined;
}

function extractPartySize(text: string): number | undefined {
  const m = PARTY_RE.exec(text);
  if (!m) return undefined;
  const n = Number(m[1] || m[2]);
  if (Number.isFinite(n) && n >= 1 && n <= 20) return n;
  return undefined;
}

/**
 * Parses natural-language reservation management requests (cancel, reschedule/modify,
 * claim waitlist spot, or check status / SMS alerts), optionally continuing a pending turn.
 */
export function parseReservationIntent(
  rawQuery: string,
  pending: PendingReservationState | null,
  lastKnown: { code?: string; phone?: string },
  now: Date = new Date()
): ParsedReservationIntent | null {
  const text = rawQuery.trim();
  const code = CODE_RE.exec(text)?.[1]?.toUpperCase();
  const phone = extractPhone(text);
  const newDateStr = extractDate(text, now);
  const newTimeHHMM = extractTime(text);
  const newPartySize = extractPartySize(text);

  let action: ReservationAction | null = null;
  if (
    /\b(claim|confirm waitlist|accept waitlist|take (?:my |the )?(?:waitlist )?(?:spot|table))\b/i.test(text) ||
    (/\b(claim|confirm|accept)\b/i.test(text) && Boolean(code?.startsWith("WL-")))
  ) {
    action = "claim";
  } else if (
    /\b(cancel|delete|drop|call off|remove)\b.*\b(reservation|booking|table|waitlist|my|it)\b|\b(cancel my|cancel booking|cancel reservation)\b|^["']?\s*cancel\b/i.test(text) ||
    (/\b(cancel|delete|drop|call off|remove)\b/i.test(text) && Boolean(code || phone))
  ) {
    action = "cancel";
  } else if (
    /\b(change|modify|reschedule|move|update|edit|switch)\b.*\b(reservation|booking|table|time|party|guests?|my|it)\b|\b(reschedule|change my)\b/i.test(text) ||
    (/\b(change|modify|reschedule|move|update|edit|switch)\b/i.test(text) &&
      Boolean(code || newTimeHHMM || newDateStr || newPartySize))
  ) {
    action = "modify";
  } else if (
    /\b(check|status|lookup|find|view|show)\b.*\b(reservation|booking|waitlist|sms|messages?|alerts?)\b/i.test(text) ||
    (/\b(check|status|lookup|find|view|show)\b/i.test(text) && Boolean(code))
  ) {
    action = "lookup";
  } else if (code && (newTimeHHMM || newDateStr || newPartySize)) {
    action = "modify";
  }

  // Continue an in-progress multi-turn reservation flow when user supplies code/phone/time.
  if (!action && pending && (code || phone || newTimeHHMM || newDateStr || newPartySize)) {
    action = pending.action;
  }

  if (!action) return null;

  return {
    action,
    code: code || (pending?.action === action ? pending.code : undefined) || (action !== "lookup" ? lastKnown.code : undefined),
    phone: phone || (pending?.action === action ? pending.phone : undefined) || lastKnown.phone,
    newDateStr: newDateStr || (pending?.action === action ? pending.newDateStr : undefined),
    newTimeHHMM: newTimeHHMM || (pending?.action === action ? pending.newTimeHHMM : undefined),
    newPartySize: newPartySize ?? (pending?.action === action ? pending.newPartySize : undefined),
  };
}

export function buildModifySlotISO(
  newDateStr: string | undefined,
  newTimeHHMM: string | undefined,
  fallbackDateStr: string,
  now: Date = new Date()
): { slotTs?: string; label?: string; error?: string } {
  if (!newDateStr && !newTimeHHMM) {
    return {};
  }
  const dateStr = newDateStr || fallbackDateStr;
  const timeHHMM = newTimeHHMM || "19:00";
  const check = validateReservationTime(dateStr, timeHHMM, now);
  if (!check.valid) {
    return { error: check.error };
  }
  const slotTs = toLocalRFC3339(dateStr, timeHHMM);
  if (!slotTs) {
    return { error: "Please provide a valid future date and time within restaurant hours." };
  }
  return { slotTs, label: `${dateStr} · ${formatTime12h(timeHHMM)}` };
}
