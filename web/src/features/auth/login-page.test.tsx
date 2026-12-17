import { QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";

import "@/i18n";
import { ThemeProvider } from "@/components/theme-provider";
import { AuthProvider } from "@/features/auth/auth-context";
import { LoginPage } from "@/features/auth/login-page";
import { setAppLocale } from "@/i18n";
import enUS from "@/i18n/locales/en-US.json";
import zhCN from "@/i18n/locales/zh-CN.json";
import { configureApiClient, resetApiClientForTests } from "@/lib/api-client";
import { createQueryClient } from "@/lib/query-client";

function renderLoginApp() {
  const qc = createQueryClient();
  return render(
    <ThemeProvider>
      <QueryClientProvider client={qc}>
        <AuthProvider>
          <MemoryRouter initialEntries={["/login"]}>
            <Routes>
              <Route path="/login" element={<LoginPage />} />
              <Route path="/items" element={<div>Items Workspace</div>} />
            </Routes>
          </MemoryRouter>
        </AuthProvider>
      </QueryClientProvider>
    </ThemeProvider>,
  );
}

describe("LoginPage component", () => {
  afterEach(() => {
    resetApiClientForTests();
    vi.restoreAllMocks();
  });

  it("renders inline field validation errors and switches between Chinese and English", async () => {
    await setAppLocale("en-US");

    const mockFetch = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input);
      if (url === "/api/v1/auth/refresh") {
        return new Response(
          JSON.stringify({ code: "AUTH_REFRESH_INVALID", message: "no cookie" }),
          {
            status: 401,
            headers: { "Content-Type": "application/json", "X-Request-ID": "req-boot" },
          },
        );
      }
      if (url === "/api/v1/auth/login") {
        return new Response(
          JSON.stringify({
            code: "VALIDATION_FAILED",
            message: "validation failed",
            details: [{ field: "password", tag: "min", param: "8" }],
          }),
          {
            status: 422,
            headers: { "Content-Type": "application/json", "X-Request-ID": "req-val" },
          },
        );
      }
      return new Response("{}", { status: 404 });
    });

    configureApiClient({ fetchImpl: mockFetch as typeof fetch });
    renderLoginApp();

    expect(await screen.findByText(enUS.auth.loginTitle)).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("Email"), { target: { value: "alice@example.com" } });
    fireEvent.change(screen.getByLabelText("Password"), { target: { value: "123" } });
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));

    expect(await screen.findByText("Must be at least 8 characters")).toBeInTheDocument();

    // Toggle UI language to Chinese and verify instant re-render.
    fireEvent.click(screen.getByRole("button", { name: "Language" }));
    expect(await screen.findByText(zhCN.auth.loginTitle)).toBeInTheDocument();
  });

  it("navigates to /items after successful login", async () => {
    await setAppLocale("en-US");

    const mockFetch = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input);
      if (url === "/api/v1/auth/refresh") {
        return new Response(JSON.stringify({ code: "AUTH_REFRESH_INVALID" }), { status: 401 });
      }
      if (url === "/api/v1/auth/login") {
        return new Response(
          JSON.stringify({
            access_token: "fresh-jwt",
            expires_in: 900,
            user: {
              id: "u1",
              email: "alice@example.com",
              display_name: "Alice",
              role: "user",
              created_at: "2026-12-17T00:00:00Z",
              updated_at: "2026-12-17T00:00:00Z",
            },
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      return new Response("{}", { status: 404 });
    });

    configureApiClient({ fetchImpl: mockFetch as typeof fetch });
    renderLoginApp();

    fireEvent.change(screen.getByLabelText("Email"), { target: { value: "alice@example.com" } });
    fireEvent.change(screen.getByLabelText("Password"), { target: { value: "Password!123" } });
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));

    await waitFor(() => {
      expect(screen.getByText("Items Workspace")).toBeInTheDocument();
    });
  });
});
