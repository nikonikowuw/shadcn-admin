import { afterEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { AppErrorBoundary } from './app-error-boundary'

function Boom(): never {
  throw new Error('boom outside router')
}

describe('AppErrorBoundary', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('renders children when no error occurs', async () => {
    const screen = await render(
      <AppErrorBoundary>
        <div>Healthy app</div>
      </AppErrorBoundary>
    )

    await expect.element(screen.getByText('Healthy app')).toBeInTheDocument()
  })

  it('renders localized fallback UI instead of crashing on render error', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})

    const screen = await render(
      <AppErrorBoundary>
        <Boom />
      </AppErrorBoundary>
    )

    await expect.element(screen.getByRole('alert')).toBeInTheDocument()
    await expect.element(screen.getByText('500')).toBeInTheDocument()
    await expect.element(screen.getByRole('button')).toBeInTheDocument()
  })
})
