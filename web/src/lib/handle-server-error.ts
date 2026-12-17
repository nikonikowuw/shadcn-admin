import i18n from '@/i18n'
import { toast } from 'sonner'
import { isApiError } from '@/lib/api-client'

export function handleServerError(error: unknown) {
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
    if (error.message.trim().length > 0) {
      errMsg = error.message
    }
    requestId = error.requestId
  }

  if (requestId) {
    toast.error(errMsg, { description: `Request ID: ${requestId}` })
    return
  }

  toast.error(errMsg)
}
