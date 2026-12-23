import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { notificationKeys, streamNotificationEvents } from './api'
import { useNotificationEvents } from './use-notification-events'

vi.mock('./api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('./api')>()),
  streamNotificationEvents: vi.fn().mockResolvedValue(undefined),
}))

function Subscriber({ userId }: { userId: string }) {
  useNotificationEvents(userId)
  return null
}

beforeEach(() => {
  vi.clearAllMocks()
  vi.useFakeTimers()
})

afterEach(() => {
  vi.restoreAllMocks()
  vi.useRealTimers()
})

it('coalesces a personal notification followed by an announcement', async () => {
  const client = new QueryClient()
  const invalidate = vi.spyOn(client, 'invalidateQueries')
  await render(
    <QueryClientProvider client={client}>
      <Subscriber userId='user-1' />
    </QueryClientProvider>
  )
  const [{ onEvent }] = vi.mocked(streamNotificationEvents).mock.calls[0]
  onEvent({ kind: 'notification' })
  onEvent({ kind: 'announcement' })
  await vi.advanceTimersByTimeAsync(200)
  expect(invalidate.mock.calls).toEqual([
    [{ queryKey: notificationKeys.all }],
    [{ queryKey: notificationKeys.activeAnnouncements }],
  ])
})

it('discards pending updates and late callbacks after an account switch', async () => {
  const client = new QueryClient()
  const invalidate = vi.spyOn(client, 'invalidateQueries')
  const view = (userId: string) => (
    <QueryClientProvider client={client}>
      <Subscriber userId={userId} />
    </QueryClientProvider>
  )
  const screen = await render(view('user-1'))
  const [old] = vi.mocked(streamNotificationEvents).mock.calls[0]
  old.onEvent({ kind: 'notification' })
  await screen.rerender(view('user-2'))
  expect(old.signal.aborted).toBe(true)
  expect(streamNotificationEvents).toHaveBeenCalledTimes(2)

  old.onEvent({ kind: 'announcement' })
  old.onResync?.()
  await vi.advanceTimersByTimeAsync(200)
  expect(invalidate).not.toHaveBeenCalled()

  const [current] = vi.mocked(streamNotificationEvents).mock.calls[1]
  current.onEvent({ kind: 'notification' })
  await vi.advanceTimersByTimeAsync(200)
  expect(invalidate).toHaveBeenCalledExactlyOnceWith({
    queryKey: notificationKeys.all,
  })
})

it('refreshes scheduled announcements and their badge only while visible', async () => {
  const visibility = vi.spyOn(document, 'visibilityState', 'get')
  visibility.mockReturnValue('hidden')
  const client = new QueryClient()
  const invalidate = vi.spyOn(client, 'invalidateQueries')
  await render(
    <QueryClientProvider client={client}>
      <Subscriber userId='user-1' />
    </QueryClientProvider>
  )

  await vi.advanceTimersByTimeAsync(60_000)
  expect(invalidate).not.toHaveBeenCalled()
  visibility.mockReturnValue('visible')
  await vi.advanceTimersByTimeAsync(60_000)
  expect(invalidate.mock.calls).toEqual([
    [{ queryKey: notificationKeys.activeAnnouncements }],
    [{ queryKey: notificationKeys.unread }],
  ])
})
