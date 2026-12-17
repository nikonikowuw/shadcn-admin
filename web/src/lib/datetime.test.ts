import { describe, expect, it } from "vitest";

import {
  formatDate,
  formatDateTime,
  formatRelativeTime,
  getBrowserTimeZone,
  toUtcIsoString,
} from "./datetime";

describe("datetime utilities", () => {
  it("converts UTC RFC3339 timestamps into target browser timezone and locale", () => {
    const utcInstant = "2026-12-17T02:40:00Z";

    const shanghai = formatDateTime(utcInstant, {
      locale: "zh-CN",
      timeZone: "Asia/Shanghai",
    });
    const newYork = formatDateTime(utcInstant, {
      locale: "en-US",
      timeZone: "America/New_York",
    });

    expect(shanghai).toContain("10:40");
    expect(newYork).toContain("9:40");
    expect(shanghai).not.toBe(newYork);

    expect(formatDate(utcInstant, { locale: "en-US", timeZone: "UTC" })).toContain("2026");
  });

  it("formats relative times and handles invalid inputs safely", () => {
    const now = new Date("2026-12-17T10:00:00Z");
    const fiveMinAgo = new Date("2026-12-17T09:55:00Z");

    expect(formatRelativeTime(fiveMinAgo, { locale: "en-US", now })).toContain("5 minutes ago");
    expect(formatRelativeTime(fiveMinAgo, { locale: "zh-CN", now })).toContain("5分钟前");
    expect(formatDateTime(null)).toBe("");
    expect(formatDateTime("not-a-date")).toBe("");
  });

  it("detects runtime timezone and serializes instants to UTC ISO-8601", () => {
    expect(getBrowserTimeZone().length).toBeGreaterThan(0);
    expect(toUtcIsoString("2026-12-17T10:40:00+08:00")).toBe("2026-12-17T02:40:00.000Z");
    expect(() => toUtcIsoString("invalid")).toThrow(RangeError);
  });
});
