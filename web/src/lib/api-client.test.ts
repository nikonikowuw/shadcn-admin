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

  it('does not trigger recursive refresh on /auth/* 401 responses', async () => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(
        JSON.stringify({
          code: 'AUTH_INVALID_CREDENTIALS',
          message: 'Invalid email or password',
        }),
        { status: 401, headers: { 'Content-Type': 'application/json' } }
      )
    )

    await expect(
      apiRequest('/auth/login', { method: 'POST', body: '{}' })
    ).rejects.toBeInstanceOf(ApiError)
    expect(fetchSpy).toHaveBeenCalledTimes(1)
  })
})
