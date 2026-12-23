import { useEffect } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import i18n from '@/i18n'
import { toast } from 'sonner'
import {
  type NotificationSSEEvent,
  notificationKeys,
  streamNotificationEvents,
} from './api'

/**
 * Subscribes to the user-scoped notification SSE stream inside AuthenticatedLayout
 * and invalidates cached inbox, badge, and active announcement queries on events.
 */
export function useNotificationEvents(userId: string | undefined) {
  const queryClient = useQueryClient()

  useEffect(() => {
    if (!userId) return
    const controller = new AbortController()
    const { signal } = controller
    let hasConnectedOnce = false
    let pendingAnnouncements = false
    let invalidateTimer: ReturnType<typeof setTimeout> | undefined

    const invalidateAnnouncements = () => {
      void queryClient.invalidateQueries({
        queryKey: notificationKeys.activeAnnouncements,
      })
    }

    const scheduleInvalidate = (includeAnnouncements: boolean) => {
      if (signal.aborted) return
      pendingAnnouncements ||= includeAnnouncements
      if (invalidateTimer) return
      invalidateTimer = setTimeout(() => {
        invalidateTimer = undefined
        const refreshAnnouncements = pendingAnnouncements
        pendingAnnouncements = false
        if (signal.aborted) return
        void queryClient.invalidateQueries({ queryKey: notificationKeys.all })
        if (refreshAnnouncements) invalidateAnnouncements()
      }, 200)
    }

    // 定时公告跨过生效或过期时间时不会产生 SSE 事件。
    const pollTimer = setInterval(() => {
      if (signal.aborted || document.visibilityState !== 'visible') return
      invalidateAnnouncements()
      void queryClient.invalidateQueries({ queryKey: notificationKeys.unread })
    }, 60_000)

    const handleEvent = (event: NotificationSSEEvent) => {
      if (signal.aborted) return
      if (event.kind === 'notification') {
        scheduleInvalidate(false)
        const item = event.notification
        if (item) {
          const title = i18n.t(item.title_key, {
            ...(item.params ?? {}),
            defaultValue: item.title_key,
          })
          const body = i18n.t(item.body_key, {
            ...(item.params ?? {}),
            defaultValue: '',
          })
          if (item.severity === 'critical') {
            toast.error(title, body ? { description: body } : undefined)
          } else if (item.severity === 'warning') {
            toast.warning(title, body ? { description: body } : undefined)
          } else {
            toast.info(title, body ? { description: body } : undefined)
          }
        }
        return
      }

      if (event.kind === 'announcement') {
        scheduleInvalidate(true)
      }
    }

    void streamNotificationEvents({
      signal,
      onOpen: () => {
        if (hasConnectedOnce) {
          scheduleInvalidate(true)
        }
        hasConnectedOnce = true
      },
      onEvent: handleEvent,
      onResync: () => scheduleInvalidate(true),
    })

    return () => {
      controller.abort()
      clearInterval(pollTimer)
      if (invalidateTimer) clearTimeout(invalidateTimer)
    }
  }, [userId, queryClient])
}
