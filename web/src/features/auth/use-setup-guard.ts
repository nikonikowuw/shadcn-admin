import { useEffect } from 'react'
import { useNavigate } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import { getSetupStatus } from './api'

/**
 * Redirect authenticated users away from guest auth pages and keep /setup vs
 * /sign-in|/sign-up aligned with the backend initialization state.
 */
export function useAuthPageGuard(options: {
  redirectWhenInitialized: boolean
  setupTarget: '/setup' | '/sign-in'
  authenticatedRedirect?: string
}) {
  const {
    redirectWhenInitialized,
    setupTarget,
    authenticatedRedirect = '/',
  } = options
  const navigate = useNavigate()
  const user = useAuthStore((s) => s.auth.user)

  useEffect(() => {
    if (user) {
      void navigate({ to: authenticatedRedirect, replace: true })
      return
    }

    let active = true
    getSetupStatus()
      .then((res) => {
        if (!active) return
        if (res.initialized === redirectWhenInitialized) {
          void navigate({ to: setupTarget, replace: true })
        }
      })
      .catch(() => {
        // Ignore transient network errors on initial check.
      })

    return () => {
      active = false
    }
  }, [
    authenticatedRedirect,
    navigate,
    redirectWhenInitialized,
    setupTarget,
    user,
  ])
}
