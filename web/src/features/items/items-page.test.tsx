import { QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import "@/i18n";
import { ItemsPage } from "@/features/items/items-page";
import { setAppLocale } from "@/i18n";
import { configureApiClient, resetApiClientForTests, setAccessToken } from "@/lib/api-client";
import { createQueryClient } from "@/lib/query-client";

function renderItemsPage() {
  const qc = createQueryClient();
  return render(
    <QueryClientProvider client={qc}>
      <ItemsPage />
    </QueryClientProvider>,
  );
}

describe("ItemsPage component", () => {
  afterEach(() => {
    resetApiClientForTests();
    vi.restoreAllMocks();
  });

  it("loads items list and creates a new item via dialog", async () => {
    await setAppLocale("en-US");
    setAccessToken("test-token");

    const itemsStore = [
      {
        id: "item-1",
        owner_id: "user-1",
        title: "Existing Spec",
        description: "Initial sample",
        status: "active",
        created_at: "2026-12-17T02:00:00Z",
        updated_at: "2026-12-17T02:00:00Z",
      },
    ];

    const mockFetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.startsWith("/api/v1/items") && (!init?.method || init.method === "GET")) {
        return new Response(
          JSON.stringify({
            items: itemsStore,
            pagination: { total: itemsStore.length, page: 1, page_size: 10 },
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      if (url === "/api/v1/items" && init?.method === "POST") {
        const body = JSON.parse(String(init.body)) as {
          title: string;
          description: string;
          status: string;
        };
        const created = {
          id: "item-2",
          owner_id: "user-1",
          title: body.title,
          description: body.description,
          status: body.status,
          created_at: "2026-12-17T03:00:00Z",
          updated_at: "2026-12-17T03:00:00Z",
        };
        itemsStore.unshift(created);
        return new Response(JSON.stringify(created), {
          status: 201,
          headers: { "Content-Type": "application/json" },
        });
      }
      return new Response("{}", { status: 404 });
    });

    configureApiClient({ fetchImpl: mockFetch as typeof fetch });
    renderItemsPage();

    expect(await screen.findByText("Existing Spec")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "New Item" }));
    fireEvent.change(screen.getByLabelText("Title"), { target: { value: "Created From Test" } });
    fireEvent.change(screen.getByLabelText("Description"), {
      target: { value: "Testing dialog flow" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      expect(screen.getByText("Created From Test")).toBeInTheDocument();
    });
  });
});
