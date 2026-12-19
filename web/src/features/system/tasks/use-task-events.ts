import { useEffect } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import {
  type AsyncTaskEvent,
  type AsyncTaskListResponse,
  streamTaskEvents,
} from './api'

/**
 * Subscribes to the user-scoped async task SSE stream and keeps cached task
 * queries synchronized in real time with resync reconciliation on reconnect.
 */
export function useTaskEvents(enabled = true) {
  const queryClient = useQueryClient()

  useEffect(() => {
    if (!enabled) return
    const controller = new AbortController()
    let hasConnectedOnce = false
    let invalidateTimer: ReturnType<typeof setTimeout> | undefined

    const scheduleInvalidate = () => {
      if (invalidateTimer) return
      invalidateTimer = setTimeout(() => {
        invalidateTimer = undefined
        void queryClient.invalidateQueries({ queryKey: ['system', 'tasks'] })
      }, 250)
    }

    const applyEvent = (event: AsyncTaskEvent) => {
      let sawUnknownTask = false

      queryClient.setQueriesData<AsyncTaskListResponse>(
        { queryKey: ['system', 'tasks'] },
        (prev) => {
          if (!prev) return prev
          const idx = prev.items.findIndex((item) => item.id === event.id)
          if (idx === -1) {
            sawUnknownTask = true
            return prev
          }
          const nextItems = [...prev.items]
          nextItems[idx] = {
            ...nextItems[idx],
            status: event.status,
            progress: event.progress,
            stage: event.stage,
            error_code: event.error_code,
            error_message: event.error_message,
            has_artifact: event.has_artifact,
            cancel_requested: event.cancel_requested,
            updated_at: event.updated_at,
          }
          return { ...prev, items: nextItems }
        }
      )

      const isTerminal =
        event.status === 'succeeded' ||
        event.status === 'failed' ||
        event.status === 'cancelled'
      if (isTerminal || (sawUnknownTask && event.status === 'pending')) {
        scheduleInvalidate()
      }
    }

    const resync = () => {
      scheduleInvalidate()
    }

    void streamTaskEvents({
      signal: controller.signal,
      onOpen: () => {
        if (hasConnectedOnce) {
          resync()
        }
        hasConnectedOnce = true
      },
      onEvent: applyEvent,
      onResync: resync,
    })

    return () => {
      if (invalidateTimer) {
        clearTimeout(invalidateTimer)
      }
      controller.abort()
    }
  }, [enabled, queryClient])
}
