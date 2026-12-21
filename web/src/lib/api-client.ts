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

  constructor(status: number, payload: ApiErrorPayload, requestId?: string) {
    super(payload.message || payload.code || 'Request failed')
    this.name = 'ApiError'
    this.status = status
    this.code = payload.code || 'INTERNAL_ERROR'
    this.details = payload.details ?? []
    this.requestId = requestId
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
        accessToken = null
        lastSession = null
        authStateVersion += 1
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
      accessToken = data.accessToken
      lastSession = {
        accessToken: data.accessToken,
        user: isApiUser(data.user) ? data.user : null,
      }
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
  applySession(session)
}

export function clearAuthSession() {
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
  try {
    const data = (await res.json()) as Partial<ApiErrorPayload>
    return new ApiError(
      res.status,
      {
        code: data.code || 'INTERNAL_ERROR',
        message: data.message || res.statusText || 'Request failed',
        details: Array.isArray(data.details) ? data.details : [],
      },
      requestId
    )
  } catch {
    return new ApiError(
      res.status,
      {
        code: 'INTERNAL_ERROR',
        message: res.statusText || 'Request failed',
      },
      requestId
    )
  }
}

function delay(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms))
}

type RefreshAttemptOutcome =
  | { kind: 'ok'; session: RefreshSessionResult }
  | { kind: 'stale' }
  | { kind: 'failed' }

async function requestRefreshOnce(): Promise<RefreshAttemptOutcome> {
  let res: Response
  try {
    res = await fetch(`${BASE_URL}/auth/refresh`, {
      method: 'POST',
      credentials: 'include',
      headers: {
        'Accept-Language': getActiveLocale(),
      },
    })
  } catch {
    return { kind: 'failed' }
  }

  if (!res.ok) {
    if (res.status === 401) {
      try {
        const body = (await res.json()) as { code?: string } | null
        if (body?.code === REFRESH_STALE_CODE) {
          return { kind: 'stale' }
        }
      } catch {
        // Non-JSON error body falls through to a generic failure.
      }
    }
    return { kind: 'failed' }
  }

  try {
    const data = (await res.json()) as {
      access_token?: unknown
      user?: unknown
    } | null
    const token =
      typeof data?.access_token === 'string' ? data.access_token : ''
    if (!token) return { kind: 'failed' }
    return {
      kind: 'ok',
      session: {
        accessToken: token,
        user: isApiUser(data?.user) ? data.user : null,
      },
    }
  } catch {
    return { kind: 'failed' }
  }
}

/**
 * Refresh the session with the HttpOnly cookie. A concurrent rotation in another
 * tab can surface as AUTH_REFRESH_STALE; retry a few times with the latest cookie.
 */
async function runRefreshWithRetry(
  versionBeforeRefresh: number
): Promise<RefreshSessionResult | null> {
  for (let attempt = 0; attempt <= STALE_RETRY_DELAYS_MS.length; attempt++) {
    if (authStateVersion !== versionBeforeRefresh) {
      return accessToken ? sessionForToken(accessToken) : null
    }

    const outcome = await requestRefreshOnce()
    if (authStateVersion !== versionBeforeRefresh) {
      return accessToken ? sessionForToken(accessToken) : null
    }
    if (outcome.kind === 'ok') {
      applySession(outcome.session)
      return outcome.session
    }
    if (outcome.kind === 'stale' && attempt < STALE_RETRY_DELAYS_MS.length) {
      await delay(STALE_RETRY_DELAYS_MS[attempt])
      continue
    }
    break
  }

  if (authStateVersion !== versionBeforeRefresh) {
    return accessToken ? sessionForToken(accessToken) : null
  }
  clearSession(accessToken !== null)
  return null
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
  const versionBeforeRefresh = authStateVersion

  if (!hasWebLocks()) {
    if (refreshPromise) return refreshPromise
    refreshPromise = (async () => {
      // Another local or remote auth change may have completed while we waited.
      if (authStateVersion !== versionBeforeRefresh) {
        return accessToken ? sessionForToken(accessToken) : null
      }
      return runRefreshWithRetry(versionBeforeRefresh)
    })().finally(() => {
      refreshPromise = null
    })
    return refreshPromise
  }

  return navigator.locks.request(REFRESH_LOCK_NAME, async () => {
    // Another tab may have changed the session while we waited for the lock.
    if (authStateVersion !== versionBeforeRefresh) {
      return accessToken ? sessionForToken(accessToken) : null
    }
    return runRefreshWithRetry(versionBeforeRefresh)
  })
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

export async function apiFetchResponse(
  path: string,
  options: RequestInit & { skipAuthRefresh?: boolean } = {}
): Promise<Response> {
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

  // Snapshot the token and user used for this request so a late 401 can adopt a
  // refreshed token from the same account without replaying under another user.
  const tokenUsed = accessToken
  const userIdUsed = lastSession?.user?.id ?? null
  const canAdoptToken = () => {
    const currentUserId = lastSession?.user?.id ?? null
    return userIdUsed === null || currentUserId === userIdUsed
  }
  let res = await fetch(`${BASE_URL}${path}`, {
    ...rest,
    credentials: 'include',
    headers: buildHeaders(tokenUsed),
  })

  if (
    res.status === 401 &&
    !skipAuthRefresh &&
    !isAuthRefreshExemptPath(path)
  ) {
    let newToken: string | null = null
    if (accessToken !== tokenUsed) {
      if (canAdoptToken()) {
        newToken = accessToken
      }
    } else {
      const session = await refreshSession()
      if (canAdoptToken()) {
        newToken =
          session?.accessToken ??
          (accessToken !== tokenUsed ? accessToken : null)
      }
    }

    if (newToken) {
      res = await fetch(`${BASE_URL}${path}`, {
        ...rest,
        credentials: 'include',
        headers: buildHeaders(newToken),
      })
    }
  }

  if (!res.ok) {
    throw await parseError(res)
  }

  return res
}

export async function apiRequest<T>(
  path: string,
  options: RequestInit & { skipAuthRefresh?: boolean } = {}
): Promise<T> {
  const res = await apiFetchResponse(path, options)

  if (res.status === 204) {
    return undefined as T
  }

  return (await res.json()) as T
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
