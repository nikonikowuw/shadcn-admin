import { getActiveLocale } from '@/i18n'

export interface FieldErrorDetail {
  field: string
  tag: string
  param?: string
  message?: string
}

export interface ApiErrorPayload {
  code: string
  message: string
  details?: FieldErrorDetail[]
}

export interface MenuNode {
  id: string
  parent_id?: string | null
  code: string
  name: string
  path: string
  icon: string
  sort_order: number
  children: MenuNode[]
}

export interface ApiUser {
  id: string
  email: string
  display_name: string
  role: string
  avatar_file_id?: string | null
  avatar_url?: string
  roles?: string[]
  permissions?: string[]
  menus?: MenuNode[]
  session_ttl_display?: string
  created_at?: string
  updated_at?: string
}

export interface RefreshSessionResult {
  accessToken: string
  user: ApiUser | null
}

export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly details: FieldErrorDetail[]
  readonly requestId?: string
  readonly retryAfter?: string

  constructor(
    status: number,
    payload: ApiErrorPayload,
    requestId?: string,
    retryAfter?: string
  ) {
    super(payload.message || payload.code || 'Request failed')
    this.name = 'ApiError'
    this.status = status
    this.code = payload.code || 'INTERNAL_ERROR'
    this.details = payload.details ?? []
    this.requestId = requestId
    this.retryAfter = retryAfter
  }

  getFieldErrors(): Record<string, FieldErrorDetail> {
    const out: Record<string, FieldErrorDetail> = {}
    for (const detail of this.details) {
      if (detail.field && !out[detail.field]) {
        out[detail.field] = detail
      }
    }
    return out
  }
}

export function isApiError(err: unknown): err is ApiError {
  return err instanceof ApiError
}

export function isAbortedRequest(err: unknown): boolean {
  if (err instanceof DOMException && err.name === 'AbortError') return true
  if (!isApiError(err)) return false
  const generation = unauthorizedRequestSessions.get(err)
  return generation !== undefined && generation !== sessionGeneration
}

const BASE_URL = (import.meta.env.VITE_API_BASE_URL || '/api/v1').replace(
  /\/+$/,
  ''
)

const REFRESH_LOCK_NAME = 'tianshu-auth-refresh'
const AUTH_CHANNEL_NAME = 'tianshu-auth'
const REFRESH_STALE_CODE = 'AUTH_REFRESH_STALE'
const STALE_RETRY_DELAYS_MS = [150, 300, 500] as const
const AUTH_REFRESH_EXEMPT_PATHS = new Set([
  '/auth/login',
  '/auth/register',
  '/auth/refresh',
  '/auth/logout',
  '/auth/setup-status',
  '/auth/setup',
  '/auth/oauth/providers',
])

type AuthSessionMessageHandler = (session: RefreshSessionResult | null) => void

type AuthChannelMessage =
  | {
      type: 'session'
      accessToken: string
      user: ApiUser | null
    }
  | { type: 'logout' }

let accessToken: string | null = null
let refreshPromise: Promise<RefreshSessionResult | null> | null = null
let lastSession: RefreshSessionResult | null = null
let authStateVersion = 0
// 同一账号刷新不影响已发出的请求；切换会话则使旧请求失效。
let sessionGeneration = 0
// 调用方可能在新会话建立后才处理旧请求的 401。
const unauthorizedRequestSessions = new WeakMap<ApiError, number>()
let authChannel: BroadcastChannel | null = null
let authSessionMessageHandler: AuthSessionMessageHandler | null = null

function isApiUser(value: unknown): value is ApiUser {
  if (!value || typeof value !== 'object') return false
  const candidate = value as Partial<Record<keyof ApiUser, unknown>>
  return (
    typeof candidate.id === 'string' &&
    typeof candidate.email === 'string' &&
    typeof candidate.display_name === 'string' &&
    typeof candidate.role === 'string'
  )
}

function ensureAuthChannel(): BroadcastChannel | null {
  if (typeof BroadcastChannel === 'undefined') return null
  if (authChannel) return authChannel
  try {
    const channel = new BroadcastChannel(AUTH_CHANNEL_NAME)
    channel.onmessage = (event: MessageEvent<AuthChannelMessage>) => {
      const data = event.data
      if (!data || typeof data !== 'object') return
      if (data.type === 'logout') {
        sessionGeneration += 1
        clearSession(false)
        authSessionMessageHandler?.(null)
        return
      }
      if (
        data.type !== 'session' ||
        typeof data.accessToken !== 'string' ||
        data.accessToken.length === 0
      ) {
        return
      }
      // Another tab just refreshed or changed accounts; adopt its token for replay.
      const user = isApiUser(data.user) ? data.user : null
      if (user?.id !== lastSession?.user?.id) sessionGeneration += 1
      accessToken = data.accessToken
      lastSession = { accessToken: data.accessToken, user }
      authStateVersion += 1
      authSessionMessageHandler?.(lastSession)
    }
    authChannel = channel
    return channel
  } catch {
    return null
  }
}

function broadcastSession(session: RefreshSessionResult) {
  const channel = ensureAuthChannel()
  if (!channel) return
  try {
    channel.postMessage({
      type: 'session',
      accessToken: session.accessToken,
      user: session.user,
    } satisfies AuthChannelMessage)
  } catch {
    // Ignore broadcast failures (e.g. channel closed by the browser).
  }
}

function broadcastLogout() {
  const channel = ensureAuthChannel()
  if (!channel) return
  try {
    channel.postMessage({ type: 'logout' } satisfies AuthChannelMessage)
  } catch {
    // Ignore broadcast failures (e.g. channel closed by the browser).
  }
}

export function setAuthSessionMessageHandler(
  handler: AuthSessionMessageHandler | null
) {
  authSessionMessageHandler = handler
}

function sessionForToken(token: string): RefreshSessionResult {
  if (lastSession && lastSession.accessToken === token) {
    return lastSession
  }
  return { accessToken: token, user: null }
}

function applySession(session: RefreshSessionResult) {
  accessToken = session.accessToken
  lastSession = session
  authStateVersion += 1
  broadcastSession(session)
}

function clearSession(broadcast = true) {
  accessToken = null
  lastSession = null
  authStateVersion += 1
  if (broadcast) broadcastLogout()
}

export function setAuthSession(session: RefreshSessionResult) {
  sessionGeneration += 1
  applySession(session)
}

export function clearAuthSession() {
  sessionGeneration += 1
  clearSession()
}

export function setAccessToken(token: string | null) {
  accessToken = token
  lastSession = null
  authStateVersion += 1
}

export function getAccessToken(): string | null {
  return accessToken
}

async function parseError(res: Response): Promise<ApiError> {
  const requestId = res.headers.get('X-Request-ID') || undefined
  const retryAfter = res.headers.get('Retry-After') ?? undefined
  try {
    const data = (await res.json()) as Partial<ApiErrorPayload>
    return new ApiError(
      res.status,
      {
        code: data.code || 'INTERNAL_ERROR',
        message: data.message || res.statusText || 'Request failed',
        details: Array.isArray(data.details) ? data.details : [],
      },
      requestId,
      retryAfter
    )
  } catch {
    return new ApiError(
      res.status,
      {
        code: 'INTERNAL_ERROR',
        message: res.statusText || 'Request failed',
      },
      requestId,
      retryAfter
    )
  }
}

function delay(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms))
}

type RefreshAttemptOutcome =
  | { kind: 'ok'; session: RefreshSessionResult }
  | { kind: 'invalid' }
  | { kind: 'stale'; error: ApiError }
  | { kind: 'failed'; error: unknown }

async function requestRefreshOnce(): Promise<RefreshAttemptOutcome> {
  try {
    const res = await fetch(`${BASE_URL}/auth/refresh`, {
      method: 'POST',
      credentials: 'include',
      headers: {
        'Accept-Language': getActiveLocale(),
      },
    })
    if (!res.ok) {
      const error = await parseError(res)
      if (res.status !== 401) return { kind: 'failed', error }
      switch (error.code) {
        case REFRESH_STALE_CODE:
          return { kind: 'stale', error }
        case 'AUTH_REFRESH_INVALID':
        case 'AUTH_REFRESH_REUSED':
          return { kind: 'invalid' }
        default:
          // 非认证模块的 401（如代理错误）不能证明刷新凭据无效。
          return {
            kind: 'failed',
            error: new ApiError(502, error, error.requestId, error.retryAfter),
          }
      }
    }

    const data = (await res.json()) as {
      access_token?: unknown
      user?: unknown
    } | null
    const token = data?.access_token
    if (typeof token !== 'string' || !token || !isApiUser(data?.user)) {
      throw new Error('Invalid session refresh response')
    }
    return { kind: 'ok', session: { accessToken: token, user: data.user } }
  } catch (error) {
    return { kind: 'failed', error }
  }
}

/**
 * Refresh the session with the HttpOnly cookie. A concurrent rotation in another
 * tab can surface as AUTH_REFRESH_STALE; retry a few times with the latest cookie.
 */
async function runRefreshWithRetry(
  versionBeforeRefresh: number
): Promise<RefreshSessionResult | null> {
  for (let attempt = 0; ; attempt++) {
    if (authStateVersion !== versionBeforeRefresh) {
      return accessToken ? sessionForToken(accessToken) : null
    }

    const outcome = await requestRefreshOnce()
    if (authStateVersion !== versionBeforeRefresh) {
      return accessToken ? sessionForToken(accessToken) : null
    }
    switch (outcome.kind) {
      case 'ok':
        if (
          lastSession?.user &&
          lastSession.user.id !== outcome.session.user?.id
        ) {
          sessionGeneration += 1
        }
        applySession(outcome.session)
        authSessionMessageHandler?.(outcome.session)
        return outcome.session
      case 'invalid':
        clearSession(accessToken !== null)
        return null
      case 'failed':
        throw outcome.error
      case 'stale': {
        const delayMs = STALE_RETRY_DELAYS_MS[attempt]
        if (delayMs !== undefined) {
          await delay(delayMs)
          continue
        }
        // A stale refresh only means the new cookie has not arrived yet.
        throw new ApiError(503, outcome.error, outcome.error.requestId)
      }
    }
  }
}

function hasWebLocks(): boolean {
  return (
    typeof navigator !== 'undefined' &&
    typeof navigator.locks?.request === 'function'
  )
}

export async function refreshSession(): Promise<RefreshSessionResult | null> {
  // Subscribe before taking the lock so a refresh broadcast from another tab can
  // be observed while this one is queued.
  ensureAuthChannel()
  if (refreshPromise) return refreshPromise
  const versionBeforeRefresh = authStateVersion
  const refresh = () => runRefreshWithRetry(versionBeforeRefresh)
  // Coalesce local callers even when a transient failure leaves auth unchanged.
  refreshPromise = (
    hasWebLocks()
      ? navigator.locks.request(REFRESH_LOCK_NAME, refresh)
      : refresh()
  ).finally(() => {
    refreshPromise = null
  })
  return refreshPromise
}

export async function refreshAccessToken(): Promise<string | null> {
  const session = await refreshSession()
  return session?.accessToken ?? null
}

function isAuthRefreshExemptPath(path: string): boolean {
  const requestPath = path.split('?', 1)[0].replace(/\/+$/, '')
  return (
    AUTH_REFRESH_EXEMPT_PATHS.has(requestPath) ||
    /^\/auth\/oauth\/[^/]+\/(?:start|callback)$/.test(requestPath)
  )
}

type RequestOptions = RequestInit & { skipAuthRefresh?: boolean }

async function fetchApi(path: string, options: RequestOptions) {
  const { skipAuthRefresh = false, headers, ...rest } = options

  const buildHeaders = (token: string | null): Headers => {
    const h = new Headers(headers)
    if (!h.has('Accept-Language')) {
      h.set('Accept-Language', getActiveLocale())
    }
    if (
      !h.has('Content-Type') &&
      rest.body &&
      !(rest.body instanceof FormData)
    ) {
      h.set('Content-Type', 'application/json')
    }
    if (token) {
      h.set('Authorization', `Bearer ${token}`)
    }
    return h
  }

  const mayRefresh = !skipAuthRefresh && !isAuthRefreshExemptPath(path)
  const generationUsed = sessionGeneration
  const assertCurrentSession = () => {
    rest.signal?.throwIfAborted()
    if (mayRefresh && generationUsed !== sessionGeneration) {
      throw new DOMException(
        'Request belongs to a previous session',
        'AbortError'
      )
    }
  }
  const tokenUsed = accessToken
  const send = (token: string | null) =>
    fetch(`${BASE_URL}${path}`, {
      ...rest,
      credentials: 'include',
      headers: buildHeaders(token),
    })

  let res = await send(tokenUsed)
  assertCurrentSession()
  if (res.status === 401 && mayRefresh) {
    // A refresh failure is not the original 401; callers must not expire the
    // session when the refresh endpoint could not determine its validity.
    const newToken =
      accessToken !== tokenUsed
        ? accessToken
        : (await refreshSession())?.accessToken
    assertCurrentSession()
    if (newToken) {
      res = await send(newToken)
      assertCurrentSession()
    }
  }

  if (!res.ok) {
    const error = await parseError(res)
    assertCurrentSession()
    if (error.status === 401 && mayRefresh) {
      unauthorizedRequestSessions.set(error, generationUsed)
    }
    throw error
  }

  return { res, assertCurrentSession }
}

export async function apiFetchResponse(
  path: string,
  options: RequestOptions = {}
): Promise<Response> {
  const { res, assertCurrentSession } = await fetchApi(path, options)
  assertCurrentSession()
  return res
}

export async function apiRequest<T>(
  path: string,
  options: RequestOptions = {}
): Promise<T> {
  const { res, assertCurrentSession } = await fetchApi(path, options)
  try {
    return res.status === 204 ? (undefined as T) : ((await res.json()) as T)
  } finally {
    assertCurrentSession()
  }
}

type SaveFileWritable = {
  write: (chunk: Uint8Array) => Promise<void>
  close: () => Promise<void>
  abort?: () => Promise<void>
}

type SaveFileHandle = {
  createWritable: () => Promise<SaveFileWritable>
}

type SaveFilePickerWindow = Window & {
  showSaveFilePicker?: (options?: {
    suggestedName?: string
  }) => Promise<SaveFileHandle>
}

export async function downloadApiFile(
  path: string,
  fallbackFilename: string
): Promise<void> {
  const picker =
    typeof window !== 'undefined'
      ? (window as SaveFilePickerWindow).showSaveFilePicker
      : undefined

  // Request the save handle while the click user gesture is still active so large
  // downloads stream straight to disk instead of buffering in tab memory.
  if (typeof picker === 'function') {
    let handle: SaveFileHandle
    try {
      handle = await picker({ suggestedName: fallbackFilename })
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') {
        return
      }
      handle = undefined as unknown as SaveFileHandle
    }
    if (handle) {
      const res = await apiFetchResponse(path, { method: 'GET' })
      if (res.body) {
        const writable = await handle.createWritable()
        const reader = res.body.getReader()
        try {
          for (;;) {
            const { done, value } = await reader.read()
            if (done) break
            await writable.write(value)
          }
          await writable.close()
        } catch (err) {
          await writable.abort?.()
          throw err
        }
        return
      }
      const blob = await res.blob()
      const writable = await handle.createWritable()
      await writable.write(new Uint8Array(await blob.arrayBuffer()))
      await writable.close()
      return
    }
  }

  const res = await apiFetchResponse(path, { method: 'GET' })
  const blob = await res.blob()
  const objectUrl = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = objectUrl
  link.download = fallbackFilename
  document.body.appendChild(link)
  link.click()
  link.remove()
  setTimeout(() => URL.revokeObjectURL(objectUrl), 1000)
}
