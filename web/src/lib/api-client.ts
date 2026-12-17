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

let accessToken: string | null = null
let refreshPromise: Promise<string | null> | null = null

export function setAccessToken(token: string | null) {
  accessToken = token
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

export async function refreshAccessToken(): Promise<string | null> {
  if (refreshPromise) {
    return refreshPromise
  }

  refreshPromise = (async () => {
    try {
      const res = await fetch(`${BASE_URL}/auth/refresh`, {
        method: 'POST',
        credentials: 'include',
        headers: {
          'Accept-Language': getActiveLocale(),
        },
      })
      if (!res.ok) {
        accessToken = null
        return null
      }
      const data = (await res.json()) as { access_token?: string }
      accessToken = data.access_token ?? null
      return accessToken
    } catch {
      accessToken = null
      return null
    } finally {
      refreshPromise = null
    }
  })()

  return refreshPromise
}

export async function apiRequest<T>(
  path: string,
  options: RequestInit & { skipAuthRefresh?: boolean } = {}
): Promise<T> {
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

  let res = await fetch(`${BASE_URL}${path}`, {
    ...rest,
    credentials: 'include',
    headers: buildHeaders(accessToken),
  })

  if (res.status === 401 && !skipAuthRefresh && !path.startsWith('/auth/')) {
    const newToken = await refreshAccessToken()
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

  if (res.status === 204) {
    return undefined as T
  }

  return (await res.json()) as T
}
