import type { FieldValues, Path, UseFormSetError } from 'react-hook-form'
import { apiRequest, isApiError, type ApiUser } from '@/lib/api-client'
import { handleServerError } from '@/lib/handle-server-error'

interface SetupStatusResponse {
  initialized: boolean
}

interface OAuthProviderInfo {
  id: string
  type: string
  display_name: string
}

interface OAuthProvidersResponse {
  items: OAuthProviderInfo[]
}

interface SetupSystemInput {
  email: string
  display_name: string
  password: string
}

export function getSetupStatus() {
  return apiRequest<SetupStatusResponse>('/auth/setup-status')
}

export function getOAuthProviders() {
  return apiRequest<OAuthProvidersResponse>('/auth/oauth/providers', {
    skipAuthRefresh: true,
  })
}

export function getOAuthStartUrl(
  providerId: string,
  redirectTo?: string
): string {
  const baseUrl = (import.meta.env.VITE_API_BASE_URL || '/api/v1').replace(
    /\/+$/,
    ''
  )
  const safeRedirect = sanitizeRedirectPath(redirectTo)
  const params = new URLSearchParams()
  if (safeRedirect !== '/') {
    params.set('redirect', safeRedirect)
  }
  const qs = params.toString()
  return `${baseUrl}/auth/oauth/${encodeURIComponent(providerId)}/start${qs ? `?${qs}` : ''}`
}

export function setupSystem(input: SetupSystemInput) {
  return apiRequest<ApiUser>('/auth/setup', {
    method: 'POST',
    body: JSON.stringify(input),
  })
}

/**
 * Only allow in-app relative paths so ?redirect= cannot trigger an open redirect.
 * Mirrors the backend OAuth redirect sanitizer (rejecting //, \, and control characters).
 */
export function sanitizeRedirectPath(redirectTo?: string): string {
  if (!redirectTo) return '/'
  if (!redirectTo.startsWith('/') || redirectTo.startsWith('//')) {
    return '/'
  }
  if (
    redirectTo.includes('\\') ||
    redirectTo.includes('\r') ||
    redirectTo.includes('\n')
  ) {
    return '/'
  }
  if (typeof window !== 'undefined') {
    try {
      const resolved = new URL(redirectTo, window.location.origin)
      if (resolved.origin !== window.location.origin) {
        return '/'
      }
      return `${resolved.pathname}${resolved.search}${resolved.hash}`
    } catch {
      return '/'
    }
  }
  return redirectTo
}

/**
 * Map backend VALIDATION_FAILED field details onto react-hook-form fields without
 * firing a duplicate global toast; fall back to handleServerError otherwise.
 * Returns the localized form-level error message when delegated to handleServerError.
 */
export function handleAuthFormError<T extends FieldValues>(
  err: unknown,
  setError: UseFormSetError<T>,
  fieldMap: Record<string, Path<T>>
): string | null {
  if (isApiError(err) && err.code === 'VALIDATION_FAILED') {
    const fieldErrors = err.getFieldErrors()
    let applied = false
    for (const [serverField, detail] of Object.entries(fieldErrors)) {
      const formField = fieldMap[serverField]
      if (!formField) continue
      setError(formField, {
        type: 'server',
        message: detail.message || err.message,
      })
      applied = true
    }
    if (applied) {
      return null
    }
  }

  return handleServerError(err)
}
