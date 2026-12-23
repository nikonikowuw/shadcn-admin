import { MutationCache, QueryCache, QueryClient } from '@tanstack/react-query'
import i18n from '@/i18n'
import { toast } from 'sonner'
import { isAbortedRequest, isApiError } from '@/lib/api-client'
import { handleServerError } from '@/lib/handle-server-error'

type SessionExpiredHandler = () => void

let sessionExpiredHandler: SessionExpiredHandler | null = null
let sessionExpiredHandled = false

/**
 * Injected from main.tsx so this module stays free of router/auth-store imports.
 */
export function setSessionExpiredHandler(
  handler: SessionExpiredHandler | null
) {
  sessionExpiredHandler = handler
}

/**
 * Called when a new authenticated session starts so a later expiry is handled again.
 */
export function resetSessionExpiredGuard() {
  sessionExpiredHandled = false
}

/**
 * Retry only network errors and 5xx API errors, at most twice (3 attempts total).
 * 4xx responses (including 401 and 429) are never retried.
 */
export function shouldRetryQuery(
  failureCount: number,
  error: unknown
): boolean {
  if (failureCount >= 2 || isAbortedRequest(error)) return false
  if (isApiError(error)) {
    return error.status >= 500
  }
  return true
}

/**
 * Unified QueryCache/MutationCache onError entry: 401 expires the session once
 * (deduped across concurrent failures), everything else shows a toast.
 */
export function handleClientError(error: unknown) {
  if (isAbortedRequest(error)) return
  if (isApiError(error) && error.status === 401) {
    if (sessionExpiredHandled) return
    sessionExpiredHandled = true
    toast.error(i18n.t('errors.sessionExpired'))
    sessionExpiredHandler?.()
    return
  }

  handleServerError(error)
}

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: shouldRetryQuery,
      refetchOnWindowFocus: true,
      staleTime: 10 * 1000, // 10s
    },
  },
  queryCache: new QueryCache({
    onError: (error) => handleClientError(error),
  }),
  mutationCache: new MutationCache({
    onError: (error) => handleClientError(error),
  }),
})
