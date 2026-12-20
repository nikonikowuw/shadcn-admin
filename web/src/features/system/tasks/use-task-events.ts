import { useEffect } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useAuthStore } from '@/stores/auth-store'
import {
  type AsyncTaskEvent,
  type AsyncTaskListResponse,
  streamTaskEvents,
} from './api'

type InvalidateTarget = 'mine' | 'all' | 'both'

function isMineScopeQuery(queryKey: readonly unknown[]): boolean {
  const params = queryKey[2] as { scope?: 'mine' | 'all' } | undefined
  return params?.scope !== 'all'
}

/**
 * Subscribes to the user-scoped async task SSE stream and keeps cached task
 * queries synchronized in real time with out-of-order protection and scoped
 * invalidation so admins on "My Tasks" do not refetch for other users' tasks.
 */
export function useTaskEvents(enabled = true) {
  const queryClient = useQueryClient()
  const currentUserId = useAuthStore((state) => state.auth.user?.id)

  useEffect(() => {
    if (!enabled) return
    const controller = new AbortController()
    let hasConnectedOnce = false
    let invalidateTimer: ReturnType<typeof setTimeout> | undefined
    let pendingMine = false
    let pendingAll = false

    const scheduleInvalidate = (target: InvalidateTarget) => {
      if (target === 'mine' || target === 'both') pendingMine = true
      if (target === 'all' || target === 'both') pendingAll = true
      if (invalidateTimer) return
      invalidateTimer = setTimeout(() => {
        const refetchMine = pendingMine
        const refetchAll = pendingAll
        pendingMine = false
        pendingAll = false
        invalidateTimer = undefined
        if (!refetchMine && !refetchAll) return
        void queryClient.invalidateQueries({
          queryKey: ['system', 'tasks'],
          predicate: (query) => {
            const isMine = isMineScopeQuery(query.queryKey)
            return isMine ? refetchMine : refetchAll
          },
        })
      }, 250)
    }

    const applyEvent = (event: AsyncTaskEvent) => {
      const isOwnEvent = Boolean(
        currentUserId && event.created_by && event.created_by === currentUserId
      )
      const isTerminal =
        event.status === 'succeeded' ||
        event.status === 'failed' ||
        event.status === 'cancelled'
      const eventUpdatedMs = Date.parse(event.updated_at)

      let refetchMine = false
      let refetchAll = false

      const matches = queryClient.getQueriesData<AsyncTaskListResponse>({
        queryKey: ['system', 'tasks'],
      })

      for (const [queryKey, prev] of matches) {
        if (!prev) continue
        const isMine = isMineScopeQuery(queryKey)
        const idx = prev.items.findIndex((item) => item.id === event.id)

        if (idx === -1) {
          // A new pending task, a running task matching a status=running filter,
          // or a terminal task matching a status=failed/succeeded/cancelled filter
          // may belong in this query if it fits the query scope.
          if (
            (event.status === 'pending' ||
              event.status === 'running' ||
              isTerminal) &&
            (!isMine || isOwnEvent)
          ) {
            if (isMine) refetchMine = true
            else refetchAll = true
          }
          continue
        }

        const current = prev.items[idx]
        const currentUpdatedMs = Date.parse(current.updated_at)
        if (
          Number.isFinite(eventUpdatedMs) &&
          Number.isFinite(currentUpdatedMs) &&
          eventUpdatedMs < currentUpdatedMs
        ) {
          continue
        }

        const nextItems = [...prev.items]
        nextItems[idx] = {
          ...current,
          status: event.status,
          progress: event.progress,
          stage: event.stage,
          error_code: event.error_code,
          error_message: event.error_message,
          has_artifact: event.has_artifact,
          cancel_requested: event.cancel_requested,
          updated_at: event.updated_at,
        }
        queryClient.setQueryData<AsyncTaskListResponse>(queryKey, {
          ...prev,
          items: nextItems,
        })

        if (isTerminal) {
          if (isMine) refetchMine = true
          else refetchAll = true
        }
      }

      if (refetchMine && refetchAll) scheduleInvalidate('both')
      else if (refetchMine) scheduleInvalidate('mine')
      else if (refetchAll) scheduleInvalidate('all')
    }

    const resync = () => {
      scheduleInvalidate('both')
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
  }, [currentUserId, enabled, queryClient])
}
