import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '@/lib/api-client'
import { parseSSEBlock, streamSSE } from './sse'

const { apiFetchResponseMock, handleClientErrorMock } = vi.hoisted(() => ({
  apiFetchResponseMock: vi.fn(),
  handleClientErrorMock: vi.fn(),
}))

vi.mock('@/lib/api-client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/api-client')>()
  return {
    ...actual,
    apiFetchResponse: (...args: unknown[]) => apiFetchResponseMock(...args),
  }
})

vi.mock('@/lib/query-client', () => ({
  handleClientError: (...args: unknown[]) => handleClientErrorMock(...args),
}))

function streamFromChunks(chunks: string[]): ReadableStream<Uint8Array> {
  const encoder = new TextEncoder()
  return new ReadableStream<Uint8Array>({
    start(controller) {
      for (const chunk of chunks) {
        controller.enqueue(encoder.encode(chunk))
      }
      controller.close()
    },
  })
}

afterEach(() => {
  vi.useRealTimers()
  apiFetchResponseMock.mockReset()
  handleClientErrorMock.mockReset()
})

describe('parseSSEBlock', () => {
  it('parses named events and multiline data while ignoring comments', () => {
    const parsed = parseSSEBlock(
      ': keepalive\nevent: task\ndata: {"id":"1",\ndata: "status":"running"}'
    )
    expect(parsed).toEqual({
      event: 'task',
      data: '{"id":"1",\n"status":"running"}',
    })
  })

  it('returns null for heartbeat-only blocks', () => {
    expect(parseSSEBlock(': connected')).toBeNull()
    expect(parseSSEBlock('')).toBeNull()
  })
})

describe('streamSSE', () => {
  it('escalates backoff when server returns 200 and closes immediately without frames', async () => {
    vi.useFakeTimers()
    const controller = new AbortController()
    const onOpen = vi.fn()
    const onEvent = vi.fn()

    apiFetchResponseMock.mockImplementation(() =>
      Promise.resolve(new Response(streamFromChunks([]), { status: 200 }))
    )

    const done = streamSSE({
      path: '/tasks/events',
      events: ['task'],
      signal: controller.signal,
      onOpen,
      onEvent,
      baseDelayMs: 500,
      maxDelayMs: 10_000,
      stableConnectionMs: 10_000,
    })

    await vi.advanceTimersByTimeAsync(0)
    expect(apiFetchResponseMock).toHaveBeenCalledTimes(1)

    // First retry after 500ms
    await vi.advanceTimersByTimeAsync(499)
    expect(apiFetchResponseMock).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(1)
    expect(apiFetchResponseMock).toHaveBeenCalledTimes(2)

    // Second retry must back off to 1000ms (not reset to 500ms)
    await vi.advanceTimersByTimeAsync(500)
    expect(apiFetchResponseMock).toHaveBeenCalledTimes(2)
    await vi.advanceTimersByTimeAsync(500)
    expect(apiFetchResponseMock).toHaveBeenCalledTimes(3)

    controller.abort()
    await done
  })

  it('resets backoff after receiving a valid frame and dispatches resync', async () => {
    vi.useFakeTimers()
    const controller = new AbortController()
    const onEvent = vi.fn()
    const onResync = vi.fn()
    let calls = 0

    apiFetchResponseMock.mockImplementation(() => {
      calls += 1
      if (calls === 1) {
        return Promise.resolve(
          new Response(streamFromChunks([]), { status: 200 })
        )
      }
      if (calls === 2) {
        return Promise.resolve(
          new Response(
            streamFromChunks([
              'event: task\ndata: {"id":"t1"}\n\n',
              'event: resync\ndata: {}\n\n',
            ]),
            { status: 200 }
          )
        )
      }
      return Promise.resolve(
        new Response(streamFromChunks([]), { status: 200 })
      )
    })

    const done = streamSSE<{ id: string }>({
      path: '/tasks/events',
      events: ['task'],
      signal: controller.signal,
      onEvent,
      onResync,
      baseDelayMs: 500,
    })

    await vi.advanceTimersByTimeAsync(500)
    expect(onEvent).toHaveBeenCalledWith({ id: 't1' }, 'task')
    expect(onResync).toHaveBeenCalledTimes(1)

    // Because call 2 received real frames, next reconnect resets to 500ms.
    await vi.advanceTimersByTimeAsync(500)
    expect(apiFetchResponseMock).toHaveBeenCalledTimes(3)

    controller.abort()
    await done
  })

  it.each([401, 403])(
    'stops reconnecting on %s responses and expires only 401 sessions',
    async (status) => {
      const controller = new AbortController()
      const error = new ApiError(status, {
        code: 'UNAUTHORIZED',
        message: 'Unauthorized',
      })
      apiFetchResponseMock.mockRejectedValueOnce(error)

      await streamSSE({
        path: '/tasks/events',
        events: ['task'],
        signal: controller.signal,
        onEvent: vi.fn(),
      })

      expect(apiFetchResponseMock).toHaveBeenCalledTimes(1)
      expect(handleClientErrorMock).toHaveBeenCalledTimes(
        status === 401 ? 1 : 0
      )
      if (status === 401)
        expect(handleClientErrorMock).toHaveBeenCalledWith(error)
    }
  )

  it('reconnects after a transient refresh failure without expiring the session', async () => {
    vi.useFakeTimers()
    const controller = new AbortController()
    apiFetchResponseMock
      .mockRejectedValueOnce(
        new ApiError(503, { code: 'SERVICE_UNAVAILABLE', message: 'Try again' })
      )
      .mockResolvedValueOnce(
        new Response(streamFromChunks([]), { status: 200 })
      )
    const onOpen = vi.fn(() => controller.abort())

    const done = streamSSE({
      path: '/tasks/events',
      events: ['task'],
      signal: controller.signal,
      onEvent: vi.fn(),
      onOpen,
    })

    await vi.advanceTimersByTimeAsync(500)
    await done
    expect(onOpen).toHaveBeenCalledOnce()
    expect(handleClientErrorMock).not.toHaveBeenCalled()
  })

  it('removes reconnect abort listeners after their delay completes', async () => {
    vi.useFakeTimers()
    const controller = new AbortController()
    const removeListener = vi.spyOn(controller.signal, 'removeEventListener')
    apiFetchResponseMock.mockResolvedValue(
      new Response(streamFromChunks([]), { status: 200 })
    )

    const done = streamSSE({
      path: '/tasks/events',
      events: ['task'],
      signal: controller.signal,
      onEvent: vi.fn(),
      baseDelayMs: 500,
    })

    await vi.advanceTimersByTimeAsync(0)
    await vi.advanceTimersByTimeAsync(500)
    expect(removeListener).toHaveBeenCalledWith('abort', expect.any(Function))

    controller.abort()
    await done
  })
})
