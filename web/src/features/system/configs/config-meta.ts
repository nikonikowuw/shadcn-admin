import { z } from 'zod'

export const CONFIGS_TABS = ['branding', 'policies', 'auth'] as const

export type ConfigsTab = (typeof CONFIGS_TABS)[number]

export const configsSearchSchema = z.object({
  tab: z.enum(CONFIGS_TABS).optional().catch(undefined),
})
