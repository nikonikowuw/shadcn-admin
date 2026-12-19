import { Component, type ErrorInfo, type ReactNode } from 'react'
import i18n from '@/i18n'
import { Button } from '@/components/ui/button'

interface AppErrorBoundaryProps {
  children: ReactNode
}

interface AppErrorBoundaryState {
  hasError: boolean
}

/**
 * Root React error boundary guarding failures outside TanStack Router
 * (providers, QueryClient setup, and router initialization).
 */
export class AppErrorBoundary extends Component<
  AppErrorBoundaryProps,
  AppErrorBoundaryState
> {
  state: AppErrorBoundaryState = { hasError: false }

  static getDerivedStateFromError(): AppErrorBoundaryState {
    return { hasError: true }
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    if (import.meta.env.DEV) {
      // eslint-disable-next-line no-console
      console.error('Unhandled root render error:', error, info)
    }
  }

  private handleBackHome = () => {
    window.location.assign('/')
  }

  render() {
    if (!this.state.hasError) {
      return this.props.children
    }

    return (
      <div role='alert' className='h-svh w-full bg-background text-foreground'>
        <div className='m-auto flex h-full w-full flex-col items-center justify-center gap-2 px-4'>
          <h1 className='text-[7rem] leading-tight font-bold'>500</h1>
          <span className='font-medium'>{i18n.t('errors.generalTitle')}</span>
          <p className='text-center text-muted-foreground'>
            {i18n.t('errors.generalDesc')}
          </p>
          <div className='mt-6'>
            <Button onClick={this.handleBackHome}>
              {i18n.t('errors.backHome')}
            </Button>
          </div>
        </div>
      </div>
    )
  }
}
