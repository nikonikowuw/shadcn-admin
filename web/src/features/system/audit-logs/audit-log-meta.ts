import { z } from 'zod'
import type { ColumnFiltersState } from '@tanstack/react-table'
import type { TFunction } from 'i18next'
import type { DateRange } from 'react-day-picker'

export type AuditTab = 'operations' | 'logins'

export const auditLogsSearchSchema = z.object({
  tab: z.enum(['operations', 'logins']).optional(),
  search: z.string().optional(),
  module: z.string().optional(),
  method: z.string().optional(),
  event: z.string().optional(),
  status: z.enum(['success', 'failed']).optional(),
  start_at: z.string().optional(),
  end_at: z.string().optional(),
  sort_by: z.string().optional(),
  sort_order: z.enum(['asc', 'desc']).optional(),
  page: z.coerce.number().int().positive().optional(),
  limit: z.coerce.number().int().positive().max(100).optional(),
})

export interface AuditLogTimeRange {
  from?: Date
  to?: Date
  /**
   * When true, from/to represent exact local timestamps with second precision
   * (inclusive end second, mapped to [start, end + 1s) in UTC).
   * When false or omitted, from/to represent whole local calendar days.
   */
  exact?: boolean
}

export interface AuditLogTimeRangeParams {
  start_at?: string
  end_at?: string
}

export interface AuditLogsSearchParams {
  tab?: AuditTab
  search?: string
  module?: string
  method?: string
  event?: string
  status?: 'success' | 'failed'
  start_at?: string
  end_at?: string
  sort_by?: string
  sort_order?: 'asc' | 'desc'
  page?: number
  limit?: number
}

/**
 * Converts a browser-local calendar or timestamp range into UTC RFC3339
 * half-open bounds [start_at, end_at).
 */
export function toUtcHalfOpenRange(
  range: AuditLogTimeRange | DateRange | undefined
): AuditLogTimeRangeParams {
  if (!range?.from) {
    return {}
  }
  const exact = 'exact' in range && Boolean(range.exact)
  if (exact) {
    const startSec = Math.floor(range.from.getTime() / 1000) * 1000
    const endRaw = range.to ?? range.from
    const endExclusiveSec = Math.floor(endRaw.getTime() / 1000) * 1000 + 1000
    if (startSec >= endExclusiveSec) {
      return {}
    }
    return {
      start_at: new Date(startSec).toISOString(),
      end_at: new Date(endExclusiveSec).toISOString(),
    }
  }
  const startLocal = new Date(
    range.from.getFullYear(),
    range.from.getMonth(),
    range.from.getDate()
  )
  const endDay = range.to ?? range.from
  const endExclusiveLocal = new Date(
    endDay.getFullYear(),
    endDay.getMonth(),
    endDay.getDate() + 1
  )
  return {
    start_at: startLocal.toISOString(),
    end_at: endExclusiveLocal.toISOString(),
  }
}

function isLocalMidnight(d: Date): boolean {
  return d.getHours() === 0 && d.getMinutes() === 0 && d.getSeconds() === 0
}

/**
 * Parses URL half-open UTC bounds [start_at, end_at) back into a local
 * AuditLogTimeRange for hydrating the date-range filter control.
 */
export function parseAuditDateRange(
  startAt?: string,
  endAt?: string
): AuditLogTimeRange | undefined {
  if (!startAt) return undefined
  const from = new Date(startAt)
  if (Number.isNaN(from.getTime())) return undefined
  if (!endAt) return { from, to: from, exact: !isLocalMidnight(from) }

  const endExclusive = new Date(endAt)
  if (Number.isNaN(endExclusive.getTime()) || from >= endExclusive) {
    return undefined
  }

  // Whole-day presets encode [local midnight, next local midnight).
  if (isLocalMidnight(from) && isLocalMidnight(endExclusive)) {
    const inclusiveEnd = new Date(
      endExclusive.getFullYear(),
      endExclusive.getMonth(),
      endExclusive.getDate() - 1
    )
    if (inclusiveEnd >= from) {
      return { from, to: inclusiveEnd, exact: false }
    }
  }

  const inclusiveEnd = new Date(endExclusive.getTime() - 1000)
  return {
    from,
    to: inclusiveEnd >= from ? inclusiveEnd : from,
    exact: true,
  }
}

/**
 * Keeps only the most recently selected value for backend single-value filters.
 */
export function normalizeSingleSelectFilters(
  filters: ColumnFiltersState,
  singleSelectIds: ReadonlySet<string>
): ColumnFiltersState {
  return filters.map((entry) => {
    if (!singleSelectIds.has(entry.id) || !Array.isArray(entry.value)) {
      return entry
    }
    const values = entry.value.filter(
      (v): v is string => typeof v === 'string' && v.length > 0
    )
    if (values.length <= 1) return entry
    return { ...entry, value: [values[values.length - 1]] }
  })
}

export function extractSingleFilterValue(
  filters: ColumnFiltersState,
  id: string
): string | undefined {
  const entry = filters.find((f) => f.id === id)
  if (!entry) return undefined
  if (Array.isArray(entry.value)) {
    const values = entry.value.filter(
      (v): v is string => typeof v === 'string' && v.length > 0
    )
    return values.length > 0 ? values[values.length - 1] : undefined
  }
  return typeof entry.value === 'string' && entry.value
    ? entry.value
    : undefined
}

/**
 * Treats selecting both success and failed simultaneously as no status filter.
 */
export function extractBinaryStatusFilter(
  filters: ColumnFiltersState,
  id: string
): string | undefined {
  const entry = filters.find((f) => f.id === id)
  if (!entry || !Array.isArray(entry.value)) return undefined
  const values = entry.value.filter(
    (v): v is string => typeof v === 'string' && v.length > 0
  )
  return values.length === 1 ? values[0] : undefined
}

// 与 server/internal/modules/*/routes.go 中所有可能产生写操作审计的路由前缀保持一致
export const AUDIT_MODULE_KEYS = [
  'users',
  'roles',
  'permissions',
  'api-keys',
  'auth',
  'configs',
  'dicts',
  'files',
  'tasks',
  'audit-logs',
  'notifications',
  'announcements',
] as const

export const VALID_PAGE_SIZES = new Set([10, 20, 30, 40, 50])

export function getModuleLabel(t: TFunction, module?: string | null): string {
  if (!module) return '-'
  return t(`system.auditLogs.modules.${module}`, { defaultValue: module })
}

export function getActionLabel(t: TFunction, action?: string | null): string {
  if (!action) return '-'
  return t(`system.auditLogs.actions.${action}`, { defaultValue: action })
}

export function getRoleLabel(t: TFunction, role?: string | null): string {
  if (!role) return '-'
  return t(`system.auditLogs.roles.${role}`, { defaultValue: role })
}

export function methodBadgeClass(): string {
  return 'border-border bg-muted/30 text-muted-foreground'
}

export function httpStatusBadgeClass(statusCode: number): string {
  if (statusCode >= 500) {
    return 'border-rose-500/20 bg-rose-500/8 text-rose-700 dark:text-rose-300'
  }
  if (statusCode >= 400) {
    return 'border-amber-500/20 bg-amber-500/8 text-amber-700 dark:text-amber-300'
  }
  return 'border-emerald-500/20 bg-emerald-500/8 text-emerald-700 dark:text-emerald-300'
}

export function statusBadgeClass(ok: boolean): string {
  return ok
    ? 'border-emerald-500/20 bg-emerald-500/8 text-emerald-700 dark:text-emerald-300'
    : 'border-rose-500/20 bg-rose-500/8 text-rose-700 dark:text-rose-300'
}
