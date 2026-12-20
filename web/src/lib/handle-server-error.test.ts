import i18n from '@/i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from './api-client'
import { handleServerError } from './handle-server-error'

const toastError = vi.hoisted(() => vi.fn())

vi.mock('sonner', () => ({
  toast: {
    error: toastError,
  },
}))

beforeEach(async () => {
  await i18n.changeLanguage('en-US')
  vi.mocked(toastError).mockClear()
})

describe('handleServerError', () => {
  it('shows a generic message when the error is not recognised', () => {
    handleServerError(new Error('network'))

    expect(toastError).toHaveBeenCalledTimes(1)
  })

  it('maps a plain object with status 204 to the no-content message', () => {
    handleServerError({ status: 204 })

    expect(toastError).toHaveBeenCalledTimes(1)
  })

  it('prefers the ApiError message and includes requestId description when present', () => {
    const error = new ApiError(
      422,
      { code: 'VALIDATION_FAILED', message: 'Validation failed' },
      'req-123'
    )

    handleServerError(error)

    expect(toastError).toHaveBeenCalledWith('Request validation failed', {
      id: 'server-error:422:VALIDATION_FAILED:Request validation failed',
      description: 'Request ID: req-123',
    })
  })

  it('shows ApiError message without description when requestId is absent', () => {
    const error = new ApiError(400, {
      code: 'BAD_REQUEST',
      message: 'Bad input',
    })

    handleServerError(error)

    expect(toastError).toHaveBeenCalledWith('Invalid request', {
      id: 'server-error:400:BAD_REQUEST:Invalid request',
    })
  })

  it('logs the error to the console in development', () => {
    const log = vi.spyOn(console, 'log').mockImplementation(() => {})
    const err = new Error('logged')

    handleServerError(err)

    expect(log).toHaveBeenCalledTimes(1)
    expect(log).toHaveBeenCalledWith(err)

    log.mockRestore()
  })

  it('does not log the error to the console in production', () => {
    vi.stubEnv('DEV', false)

    const log = vi.spyOn(console, 'log').mockImplementation(() => {})
    const err = new Error('not logged')

    handleServerError(err)

    expect(log).not.toHaveBeenCalled()

    log.mockRestore()
  })
})
