import { getActiveLocale } from "@/i18n";

export type DateTimeInput = string | Date | number | null | undefined;

export interface FormatDateOptions {
  locale?: string;
  timeZone?: string;
}

function toDate(input: DateTimeInput): Date | null {
  if (input === null || input === undefined || input === "") {
    return null;
  }
  const d = input instanceof Date ? input : new Date(input);
  return Number.isNaN(d.getTime()) ? null : d;
}

// Return the IANA timezone resolved by the user's browser (e.g. "Asia/Shanghai" or "America/New_York").
export function getBrowserTimeZone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";
  } catch {
    return "UTC";
  }
}

// Format a UTC instant in the user's browser timezone and active UI locale.
export function formatDateTime(input: DateTimeInput, opts?: FormatDateOptions): string {
  const d = toDate(input);
  if (!d) {
    return "";
  }
  const locale = opts?.locale ?? getActiveLocale();
  return new Intl.DateTimeFormat(locale, {
    dateStyle: "medium",
    timeStyle: "short",
    ...(opts?.timeZone ? { timeZone: opts.timeZone } : {}),
  }).format(d);
}

// Format only the calendar date in the user's browser timezone and active UI locale.
export function formatDate(input: DateTimeInput, opts?: FormatDateOptions): string {
  const d = toDate(input);
  if (!d) {
    return "";
  }
  const locale = opts?.locale ?? getActiveLocale();
  return new Intl.DateTimeFormat(locale, {
    dateStyle: "medium",
    ...(opts?.timeZone ? { timeZone: opts.timeZone } : {}),
  }).format(d);
}

// Format a relative timestamp (e.g. "3 minutes ago" / "3分钟前") in the active locale.
export function formatRelativeTime(
  input: DateTimeInput,
  opts?: { locale?: string; now?: Date },
): string {
  const d = toDate(input);
  if (!d) {
    return "";
  }
  const locale = opts?.locale ?? getActiveLocale();
  const now = opts?.now ?? new Date();
  const diffSeconds = Math.round((d.getTime() - now.getTime()) / 1000);
  const absSeconds = Math.abs(diffSeconds);

  const rtf = new Intl.RelativeTimeFormat(locale, { numeric: "auto" });
  if (absSeconds < 60) {
    return rtf.format(diffSeconds, "second");
  }
  const diffMinutes = Math.round(diffSeconds / 60);
  if (Math.abs(diffMinutes) < 60) {
    return rtf.format(diffMinutes, "minute");
  }
  const diffHours = Math.round(diffMinutes / 60);
  if (Math.abs(diffHours) < 24) {
    return rtf.format(diffHours, "hour");
  }
  const diffDays = Math.round(diffHours / 24);
  if (Math.abs(diffDays) < 30) {
    return rtf.format(diffDays, "day");
  }
  const diffMonths = Math.round(diffDays / 30);
  if (Math.abs(diffMonths) < 12) {
    return rtf.format(diffMonths, "month");
  }
  return rtf.format(Math.round(diffDays / 365), "year");
}

// Serialize a local Date or timestamp input to a UTC RFC3339/ISO-8601 string for backend APIs.
export function toUtcIsoString(input: Date | string | number): string {
  const d = input instanceof Date ? input : new Date(input);
  if (Number.isNaN(d.getTime())) {
    throw new RangeError("Invalid date input for UTC serialization");
  }
  return d.toISOString();
}
