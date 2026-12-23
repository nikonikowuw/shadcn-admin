import {
  apiFetchResponse,
  isAbortedRequest,
  isApiError,
} from '@/lib/api-client'
import { handleClientError } from '@/lib/query-client'

export interface ParsedSSEFrame {
  event: string
  data: string
}

/**
 * Parses a single Server-Sent Events block (delimited by a blank line) into its
 * event name and joined data payload, ignoring comment/heartbeat frames.
 */
export function parseSSEBlock(rawBlock: string): ParsedSSEFrame | null {
  const lines = rawBlock.split(/\r?\n/)
  let eventName = 'message'
  const dataLines: string[] = []
  for (const line of lines) {
    if (!line || line.startsWith(':')) continue
    if (line.startsWith('event:')) {
      eventName = line.slice(6).trim()
    } else if (line.startsWith('data:')) {
      dataLines.push(line.slice(5).trimStart())
    }
  }
  if (dataLines.length === 0) return null
  return { event: eventName, data: dataLines.join('\n') }
}

export interface StreamSSEOptions<TEvent> {
  path: string
  events: readonly string[]
  signal: AbortSignal
  onOpen?: () => void
  onEvent: (event: TEvent, eventName: string) => void
  onResync?: () => void
  baseDelayMs?: number
  maxDelayMs?: number
  stableConnectionMs?: number
}

/**
 * Streams an authenticated SSE endpoint via fetch so the in-memory Access JWT
 * stays in the Authorization header. Backoff resets only after receiving a real
 * frame or surviving stableConnectionMs, preventing tight loops when a proxy
 * returns 200 OK and immediately closes the body.
 */
export async function streamSSE<TEvent>({
  path,
  events,
  signal,
  onOpen,
  onEvent,
  onResync,
  baseDelayMs = 500,
  maxDelayMs = 10_000,
  stableConnectionMs = 10_000,
}: StreamSSEOptions<TEvent>): Promise<void> {
  const allowedEvents = new Set(events)
  let attempt = 0

  while (!signal.aborted) {
    let stableTimer: ReturnType<typeof setTimeout> | undefined
    try {
      const res = await apiFetchResponse(path, {
        method: 'GET',
        headers: { Accept: 'text/event-stream' },
        signal,
      })
      if (!res.body) {
        throw new Error('SSE response body missing')
      }

      stableTimer = setTimeout(() => {
        attempt = 0
      }, stableConnectionMs)
      onOpen?.()

      const reader = res.body.getReader()
      const decoder = new TextDecoder()
      let buffer = ''

      while (!signal.aborted) {
        const { done, value } = await reader.read()
        if (done) break
        buffer += decoder.decode(value, { stream: true })
        const parts = buffer.split(/\r?\n\r?\n/)
        buffer = parts.pop() ?? ''

        for (const rawBlock of parts) {
          const parsed = parseSSEBlock(rawBlock)
          if (!parsed) continue
          if (parsed.event === 'resync') {
            attempt = 0
            onResync?.()
            continue
          }
          if (allowedEvents.has(parsed.event)) {
            try {
              const payload = JSON.parse(parsed.data) as TEvent
              attempt = 0
              onEvent(payload, parsed.event)
            } catch {
              // Ignore malformed frames; reconnect resync reconciles state.
            }
          }
        }
      }
    } catch (err) {
      if (signal.aborted || isAbortedRequest(err)) return
      if (isApiError(err) && (err.status === 401 || err.status === 403)) {
        if (err.status === 401) handleClientError(err)
        return
      }
    } finally {
      if (stableTimer !== undefined) {
        clearTimeout(stableTimer)
      }
    }

    if (signal.aborted) return
    const delayMs = Math.min(maxDelayMs, baseDelayMs * 2 ** attempt)
    attempt += 1
    await new Promise<void>((resolve) => {
      const finish = () => {
        clearTimeout(timer)
        signal.removeEventListener('abort', finish)
        resolve()
      }
      const timer = setTimeout(finish, delayMs)
      signal.addEventListener('abort', finish, { once: true })
    })
  }
}
