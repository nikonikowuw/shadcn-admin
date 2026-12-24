import i18n from '@/i18n'
import { toast } from 'sonner'
import { isAbortedRequest, isApiError } from '@/lib/api-client'

export function handleServerError(error: unknown): string {
  if (isAbortedRequest(error)) return ''
  if (import.meta.env.DEV) {
    // eslint-disable-next-line no-console
    console.log(error)
  }

  let errMsg = i18n.t('errors.somethingWentWrong', {
    defaultValue: 'Something went wrong!',
  })
  let requestId: string | undefined

  if (
    error &&
    typeof error === 'object' &&
    'status' in error &&
    Number(error.status) === 204
  ) {
    errMsg = i18n.t('errors.noContent', { defaultValue: 'No content.' })
  }

  if (isApiError(error)) {
    // Prefer the frontend dictionary by error code; fall back to the backend's
    // localized message when a code has not been mapped yet.
    const backendMessage = error.message.trim()
    const fallbackMessage =
      backendMessage ||
      i18n.t('errors.somethingWentWrong', {
        defaultValue: 'Something went wrong!',
      })
    errMsg = i18n.t(`errors.codes.${error.code}`, {
      defaultValue: fallbackMessage,
    })
    requestId = error.requestId
  }

  const toastId = isApiError(error)
    ? `server-error:${error.status}:${error.code}:${errMsg}`
    : `server-error:${errMsg}`

  if (requestId) {
    toast.error(errMsg, {
      id: toastId,
      description: i18n.t('errors.requestId', {
        id: requestId,
        defaultValue: `Request ID: ${requestId}`,
      }),
    })
    return errMsg
  }

  toast.error(errMsg, { id: toastId })
  return errMsg
}
