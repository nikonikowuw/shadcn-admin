import type { TFunction } from 'i18next'
import type { DateRange } from 'react-day-picker'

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
  return 'border-border bg-muted/30 text-muted-foreground'
}

export function statusBadgeClass(ok: boolean): string {
  return ok
    ? 'border-emerald-500/20 bg-emerald-500/8 text-emerald-700 dark:text-emerald-300'
    : 'border-rose-500/20 bg-rose-500/8 text-rose-700 dark:text-rose-300'
}
