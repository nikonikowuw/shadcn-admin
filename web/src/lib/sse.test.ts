import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '@/lib/api-client'
import { parseSSEBlock, streamSSE } from './sse'

const { apiFetchResponseMock } = vi.hoisted(() => ({
  apiFetchResponseMock: vi.fn(),
}))

vi.mock('@/lib/api-client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/api-client')>()
  return {
    ...actual,
    apiFetchResponse: (...args: unknown[]) => apiFetchResponseMock(...args),
  }
})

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

  it('stops reconnecting on 401 or 403 responses', async () => {
    const controller = new AbortController()
    apiFetchResponseMock.mockRejectedValueOnce(
      new ApiError(401, { code: 'UNAUTHORIZED', message: 'Unauthorized' })
    )

    await streamSSE({
      path: '/tasks/events',
      events: ['task'],
      signal: controller.signal,
      onEvent: vi.fn(),
    })

    expect(apiFetchResponseMock).toHaveBeenCalledTimes(1)
  })
})
