import { useEffect, useMemo } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import {
  type PublicSysConfigItem,
  sysconfigApi,
} from '@/features/system/sysconfig-api'

export const PUBLIC_CONFIGS_QUERY_KEY = ['public-configs'] as const

export interface PublicConfigValues {
  siteName: string
  registrationEnabled: boolean
  passwordMinLength: number
  isLoading: boolean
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

  return {
    siteName,
    registrationEnabled,
    passwordMinLength,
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
