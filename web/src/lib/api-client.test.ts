import { afterEach, describe, expect, it, vi } from "vitest";

import {
  ApiError,
  apiClient,
  configureApiClient,
  getAccessToken,
  resetApiClientForTests,
  setAccessToken,
} from "./api-client";

function jsonResponse(body: unknown, status = 200, requestId = "req-1"): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: {
      "Content-Type": "application/json",
      "X-Request-ID": requestId,
    },
  });
}

describe("apiClient Single-Flight 401 refresh lock", () => {
  afterEach(() => {
    resetApiClientForTests();
    vi.restoreAllMocks();
  });

  it("triggers only one refresh call across 5 concurrent 401 responses and replays all 5", async () => {
    setAccessToken("expired-access-token");

    let refreshCount = 0;
    const itemCallTokens: string[] = [];
    const refreshedListener = vi.fn();

    const mockFetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      const headers = new Headers(init?.headers);

      if (url === "/api/v1/auth/refresh") {
        refreshCount += 1;
        // Simulate async network delay while concurrent requests hit 401.
        await new Promise((resolve) => setTimeout(resolve, 15));
        return jsonResponse({
          access_token: "fresh-access-token",
          expires_in: 900,
          user: {
            id: "u1",
            email: "a@example.com",
            display_name: "Alice",
            role: "user",
            created_at: "2026-12-17T00:00:00Z",
            updated_at: "2026-12-17T00:00:00Z",
          },
        });
      }

      const authHeader = headers.get("Authorization");
      itemCallTokens.push(authHeader ?? "");

      if (authHeader === "Bearer expired-access-token") {
        return jsonResponse({ code: "AUTH_TOKEN_EXPIRED", message: "expired" }, 401, "req-401");
      }

      return jsonResponse({ ok: true, token: authHeader }, 200, "req-ok");
    });

    configureApiClient({
      fetchImpl: mockFetch as typeof fetch,
      getLocale: () => "zh-CN",
      onSessionRefreshed: refreshedListener,
    });

    const results = await Promise.all([
      apiClient.get<{ ok: boolean }>("/items/1"),
      apiClient.get<{ ok: boolean }>("/items/2"),
      apiClient.get<{ ok: boolean }>("/items/3"),
      apiClient.get<{ ok: boolean }>("/items/4"),
      apiClient.get<{ ok: boolean }>("/items/5"),
    ]);

    expect(refreshCount).toBe(1);
    expect(refreshedListener).toHaveBeenCalledTimes(1);
    expect(getAccessToken()).toBe("fresh-access-token");
    expect(results).toHaveLength(5);
    expect(results.every((r) => r.ok)).toBe(true);
    expect(itemCallTokens.filter((t) => t === "Bearer fresh-access-token")).toHaveLength(5);
  });

  it("clears token and notifies expiration when refresh fails", async () => {
    setAccessToken("stale-token");
    const expiredListener = vi.fn();

    const mockFetch = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input);
      if (url === "/api/v1/auth/refresh") {
        return jsonResponse({ code: "AUTH_REFRESH_REUSED", message: "reused" }, 401, "req-reused");
      }
      return jsonResponse({ code: "AUTH_TOKEN_EXPIRED", message: "expired" }, 401, "req-401");
    });

    configureApiClient({
      fetchImpl: mockFetch as typeof fetch,
      getLocale: () => "en-US",
      onSessionExpired: expiredListener,
    });

    await expect(
      Promise.all([apiClient.get("/items"), apiClient.get("/auth/me")]),
    ).rejects.toMatchObject({
      status: 401,
      code: "AUTH_REFRESH_REUSED",
      requestId: "req-reused",
    });

    expect(getAccessToken()).toBeNull();
    expect(expiredListener).toHaveBeenCalledTimes(1);
  });

  it("does not trigger refresh recursion on login/refresh 401 and attaches Accept-Language", async () => {
    let seenLang = "";
    const mockFetch = vi.fn(async (_input: RequestInfo | URL, init?: RequestInit) => {
      seenLang = new Headers(init?.headers).get("Accept-Language") ?? "";
      return jsonResponse(
        { code: "AUTH_INVALID_CREDENTIALS", message: "邮箱或密码错误" },
        401,
        "req-login-401",
      );
    });

    configureApiClient({
      fetchImpl: mockFetch as typeof fetch,
      getLocale: () => "zh-CN",
    });

    let caught: unknown;
    try {
      await apiClient.post("/auth/login", { email: "a@b.com", password: "bad" });
    } catch (err) {
      caught = err;
    }

    expect(seenLang).toBe("zh-CN");
    expect(mockFetch).toHaveBeenCalledWith(
      "/api/v1/auth/login",
      expect.objectContaining({ method: "POST" }),
    );
    expect(mockFetch).toHaveBeenCalledTimes(1);
    expect(caught).toBeInstanceOf(ApiError);
    expect((caught as ApiError).requestId).toBe("req-login-401");
    expect((caught as ApiError).code).toBe("AUTH_INVALID_CREDENTIALS");
  });

  it("supports custom baseUrl override via configureApiClient", async () => {
    const mockFetch = vi.fn(async () => jsonResponse({ ok: true }));
    configureApiClient({
      baseUrl: "https://api.example.com/v2/",
      fetchImpl: mockFetch as typeof fetch,
    });

    await apiClient.get("/items");
    expect(mockFetch).toHaveBeenCalledWith(
      "https://api.example.com/v2/items",
      expect.objectContaining({ method: "GET" }),
    );
  });

  it("returns undefined on 204 No Content and parses field validation details", async () => {
    const mockFetch = vi.fn(async (input: RequestInfo | URL) => {
      if (String(input).endsWith("/delete-me")) {
        return new Response(null, { status: 204, headers: { "X-Request-ID": "req-204" } });
      }
      return jsonResponse(
        {
          code: "VALIDATION_FAILED",
          message: "request validation failed",
          details: [{ field: "email", tag: "email" }],
        },
        422,
        "req-422",
      );
    });

    configureApiClient({
      fetchImpl: mockFetch as typeof fetch,
      getLocale: () => "en-US",
    });

    const delRes = await apiClient.delete("/items/delete-me");
    expect(delRes).toBeUndefined();

    await expect(apiClient.post("/items", { title: "" })).rejects.toMatchObject({
      status: 422,
      code: "VALIDATION_FAILED",
      requestId: "req-422",
      details: [{ field: "email", tag: "email" }],
    });
  });
});
