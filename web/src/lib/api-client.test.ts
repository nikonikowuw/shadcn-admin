import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  ApiError,
  apiRequest,
  getAccessToken,
  setAccessToken,
  setAuthSession,
  setAuthSessionMessageHandler,
} from './api-client'
import {
  handleClientError,
  resetSessionExpiredGuard,
  setSessionExpiredHandler,
  shouldRetryQuery,
} from './query-client'

const user = {
  id: 'user-1',
  email: 'one@example.com',
  display_name: 'User One',
  role: 'user',
}

const expiredResponse = () =>
  Response.json(
    { code: 'AUTH_TOKEN_EXPIRED', message: 'expired' },
    { status: 401 }
  )

describe('apiRequest & 401 Single-Flight lock', () => {
  beforeEach(() => {
    setAccessToken(null)
  })

  afterEach(() => {
    setAuthSessionMessageHandler(null)
    setSessionExpiredHandler(null)
    resetSessionExpiredGuard()
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('deduplicates concurrent 401 refresh requests and replays with new token', async () => {
    setAuthSession({ accessToken: 'expired-token', user })
    const onSession = vi.fn()
    setAuthSessionMessageHandler(onSession)
    const refreshedUser = { ...user, permissions: ['user:read'] }

    let refreshCount = 0
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockImplementation(async (input, init) => {
        const url = String(input)
        const headers = new Headers(init?.headers)

        if (url.endsWith('/auth/refresh')) {
          refreshCount += 1
          await Promise.resolve()
          return Response.json({
            access_token: 'fresh-token',
            user: refreshedUser,
          })
        }

        if (headers.get('Authorization') === 'Bearer expired-token') {
          return new Response(
            JSON.stringify({ code: 'AUTH_TOKEN_EXPIRED', message: 'expired' }),
            { status: 401, headers: { 'Content-Type': 'application/json' } }
          )
        }

        return new Response(JSON.stringify({ ok: true, url }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        })
      })

    const [a, b] = await Promise.all([
      apiRequest<{ ok: boolean }>('/items'),
      apiRequest<{ ok: boolean }>('/items?page=2'),
    ])

    expect(a.ok).toBe(true)
    expect(b.ok).toBe(true)
    expect(refreshCount).toBe(1)
    expect(getAccessToken()).toBe('fresh-token')
    expect(onSession).toHaveBeenCalledExactlyOnceWith({
      accessToken: 'fresh-token',
      user: refreshedUser,
    })
    expect(fetchSpy).toHaveBeenCalledTimes(5)
  })

  it.each([
    [
      'network failure',
      () => Promise.reject(new TypeError('network unavailable')),
    ],
    [
      'server failure',
      () => Response.json({ code: 'INTERNAL_ERROR' }, { status: 503 }),
    ],
    [
      'rate limit',
      () => Response.json({ code: 'RATE_LIMITED' }, { status: 429 }),
    ],
    [
      'malformed session',
      () => Response.json({ access_token: 'missing-user' }),
    ],
    [
      'proxy-generated 401',
      () => new Response('<h1>Unauthorized</h1>', { status: 401 }),
    ],
  ])(
    'preserves the session during a transient refresh %s',
    async (_label, fail) => {
      setAuthSession({ accessToken: 'expired-token', user })
      const onExpired = vi.fn()
      setSessionExpiredHandler(onExpired)
      let refreshCount = 0
      const onSession = vi.fn()
      setAuthSessionMessageHandler(onSession)
      vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
        if (String(input).endsWith('/auth/refresh')) {
          if (++refreshCount === 1) return fail()
          return Response.json({ access_token: 'fresh-token', user })
        }
        return new Headers(init?.headers).get('Authorization') ===
          'Bearer fresh-token'
          ? Response.json({ ok: true })
          : expiredResponse()
      })

      const results = await Promise.allSettled([
        apiRequest('/items'),
        apiRequest('/tasks'),
      ])
      for (const result of results) {
        expect(result.status).toBe('rejected')
        if (result.status === 'rejected') handleClientError(result.reason)
      }
      expect(refreshCount).toBe(1)
      expect(getAccessToken()).toBe('expired-token')
      expect(onSession).not.toHaveBeenCalled()
      expect(onExpired).not.toHaveBeenCalled()
      await expect(apiRequest('/items')).resolves.toEqual({ ok: true })
      expect(getAccessToken()).toBe('fresh-token')
    }
  )

  it('preserves the session when all stale refresh retries are exhausted', async () => {
    setAuthSession({ accessToken: 'expired-token', user })
    const onExpired = vi.fn()
    setSessionExpiredHandler(onExpired)
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockImplementation(async (input) =>
        String(input).endsWith('/auth/refresh')
          ? Response.json({ code: 'AUTH_REFRESH_STALE' }, { status: 401 })
          : expiredResponse()
      )

    const error = await apiRequest('/items').catch((error: unknown) => error)
    expect(error).toMatchObject({ status: 503, code: 'AUTH_REFRESH_STALE' })
    handleClientError(error)
    expect(getAccessToken()).toBe('expired-token')
    expect(fetchSpy).toHaveBeenCalledTimes(5)
    expect(onExpired).not.toHaveBeenCalled()
  })

  it.each(['AUTH_REFRESH_INVALID', 'AUTH_REFRESH_REUSED'])(
    'expires only the session that received a definitive %s refresh rejection',
    async (code) => {
      setAuthSession({ accessToken: 'expired-token', user })
      const onExpired = vi.fn()
      setSessionExpiredHandler(onExpired)
      vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) =>
        String(input).endsWith('/auth/refresh')
          ? Response.json({ code }, { status: 401 })
          : expiredResponse()
      )

      const error = await apiRequest('/items').catch((error: unknown) => error)
      expect(getAccessToken()).toBeNull()
      expect(error).toMatchObject({ status: 401 })
      handleClientError(error)
      expect(onExpired).toHaveBeenCalledOnce()

      resetSessionExpiredGuard()
      setAuthSession({ accessToken: 'new-session', user })
      handleClientError(error)
      expect(onExpired).toHaveBeenCalledOnce()
      expect(getAccessToken()).toBe('new-session')
    }
  )

  it('discards successful JSON when the account changes before the body completes', async () => {
    setAuthSession({ accessToken: 'first-session', user })
    let finishBody!: (value: { items: string[] }) => void
    const body = new Promise<{ items: string[] }>((resolve) => {
      finishBody = resolve
    })
    const response = new Response(null, { status: 200 })
    const readBody = vi.spyOn(response, 'json').mockReturnValue(body)
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(response)

    const request = apiRequest('/items')
    await vi.waitFor(() => expect(readBody).toHaveBeenCalledOnce())
    setAuthSession({
      accessToken: 'new-session',
      user: { ...user, id: 'user-2' },
    })
    finishBody({ items: ['previous-account-data'] })

    await expect(request).rejects.toMatchObject({ name: 'AbortError' })
    expect(fetchSpy).toHaveBeenCalledOnce()
  })

  it('extracts code, details, and X-Request-ID into ApiError', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(
        JSON.stringify({
          code: 'VALIDATION_FAILED',
          message: 'request validation failed',
          details: [{ field: 'title', tag: 'required' }],
        }),
        {
          status: 422,
          headers: {
            'Content-Type': 'application/json',
            'X-Request-ID': 'req-abc-999',
            'Retry-After': '2',
          },
        }
      )
    )

    await expect(
      apiRequest('/items', { method: 'POST', body: '{}' })
    ).rejects.toMatchObject({
      name: 'ApiError',
      status: 422,
      code: 'VALIDATION_FAILED',
      requestId: 'req-abc-999',
      retryAfter: '2',
      details: [{ field: 'title', tag: 'required' }],
    } satisfies Partial<ApiError>)
  })

  it.each(['/auth/me', '/auth/sessions', '/auth/oauth/admin/providers'])(
    'refreshes a protected %s request after 401',
    async (path) => {
      setAccessToken('expired-token')
      const fetchSpy = vi
        .spyOn(globalThis, 'fetch')
        .mockImplementation(async (input, init) => {
          const url = String(input)
          const authorization = new Headers(init?.headers).get('Authorization')

          if (url.endsWith('/auth/refresh')) {
            return new Response(
              JSON.stringify({
                access_token: 'fresh-token',
                user: {
                  id: 'user-1',
                  email: 'user@example.com',
                  display_name: 'User',
                  role: 'admin',
                },
              }),
              { status: 200, headers: { 'Content-Type': 'application/json' } }
            )
          }
          if (authorization === 'Bearer fresh-token') {
            return new Response(JSON.stringify({ ok: true }), {
              status: 200,
              headers: { 'Content-Type': 'application/json' },
            })
          }
          return new Response(
            JSON.stringify({ code: 'AUTH_TOKEN_EXPIRED', message: 'expired' }),
            { status: 401, headers: { 'Content-Type': 'application/json' } }
          )
        })

      await expect(apiRequest(path)).resolves.toEqual({ ok: true })
      expect(fetchSpy).toHaveBeenCalledTimes(3)
      expect(getAccessToken()).toBe('fresh-token')
    }
  )

  it.each([
    '/auth/login',
    '/auth/register',
    '/auth/refresh',
    '/auth/logout',
    '/auth/setup-status',
    '/auth/setup',
    '/auth/oauth/providers',
    '/auth/oauth/google/start?redirect=%2Ftasks',
    '/auth/oauth/google/callback?code=abc',
  ])('does not trigger recursive refresh on %s 401 responses', async (path) => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(
        JSON.stringify({
          code: 'AUTH_INVALID_CREDENTIALS',
          message: 'Authentication failed',
        }),
        { status: 401, headers: { 'Content-Type': 'application/json' } }
      )
    )

    await expect(
      apiRequest(path, { method: 'POST', body: '{}' })
    ).rejects.toBeInstanceOf(ApiError)
    expect(fetchSpy).toHaveBeenCalledTimes(1)
  })

  it('keeps a newer token when refresh finishes after another auth change', async () => {
    vi.stubGlobal('navigator', { locks: undefined })
    setAccessToken('expired-token')

    let resolveRefreshResponse: ((response: Response) => void) | undefined
    let markRefreshStarted: (() => void) | undefined
    const refreshStarted = new Promise<void>((resolve) => {
      markRefreshStarted = resolve
    })
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input)
      const authorization = new Headers(init?.headers).get('Authorization')

      if (url.endsWith('/auth/refresh')) {
        return new Promise<Response>((resolve) => {
          resolveRefreshResponse = resolve
          markRefreshStarted?.()
        })
      }
      if (authorization === 'Bearer expired-token') {
        return new Response(
          JSON.stringify({ code: 'AUTH_TOKEN_EXPIRED', message: 'expired' }),
          { status: 401, headers: { 'Content-Type': 'application/json' } }
        )
      }
      return new Response(JSON.stringify({ ok: true }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      })
    })

    const request = apiRequest('/items')
    await refreshStarted
    setAccessToken('other-tab-token')
    resolveRefreshResponse?.(
      new Response(
        JSON.stringify({ code: 'AUTH_REFRESH_STALE', message: 'stale' }),
        { status: 401, headers: { 'Content-Type': 'application/json' } }
      )
    )

    await expect(request).resolves.toEqual({ ok: true })
    expect(getAccessToken()).toBe('other-tab-token')
  })

  it('syncs remote BroadcastChannel session and logout messages', async () => {
    const remoteChannel = new BroadcastChannel('tianshu-auth')
    try {
      const user = {
        id: 'remote-user',
        email: 'remote@example.com',
        display_name: 'Remote User',
        role: 'admin',
      }
      const received: Array<{
        accessToken: string
        user: typeof user | null
      } | null> = []
      let notifyReceived: (() => void) | undefined
      const nextMessage = () =>
        new Promise<void>((resolve) => {
          notifyReceived = resolve
        })

      setAuthSessionMessageHandler((session) => {
        received.push(session)
        notifyReceived?.()
      })
      // Ensure the client has opened its BroadcastChannel before remote messages arrive.
      setAuthSession({ accessToken: 'local-token', user })

      const firstMessage = nextMessage()
      remoteChannel.postMessage({
        type: 'session',
        accessToken: 'remote-token',
        user,
      })
      await firstMessage
      expect(getAccessToken()).toBe('remote-token')
      expect(received).toEqual([{ accessToken: 'remote-token', user }])

      const secondMessage = nextMessage()
      remoteChannel.postMessage({ type: 'logout' })
      await secondMessage
      expect(getAccessToken()).toBeNull()
      expect(received).toHaveLength(2)
      expect(received[1]).toBeNull()
    } finally {
      remoteChannel.close()
    }
  })

  it('does not replay a 401 request under a different user after a cross-tab account switch', async () => {
    const onExpired = vi.fn()
    setSessionExpiredHandler(onExpired)
    const remoteChannel = new BroadcastChannel('tianshu-auth')
    try {
      const user1 = user
      const user2 = {
        id: 'user-2',
        email: 'two@example.com',
        display_name: 'User Two',
        role: 'admin',
      }

      let markSwitched: (() => void) | undefined
      const switched = new Promise<void>((resolve) => {
        markSwitched = resolve
      })
      setAuthSessionMessageHandler((session) => {
        if (session?.user?.id === user2.id) {
          markSwitched?.()
        }
      })
      setAuthSession({ accessToken: 'token-u1', user: user1 })

      const fetchSpy = vi
        .spyOn(globalThis, 'fetch')
        .mockImplementation(async () => {
          remoteChannel.postMessage({
            type: 'session',
            accessToken: 'token-u2',
            user: user2,
          })
          await switched
          return new Response(
            JSON.stringify({ code: 'AUTH_TOKEN_EXPIRED', message: 'expired' }),
            { status: 401, headers: { 'Content-Type': 'application/json' } }
          )
        })

      const error = await apiRequest('/auth/me', {
        method: 'PATCH',
        body: '{}',
      }).catch((error: unknown) => error)
      expect(error).toMatchObject({ name: 'AbortError' })
      expect(shouldRetryQuery(0, error)).toBe(false)
      handleClientError(error)
      expect(onExpired).not.toHaveBeenCalled()
      expect(fetchSpy).toHaveBeenCalledTimes(1)
      expect(getAccessToken()).toBe('token-u2')
    } finally {
      remoteChannel.close()
    }
  })

  it('streams downloadApiFile via showSaveFilePicker when supported', async () => {
    const written: Uint8Array[] = []
    let closed = false
    const mockPicker = vi.fn().mockResolvedValue({
      createWritable: vi.fn().mockResolvedValue({
        write: vi.fn(async (chunk: Uint8Array) => {
          written.push(chunk)
        }),
        close: vi.fn(async () => {
          closed = true
        }),
      }),
    })
    Object.defineProperty(window, 'showSaveFilePicker', {
      value: mockPicker,
      configurable: true,
    })

    const payload = new TextEncoder().encode('id,name\n1,alice\n')
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(payload, { status: 200 })
    )

    try {
      const { downloadApiFile } = await import('./api-client')
      await downloadApiFile('/exports/users.csv', 'users.csv')
      expect(mockPicker).toHaveBeenCalledWith({ suggestedName: 'users.csv' })
      expect(closed).toBe(true)
      const combined = new TextDecoder().decode(
        new Uint8Array(written.flatMap((c) => Array.from(c)))
      )
      expect(combined).toBe('id,name\n1,alice\n')
    } finally {
      delete (window as { showSaveFilePicker?: unknown }).showSaveFilePicker
    }
  })
})
