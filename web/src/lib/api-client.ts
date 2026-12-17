import { getActiveLocale } from "@/i18n";

export interface FieldErrorDetail {
  field: string;
  tag: string;
  param?: string;
}

export interface ApiErrorPayload {
  code?: string;
  message?: string;
  details?: FieldErrorDetail[];
}

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly details: FieldErrorDetail[];
  readonly requestId: string | null;

  constructor(params: {
    status: number;
    code: string;
    message: string;
    details?: FieldErrorDetail[];
    requestId?: string | null;
  }) {
    super(params.message);
    this.name = "ApiError";
    this.status = params.status;
    this.code = params.code;
    this.details = params.details ?? [];
    this.requestId = params.requestId ?? null;
  }

  getFieldErrors(): Record<string, FieldErrorDetail> {
    const map: Record<string, FieldErrorDetail> = {};
    for (const detail of this.details) {
      if (!(detail.field in map)) {
        map[detail.field] = detail;
      }
    }
    return map;
  }
}

export function isApiError(err: unknown): err is ApiError {
  return err instanceof ApiError;
}

export interface RefreshedSessionPayload {
  access_token: string;
  expires_in: number;
  user: {
    id: string;
    email: string;
    display_name: string;
    role: "user" | "admin";
    created_at: string;
    updated_at: string;
  };
}

interface ApiClientConfig {
  baseUrl: string;
  getLocale: () => string;
  fetchImpl: typeof fetch;
  onSessionRefreshed?: (session: RefreshedSessionPayload) => void;
  onSessionExpired?: () => void;
}

const DEFAULT_BASE_URL = (import.meta.env.VITE_API_BASE_URL ?? "/api/v1").replace(/\/+$/, "");

const NON_REFRESHABLE_PATHS = new Set(["/auth/login", "/auth/register", "/auth/refresh"]);

// Access JWT is kept strictly in module memory and never persisted to localStorage.
let memoryAccessToken: string | null = null;
let inflightRefreshPromise: Promise<RefreshedSessionPayload> | null = null;

const clientConfig: ApiClientConfig = {
  baseUrl: DEFAULT_BASE_URL,
  getLocale: getActiveLocale,
  fetchImpl: (...args) => globalThis.fetch(...args),
};

export function getAccessToken(): string | null {
  return memoryAccessToken;
}

export function setAccessToken(token: string | null): void {
  memoryAccessToken = token && token.trim() !== "" ? token : null;
}

export function clearAccessToken(): void {
  memoryAccessToken = null;
}

export function configureApiClient(partial: Partial<ApiClientConfig>): void {
  if (partial.baseUrl !== undefined) {
    clientConfig.baseUrl = partial.baseUrl.replace(/\/+$/, "");
  }
  const { baseUrl: _ignored, ...rest } = partial;
  Object.assign(clientConfig, rest);
}

export function resetApiClientForTests(): void {
  memoryAccessToken = null;
  inflightRefreshPromise = null;
  clientConfig.baseUrl = DEFAULT_BASE_URL;
  clientConfig.getLocale = getActiveLocale;
  clientConfig.fetchImpl = (...args) => globalThis.fetch(...args);
  clientConfig.onSessionRefreshed = undefined;
  clientConfig.onSessionExpired = undefined;
}

export interface RequestOptions extends Omit<RequestInit, "body"> {
  body?: unknown;
  skipAuthRefresh?: boolean;
  query?: Record<string, string | number | boolean | undefined | null>;
}

function normalizeRelativePath(path: string): string {
  const clean = stripQuery(path);
  return clean.startsWith("/") ? clean : `/${clean}`;
}

function resolveEndpointUrl(path: string): string {
  if (/^https?:\/\//i.test(path)) {
    return path;
  }
  const normalized = path.startsWith("/") ? path : `/${path}`;
  return `${clientConfig.baseUrl}${normalized}`;
}

function buildUrl(path: string, query?: RequestOptions["query"]): string {
  const fullPath = resolveEndpointUrl(path);
  if (!query) {
    return fullPath;
  }
  const params = new URLSearchParams();
  for (const [k, v] of Object.entries(query)) {
    if (v !== undefined && v !== null && v !== "") {
      params.set(k, String(v));
    }
  }
  const qs = params.toString();
  if (!qs) {
    return fullPath;
  }
  return fullPath.includes("?") ? `${fullPath}&${qs}` : `${fullPath}?${qs}`;
}

function stripQuery(path: string): string {
  const idx = path.indexOf("?");
  return idx >= 0 ? path.slice(0, idx) : path;
}

async function parseErrorResponse(res: Response): Promise<ApiError> {
  const requestId = res.headers.get("X-Request-ID");
  let payload: ApiErrorPayload | null = null;
  try {
    const text = await res.text();
    if (text) {
      payload = JSON.parse(text) as ApiErrorPayload;
    }
  } catch {
    payload = null;
  }

  return new ApiError({
    status: res.status,
    code: payload?.code || (res.status >= 500 ? "INTERNAL_ERROR" : "BAD_REQUEST"),
    message: payload?.message || res.statusText || "Request failed",
    details: payload?.details,
    requestId,
  });
}

async function performRawFetch(path: string, options: RequestOptions): Promise<Response> {
  const headers = new Headers(options.headers);
  if (!headers.has("Accept-Language")) {
    headers.set("Accept-Language", clientConfig.getLocale());
  }
  if (memoryAccessToken && !headers.has("Authorization")) {
    headers.set("Authorization", `Bearer ${memoryAccessToken}`);
  }

  let body: BodyInit | undefined;
  if (options.body !== undefined) {
    if (options.body instanceof FormData || typeof options.body === "string") {
      body = options.body;
    } else {
      if (!headers.has("Content-Type")) {
        headers.set("Content-Type", "application/json");
      }
      body = JSON.stringify(options.body);
    }
  }

  const url = buildUrl(path, options.query);
  try {
    return await clientConfig.fetchImpl(url, {
      ...options,
      headers,
      body,
      credentials: "include",
    });
  } catch (err) {
    throw new ApiError({
      status: 0,
      code: "NETWORK_ERROR",
      message: err instanceof Error ? err.message : "Network request failed",
      requestId: null,
    });
  }
}

// Single-Flight refresh lock guarantees concurrent 401 responses trigger at most one
// POST /auth/refresh request before replaying queued callers.
export async function refreshAccessTokenSingleFlight(): Promise<RefreshedSessionPayload> {
  if (inflightRefreshPromise) {
    return inflightRefreshPromise;
  }

  inflightRefreshPromise = (async () => {
    const res = await performRawFetch("/auth/refresh", {
      method: "POST",
      skipAuthRefresh: true,
    });

    if (!res.ok) {
      clearAccessToken();
      clientConfig.onSessionExpired?.();
      throw await parseErrorResponse(res);
    }

    const session = (await res.json()) as RefreshedSessionPayload;
    setAccessToken(session.access_token);
    clientConfig.onSessionRefreshed?.(session);
    return session;
  })().finally(() => {
    inflightRefreshPromise = null;
  });

  return inflightRefreshPromise;
}

async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const res = await performRawFetch(path, options);
  const cleanPath = normalizeRelativePath(path);

  if (res.status === 401 && !options.skipAuthRefresh && !NON_REFRESHABLE_PATHS.has(cleanPath)) {
    await refreshAccessTokenSingleFlight();
    const retryRes = await performRawFetch(path, { ...options, skipAuthRefresh: true });
    if (!retryRes.ok) {
      throw await parseErrorResponse(retryRes);
    }
    if (retryRes.status === 204) {
      return undefined as T;
    }
    return (await retryRes.json()) as T;
  }

  if (!res.ok) {
    throw await parseErrorResponse(res);
  }

  if (res.status === 204) {
    return undefined as T;
  }

  return (await res.json()) as T;
}

export const apiClient = {
  get: <T>(path: string, options?: Omit<RequestOptions, "method" | "body">) =>
    request<T>(path, { ...options, method: "GET" }),
  post: <T>(path: string, body?: unknown, options?: Omit<RequestOptions, "method" | "body">) =>
    request<T>(path, { ...options, method: "POST", body }),
  patch: <T>(path: string, body?: unknown, options?: Omit<RequestOptions, "method" | "body">) =>
    request<T>(path, { ...options, method: "PATCH", body }),
  delete: <T = void>(path: string, options?: Omit<RequestOptions, "method" | "body">) =>
    request<T>(path, { ...options, method: "DELETE" }),
};
