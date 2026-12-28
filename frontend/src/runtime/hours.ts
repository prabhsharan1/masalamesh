export interface OperatingWindow {
  dayGroupLabel: "Mon–Thu" | "Fri–Sat" | "Sunday";
  hoursLabel: string;
  openMinutes: number;
  closeMinutes: number;
  minTime: string;
  maxTime: string;
}

const DATE_RE = /^(\d{4})-(\d{2})-(\d{2})$/;
const TIME_RE = /^([01]\d|2[0-3]):([0-5]\d)$/;

const WINDOWS: Record<OperatingWindow["dayGroupLabel"], OperatingWindow> = {
  "Mon–Thu": {
    dayGroupLabel: "Mon–Thu",
    hoursLabel: "11:30 AM – 10:00 PM",
    openMinutes: 11 * 60 + 30,
    closeMinutes: 22 * 60,
    minTime: "11:30",
    maxTime: "22:00",
  },
  "Fri–Sat": {
    dayGroupLabel: "Fri–Sat",
    hoursLabel: "11:30 AM – 11:00 PM",
    openMinutes: 11 * 60 + 30,
    closeMinutes: 23 * 60,
    minTime: "11:30",
    maxTime: "23:00",
  },
  Sunday: {
    dayGroupLabel: "Sunday",
    hoursLabel: "12:00 PM – 9:30 PM",
    openMinutes: 12 * 60,
    closeMinutes: 21 * 60 + 30,
    minTime: "12:00",
    maxTime: "21:30",
  },
};

/**
 * Returns the restaurant's dining-hours window for a YYYY-MM-DD calendar date.
 * Evaluated in UTC so browser and backend agree on day-of-week regardless of locale.
 */
export function getOperatingHoursForDate(dateStr: string): OperatingWindow | null {
  const m = DATE_RE.exec(dateStr.trim());
  if (!m) return null;
  const year = Number(m[1]);
  const month = Number(m[2]);
  const day = Number(m[3]);
  const dt = new Date(Date.UTC(year, month - 1, day));
  if (
    dt.getUTCFullYear() !== year ||
    dt.getUTCMonth() !== month - 1 ||
    dt.getUTCDate() !== day
  ) {
    return null;
  }
  const dow = dt.getUTCDay();
  if (dow === 0) return WINDOWS.Sunday;
  if (dow === 5 || dow === 6) return WINDOWS["Fri–Sat"];
  return WINDOWS["Mon–Thu"];
}

/**
 * Formats a 24-hour HH:MM string as 12-hour clock time (e.g. "17:30" -> "5:30 PM").
 */
export function formatTime12h(timeHHMM: string): string {
  const m = TIME_RE.exec(timeHHMM.trim());
  if (!m) return timeHHMM;
  const hour24 = Number(m[1]);
  const minute = m[2];
  const suffix = hour24 >= 12 ? "PM" : "AM";
  const hour12 = hour24 % 12 === 0 ? 12 : hour24 % 12;
  return `${hour12}:${minute} ${suffix}`;
}

function pad2(n: number): string {
  return String(n).padStart(2, "0");
}

/**
 * Formats a Date as local calendar YYYY-MM-DD.
 */
export function formatLocalDateStr(dt: Date): string {
  return `${dt.getFullYear()}-${pad2(dt.getMonth() + 1)}-${pad2(dt.getDate())}`;
}

/**
 * Formats a Date as zero-padded local 24-hour HH:MM.
 */
export function formatLocalTimeHHMM(dt: Date): string {
  return `${pad2(dt.getHours())}:${pad2(dt.getMinutes())}`;
}

/**
 * Formats an ISO/RFC3339 timestamp in the viewer's local timezone (e.g. "2026-12-28 · 7:00 PM").
 */
export function formatLocalSlotDisplay(iso: string): string {
  const dt = new Date(iso);
  if (Number.isNaN(dt.getTime())) return iso;
  return `${formatLocalDateStr(dt)} · ${formatTime12h(formatLocalTimeHHMM(dt))}`;
}

/**
 * Converts a local YYYY-MM-DD date and HH:MM time into an RFC3339 string with
 * explicit local timezone offset (e.g. "2026-12-26T20:30:00-05:00").
 */
export function toLocalRFC3339(dateStr: string, timeHHMM: string): string | null {
  const dm = DATE_RE.exec(dateStr.trim());
  const tm = TIME_RE.exec(timeHHMM.trim());
  if (!dm || !tm) return null;
  const year = Number(dm[1]);
  const month = Number(dm[2]);
  const day = Number(dm[3]);
  const hour = Number(tm[1]);
  const minute = Number(tm[2]);
  const dt = new Date(year, month - 1, day, hour, minute, 0, 0);
  if (
    dt.getFullYear() !== year ||
    dt.getMonth() !== month - 1 ||
    dt.getDate() !== day
  ) {
    return null;
  }
  const offsetMinutes = -dt.getTimezoneOffset();
  const suffix =
    offsetMinutes === 0
      ? "Z"
      : `${offsetMinutes > 0 ? "+" : "-"}${pad2(Math.floor(Math.abs(offsetMinutes) / 60))}:${pad2(Math.abs(offsetMinutes) % 60)}`;
  return `${dateStr.trim()}T${pad2(hour)}:${pad2(minute)}:00${suffix}`;
}

/**
 * Returns the first upcoming valid preset today, or tomorrow at 7:00 PM if none remain.
 */
export function getDefaultReservationSlot(
  presets: string[],
  now: Date = new Date()
): { dateStr: string; slotTime: string } {
  const today = formatLocalDateStr(now);
  for (const preset of presets) {
    if (validateReservationTime(today, preset, now).valid) {
      return { dateStr: today, slotTime: preset };
    }
  }
  const tomorrow = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1);
  return { dateStr: formatLocalDateStr(tomorrow), slotTime: "19:00" };
}

export function validateReservationTime(
  dateStr: string,
  timeHHMM: string,
  now: Date = new Date()
): { valid: boolean; window: OperatingWindow | null; error?: string } {
  const trimmedDate = dateStr.trim();
  const window = getOperatingHoursForDate(trimmedDate);
  if (!window) {
    return {
      valid: false,
      window: null,
      error: "Please select a valid reservation date.",
    };
  }
  const m = TIME_RE.exec(timeHHMM.trim());
  if (!m) {
    return {
      valid: false,
      window,
      error: "Please enter a valid seating time (HH:MM).",
    };
  }
  const dm = DATE_RE.exec(trimmedDate)!;
  const year = Number(dm[1]);
  const month = Number(dm[2]);
  const day = Number(dm[3]);
  const hour = Number(m[1]);
  const minute = Number(m[2]);

  const todayStr = formatLocalDateStr(now);
  if (trimmedDate < todayStr) {
    return {
      valid: false,
      window,
      error: `${trimmedDate} is in the past. Please choose today (${todayStr}) or a future date.`,
    };
  }
  const selected = new Date(year, month - 1, day, hour, minute, 0, 0);
  if (trimmedDate === todayStr && selected.getTime() < now.getTime()) {
    return {
      valid: false,
      window,
      error: `${formatTime12h(timeHHMM)} on ${trimmedDate} has already passed. Please choose an upcoming seating time.`,
    };
  }

  const mins = hour * 60 + minute;
  if (mins < window.openMinutes || mins > window.closeMinutes) {
    return {
      valid: false,
      window,
      error: `${formatTime12h(timeHHMM)} is outside ${window.dayGroupLabel} dining hours (${window.hoursLabel}). Please choose a time within restaurant hours.`,
    };
  }
  return { valid: true, window };
}
