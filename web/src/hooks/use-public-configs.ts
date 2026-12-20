import { useEffect, useMemo } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import {
  type PublicSysConfigItem,
  sysconfigApi,
} from '@/features/system/sysconfig-api'

export const PUBLIC_CONFIGS_QUERY_KEY = ['public-configs'] as const

export interface PasswordPolicyValues {
  minLength: number
  requireUppercase: boolean
  requireLowercase: boolean
  requireDigit: boolean
  requireSymbol: boolean
}

export interface PublicConfigValues {
  siteName: string
  registrationEnabled: boolean
  passwordMinLength: number
  passwordPolicy: PasswordPolicyValues
  isLoading: boolean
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
 * Keeps the browser document title synchronized with the dynamic site.name parameter.
 */
export function PublicConfigTitleSync() {
  const { siteName } = usePublicConfigs()
  useEffect(() => {
    document.title = siteName
  }, [siteName])
  return null
}
