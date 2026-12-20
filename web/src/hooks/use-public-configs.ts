import { useEffect, useMemo } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import {
  type PublicSysConfigItem,
  sysconfigApi,
} from '@/features/system/sysconfig-api'

export const PUBLIC_CONFIGS_QUERY_KEY = ['public-configs'] as const

const API_BASE_URL = (import.meta.env.VITE_API_BASE_URL || '/api/v1').replace(
  /\/+$/,
  ''
)
const PUBLIC_LOGO_PATH_PREFIX = '/api/v1/configs/public/logo'
const DYNAMIC_FAVICON_ATTR = 'data-dynamic-site-favicon'

interface DefaultFaviconSpec {
  href: string
  type: string
  media: string
}

let cachedDefaultFavicons: DefaultFaviconSpec[] | null = null

export interface PasswordPolicyValues {
  minLength: number
  requireUppercase: boolean
  requireLowercase: boolean
  requireDigit: boolean
  requireSymbol: boolean
}

export interface PublicConfigValues {
  siteName: string
  siteLogoUrl: string
  registrationEnabled: boolean
  passwordMinLength: number
  passwordPolicy: PasswordPolicyValues
  isLoading: boolean
}

/**
 * Resolves the server-derived public logo path against the active API base URL.
 * Rejects arbitrary external URLs or unsafe schemes so branding images stay same-origin/API-scoped.
 */
export function resolvePublicLogoUrl(raw: string | undefined): string {
  const trimmed = raw?.trim() ?? ''
  if (!trimmed || !trimmed.startsWith(PUBLIC_LOGO_PATH_PREFIX)) {
    return ''
  }
  return `${API_BASE_URL}${trimmed.slice('/api/v1'.length)}`
}

/**
 * Synchronizes the browser favicon with the dynamic site logo and restores
 * the built-in light/dark SVG favicons when the custom logo is cleared.
 */
export function syncDocumentFavicon(siteLogoUrl: string): void {
  if (typeof document === 'undefined' || !document.head) return

  if (cachedDefaultFavicons === null) {
    cachedDefaultFavicons = Array.from(
      document.head.querySelectorAll<HTMLLinkElement>(
        `link[rel="icon"]:not([${DYNAMIC_FAVICON_ATTR}])`
      )
    ).map((link) => ({
      href: link.getAttribute('href') ?? '',
      type: link.getAttribute('type') ?? '',
      media: link.getAttribute('media') ?? '',
    }))
  }

  const existingDynamic = document.head.querySelector<HTMLLinkElement>(
    `link[${DYNAMIC_FAVICON_ATTR}="true"]`
  )

  if (siteLogoUrl) {
    document.head
      .querySelectorAll<HTMLLinkElement>(
        `link[rel="icon"]:not([${DYNAMIC_FAVICON_ATTR}])`
      )
      .forEach((link) => link.remove())

    if (existingDynamic) {
      if (existingDynamic.getAttribute('href') !== siteLogoUrl) {
        existingDynamic.setAttribute('href', siteLogoUrl)
      }
      return
    }

    const link = document.createElement('link')
    link.rel = 'icon'
    link.setAttribute(DYNAMIC_FAVICON_ATTR, 'true')
    link.href = siteLogoUrl
    document.head.appendChild(link)
    return
  }

  existingDynamic?.remove()
  const hasStaticFavicon =
    document.head.querySelectorAll(
      `link[rel="icon"]:not([${DYNAMIC_FAVICON_ATTR}])`
    ).length > 0
  if (!hasStaticFavicon && cachedDefaultFavicons.length > 0) {
    for (const spec of cachedDefaultFavicons) {
      if (!spec.href) continue
      const link = document.createElement('link')
      link.rel = 'icon'
      if (spec.type) link.type = spec.type
      if (spec.media) link.media = spec.media
      link.href = spec.href
      document.head.appendChild(link)
    }
  }
}

function parseBool(raw: string | undefined, fallback: boolean): boolean {
  const norm = raw?.trim().toLowerCase()
  if (norm === 'true') return true
  if (norm === 'false') return false
  return fallback
}

export type PasswordPolicyRule = 'uppercase' | 'lowercase' | 'digit' | 'symbol'

export const PASSWORD_POLICY_ERROR_KEYS: Record<PasswordPolicyRule, string> = {
  uppercase: 'auth.validation.passwordUppercase',
  lowercase: 'auth.validation.passwordLowercase',
  digit: 'auth.validation.passwordDigit',
  symbol: 'auth.validation.passwordSymbol',
}

export function resolvePasswordPolicy(
  passwordPolicy: PasswordPolicyValues | undefined,
  passwordMinLength: number
): PasswordPolicyValues {
  return (
    passwordPolicy ?? {
      minLength: passwordMinLength,
      requireUppercase: false,
      requireLowercase: false,
      requireDigit: false,
      requireSymbol: false,
    }
  )
}

export function getPasswordPolicyViolations(
  password: string,
  policy: PasswordPolicyValues
): PasswordPolicyRule[] {
  const missing: PasswordPolicyRule[] = []
  if (policy.requireUppercase && !/\p{Lu}/u.test(password)) {
    missing.push('uppercase')
  }
  if (policy.requireLowercase && !/\p{Ll}/u.test(password)) {
    missing.push('lowercase')
  }
  if (policy.requireDigit && !/\p{Nd}/u.test(password)) {
    missing.push('digit')
  }
  if (policy.requireSymbol && !/[\p{P}\p{S}]/u.test(password)) {
    missing.push('symbol')
  }
  return missing
}

export function applyPasswordPolicyIssues(
  password: string,
  policy: PasswordPolicyValues,
  addIssue: (message: string) => void,
  t: (key: string) => string
): void {
  for (const rule of getPasswordPolicyViolations(password, policy)) {
    addIssue(t(PASSWORD_POLICY_ERROR_KEYS[rule]))
  }
}

export function parsePublicConfigs(
  items: PublicSysConfigItem[] | undefined,
  defaultSiteName: string
): Omit<PublicConfigValues, 'isLoading'> {
  const byKey = new Map<string, string>()
  for (const item of items ?? []) {
    byKey.set(item.key.toLowerCase(), item.value)
  }

  const rawSiteName = byKey.get('site.name')?.trim()
  const siteName = rawSiteName || defaultSiteName
  const siteLogoUrl = resolvePublicLogoUrl(byKey.get('site.logo_url'))

  const rawReg = byKey.get('feature.registration_enabled')?.trim().toLowerCase()
  const registrationEnabled = rawReg !== 'false'

  const rawMinLen = Number(byKey.get('security.password_min_length'))
  const passwordMinLength = Number.isInteger(rawMinLen)
    ? Math.min(72, Math.max(8, rawMinLen))
    : 8

  const passwordPolicy: PasswordPolicyValues = {
    minLength: passwordMinLength,
    requireUppercase: parseBool(
      byKey.get('security.password_require_uppercase'),
      false
    ),
    requireLowercase: parseBool(
      byKey.get('security.password_require_lowercase'),
      false
    ),
    requireDigit: parseBool(
      byKey.get('security.password_require_digit'),
      false
    ),
    requireSymbol: parseBool(
      byKey.get('security.password_require_symbol'),
      false
    ),
  }

  return {
    siteName,
    siteLogoUrl,
    registrationEnabled,
    passwordMinLength,
    passwordPolicy,
  }
}

/**
 * Loads safe public runtime parameters from /api/v1/configs/public with 60s caching.
 * Gracefully falls back to built-in defaults if the endpoint is unavailable.
 */
export function usePublicConfigs(): PublicConfigValues {
  const { t } = useTranslation()
  const query = useQuery({
    queryKey: PUBLIC_CONFIGS_QUERY_KEY,
    queryFn: () => sysconfigApi.listPublicConfigs(),
    staleTime: 60_000,
    retry: false,
  })

  const defaultSiteName = t('app.name')
  const parsed = useMemo(
    () => parsePublicConfigs(query.data, defaultSiteName),
    [query.data, defaultSiteName]
  )

  return {
    ...parsed,
    isLoading: query.isLoading,
  }
}

/**
 * Keeps the browser document title and favicon synchronized with dynamic site branding parameters.
 */
export function PublicConfigTitleSync() {
  const { siteName, siteLogoUrl } = usePublicConfigs()
  useEffect(() => {
    document.title = siteName
  }, [siteName])
  useEffect(() => {
    syncDocumentFavicon(siteLogoUrl)
  }, [siteLogoUrl])
  return null
}
