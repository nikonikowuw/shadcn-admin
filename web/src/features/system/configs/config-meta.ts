import { z } from 'zod'
import type { ConfigValueType } from '../sysconfig-api'

export const CONFIGS_TABS = [
  'parameters',
  'branding',
  'policies',
  'auth',
] as const

export type ConfigsTab = (typeof CONFIGS_TABS)[number]

export const configsSearchSchema = z.object({
  tab: z.enum(CONFIGS_TABS).optional().catch(undefined),
})

export type ConfigsSearchParams = z.infer<typeof configsSearchSchema>

export const SYSTEM_BADGE_CLASS =
  'border-indigo-500/25 bg-indigo-500/10 text-indigo-700 dark:text-indigo-300'

export function configTypeBadgeClass(type: ConfigValueType): string {
  switch (type) {
    case 'string':
      return 'border-sky-500/25 bg-sky-500/10 text-sky-700 dark:text-sky-300'
    case 'number':
      return 'border-amber-500/25 bg-amber-500/10 text-amber-700 dark:text-amber-300'
    case 'boolean':
      return 'border-emerald-500/25 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
    case 'json':
      return 'border-violet-500/25 bg-violet-500/10 text-violet-700 dark:text-violet-300'
  }
}

export function visibilityBadgeClass(isPublic: boolean): string {
  return isPublic
    ? 'border-teal-500/25 bg-teal-500/10 text-teal-700 dark:text-teal-300'
    : 'border-amber-500/25 bg-amber-500/10 text-amber-700 dark:text-amber-300'
}
