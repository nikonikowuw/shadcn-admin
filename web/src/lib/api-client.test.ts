import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  ApiError,
  apiRequest,
  getAccessToken,
  setAccessToken,
} from './api-client'

describe('apiRequest & 401 Single-Flight lock', () => {
  beforeEach(() => {
    setAccessToken(null)
  })

  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('deduplicates concurrent 401 refresh requests and replays with new token', async () => {
    setAccessToken('expired-token')

    let refreshCount = 0
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockImplementation(async (input, init) => {
        const url = String(input)
        const headers = new Headers(init?.headers)

        if (url.endsWith('/auth/refresh')) {
          refreshCount += 1
          await Promise.resolve()
          return new Response(JSON.stringify({ access_token: 'fresh-token' }), {
            status: 200,
            headers: { 'Content-Type': 'application/json' },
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
    expect(fetchSpy).toHaveBeenCalledTimes(5)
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
    class FakeBroadcastChannel {
      static instance: FakeBroadcastChannel | undefined
      onmessage: ((event: MessageEvent) => void) | null = null
      postMessage = vi.fn()

      constructor() {
        FakeBroadcastChannel.instance = this
      }

      dispatch(data: unknown) {
        this.onmessage?.(new MessageEvent('message', { data }))
      }
    }

    vi.stubGlobal('BroadcastChannel', FakeBroadcastChannel)
    // Previous refresh tests may have initialized the module-level channel.
    vi.resetModules()
    const client = await import('./api-client')
    const handler = vi.fn()
    const user = {
      id: 'remote-user',
      email: 'remote@example.com',
      display_name: 'Remote User',
      role: 'admin',
    }

    client.setAuthSessionMessageHandler(handler)
    client.setAuthSession({ accessToken: 'local-token', user })

    expect(FakeBroadcastChannel.instance).toBeDefined()
    FakeBroadcastChannel.instance?.dispatch({
      type: 'session',
      accessToken: 'remote-token',
      user,
    })
    expect(client.getAccessToken()).toBe('remote-token')
    expect(handler).toHaveBeenCalledTimes(1)
    expect(handler).toHaveBeenCalledWith({
      accessToken: 'remote-token',
      user,
    })

    FakeBroadcastChannel.instance?.dispatch({ type: 'logout' })
    expect(client.getAccessToken()).toBeNull()
    expect(handler).toHaveBeenLastCalledWith(null)
    expect(handler).toHaveBeenCalledTimes(2)
  })

  it('does not replay a 401 request under a different user after a cross-tab account switch', async () => {
    class FakeBroadcastChannel {
      static instance: FakeBroadcastChannel | undefined
      onmessage: ((event: MessageEvent) => void) | null = null
      postMessage = vi.fn()

      constructor() {
        FakeBroadcastChannel.instance = this
      }

      dispatch(data: unknown) {
        this.onmessage?.(new MessageEvent('message', { data }))
      }
    }

    vi.stubGlobal('BroadcastChannel', FakeBroadcastChannel)
    vi.resetModules()
    const client = await import('./api-client')
    const user1 = {
      id: 'user-1',
      email: 'one@example.com',
      display_name: 'User One',
      role: 'user',
    }
    const user2 = {
      id: 'user-2',
      email: 'two@example.com',
      display_name: 'User Two',
      role: 'admin',
    }

    client.setAuthSession({ accessToken: 'token-u1', user: user1 })

    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockImplementation(async () => {
        FakeBroadcastChannel.instance?.dispatch({
          type: 'session',
          accessToken: 'token-u2',
          user: user2,
        })
        return new Response(
          JSON.stringify({ code: 'AUTH_TOKEN_EXPIRED', message: 'expired' }),
          { status: 401, headers: { 'Content-Type': 'application/json' } }
        )
      })

    await expect(
      client.apiRequest('/auth/me', { method: 'PATCH', body: '{}' })
    ).rejects.toMatchObject({ status: 401 })
    expect(fetchSpy).toHaveBeenCalledTimes(1)
    expect(client.getAccessToken()).toBe('token-u2')
  })
})
