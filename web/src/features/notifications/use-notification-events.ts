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
export function useNotificationEvents(enabled = true) {
  const queryClient = useQueryClient()

  useEffect(() => {
    if (!enabled) return
    const controller = new AbortController()
    let hasConnectedOnce = false
    let invalidateTimer: ReturnType<typeof setTimeout> | undefined

    const scheduleInvalidate = (includeAnnouncements: boolean) => {
      if (invalidateTimer) return
      invalidateTimer = setTimeout(() => {
        invalidateTimer = undefined
        void queryClient.invalidateQueries({ queryKey: notificationKeys.all })
        if (includeAnnouncements) {
          void queryClient.invalidateQueries({
            queryKey: notificationKeys.activeAnnouncements,
          })
        }
      }, 200)
    }

    const handleEvent = (event: NotificationSSEEvent) => {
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
      signal: controller.signal,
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
      if (invalidateTimer) {
        clearTimeout(invalidateTimer)
      }
      controller.abort()
    }
  }, [enabled, queryClient])
}
