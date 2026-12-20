import type { Row } from '@tanstack/react-table'

export const STATUS_FILTER_VALUES = ['active', 'disabled'] as const

export function matchesDictStatusFilter<T>(
  row: Row<T>,
  _id: string,
  value: unknown
): boolean {
  if (!Array.isArray(value) || value.length === 0) return true
  return value.includes(row.getValue('status'))
}
