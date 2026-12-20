import { useEffect, useState } from 'react'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import {
  type ColumnDef,
  type ColumnFiltersState,
  type PaginationState,
  type SortingState,
  type VisibilityState,
  flexRender,
  getCoreRowModel,
  useReactTable,
} from '@tanstack/react-table'
import { Eye } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { formatDateTime } from '@/lib/datetime'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import {
  DataTableColumnHeader,
  DataTablePagination,
  DataTableToolbar,
} from '@/components/data-table'
import {
  systemApi,
  type OperationLogItem,
  type OperationLogSortBy,
  type SortOrder,
} from '../../api'
import {
  AUDIT_MODULE_KEYS,
  type AuditLogTimeRange,
  getModuleLabel,
  httpStatusBadgeClass,
  methodBadgeClass,
  toUtcHalfOpenRange,
} from '../audit-log-meta'
import { AuditLogDateRangeFilter } from './audit-log-date-range-filter'
import { OperationLogDetailSheet } from './audit-log-detail-sheets'

const SINGLE_SELECT_FILTER_IDS = new Set(['module', 'method'])

function normalizeColumnFilters(
  filters: ColumnFiltersState
): ColumnFiltersState {
  return filters.map((entry) => {
    if (
      !SINGLE_SELECT_FILTER_IDS.has(entry.id) ||
      !Array.isArray(entry.value)
    ) {
      return entry
    }
    const values = entry.value.filter(
      (v): v is string => typeof v === 'string' && v.length > 0
    )
    // 后端仅支持单值查询时保留最新选中项，防止 UI 多选徽标与实际查询条件不一致
    if (values.length <= 1) return entry
    return { ...entry, value: [values[values.length - 1]] }
  })
}

function extractSingleFilterValue(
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

function extractBinaryStatusFilter(
  filters: ColumnFiltersState,
  id: string
): string | undefined {
  const entry = filters.find((f) => f.id === id)
  if (!entry || !Array.isArray(entry.value)) return undefined
  const values = entry.value.filter(
    (v): v is string => typeof v === 'string' && v.length > 0
  )
  // 同时选中 success 与 failed 等价于不限状态
  return values.length === 1 ? values[0] : undefined
}

export interface OperationLogExportFilters {
  search?: string
  module?: string
  method?: string
  status?: string
  start_at?: string
  end_at?: string
}

export function OperationLogsTable({
  enabled = true,
  onFiltersChange,
}: {
  enabled?: boolean
  onFiltersChange?: (filters: OperationLogExportFilters) => void
}) {
  const { t } = useTranslation()
  const [globalFilter, setGlobalFilter] = useState('')
  const [debouncedSearch, setDebouncedSearch] = useState('')
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>([])
  const [dateRange, setDateRange] = useState<AuditLogTimeRange | undefined>(
    undefined
  )
  const [columnVisibility, setColumnVisibility] = useState<VisibilityState>({})
  const [sorting, setSorting] = useState<SortingState>([])
  const [pagination, setPagination] = useState<PaginationState>({
    pageIndex: 0,
    pageSize: 20,
  })
  const [selectedLog, setSelectedLog] = useState<OperationLogItem | null>(null)

  useEffect(() => {
    const trimmed = globalFilter.trim()
    if (!trimmed) {
      setDebouncedSearch('')
      return
    }
    const timer = window.setTimeout(() => {
      setDebouncedSearch(trimmed)
    }, 300)
    return () => window.clearTimeout(timer)
  }, [globalFilter])

  const mod = extractSingleFilterValue(columnFilters, 'module')
  const method = extractSingleFilterValue(columnFilters, 'method')
  const status = extractBinaryStatusFilter(columnFilters, 'status_code')
  const { start_at: startAt, end_at: endAt } = toUtcHalfOpenRange(dateRange)
  const activeSort = sorting[0]
  const sortBy = activeSort?.id as OperationLogSortBy | undefined
  const sortOrder: SortOrder | undefined = activeSort
    ? activeSort.desc
      ? 'desc'
      : 'asc'
    : undefined

  useEffect(() => {
    onFiltersChange?.({
      search: debouncedSearch || undefined,
      module: mod,
      method,
      status,
      start_at: startAt,
      end_at: endAt,
    })
  }, [debouncedSearch, mod, method, status, startAt, endAt, onFiltersChange])

  const query = useQuery({
    queryKey: [
      'audit-logs',
      'operations',
      debouncedSearch,
      mod,
      method,
      status,
      startAt,
      endAt,
      sortBy ?? '',
      sortOrder ?? '',
      pagination.pageIndex,
      pagination.pageSize,
    ],
    queryFn: () =>
      systemApi.listOperationLogs({
        search: debouncedSearch || undefined,
        module: mod,
        method,
        status,
        start_at: startAt,
        end_at: endAt,
        sort_by: sortBy,
        sort_order: sortOrder,
        page: pagination.pageIndex + 1,
        limit: pagination.pageSize,
      }),
    enabled,
    placeholderData: keepPreviousData,
  })

  const columns: ColumnDef<OperationLogItem>[] = [
    {
      accessorKey: 'created_at',
      enableSorting: true,
      meta: { label: t('system.auditLogs.columns.time') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.auditLogs.columns.time')}
        />
      ),
      cell: ({ row }) => (
        <span className='whitespace-nowrap text-muted-foreground'>
          {formatDateTime(row.original.created_at)}
        </span>
      ),
    },
    {
      accessorKey: 'module',
      meta: { label: t('system.auditLogs.columns.module') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.auditLogs.columns.module')}
        />
      ),
      cell: ({ row }) => (
        <Badge variant='outline'>
          {getModuleLabel(t, row.original.module)}
        </Badge>
      ),
    },
    {
      accessorKey: 'method',
      meta: { label: t('system.auditLogs.columns.method') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.auditLogs.columns.method')}
        />
      ),
      cell: ({ row }) => (
        <Badge variant='outline' className={`font-mono ${methodBadgeClass()}`}>
          {row.original.method}
        </Badge>
      ),
    },
    {
      accessorKey: 'path',
      meta: { label: t('system.auditLogs.columns.path') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.auditLogs.columns.path')}
        />
      ),
      cell: ({ row }) => (
        <span className='block max-w-[260px] truncate font-mono text-xs'>
          {row.original.path}
        </span>
      ),
    },
    {
      accessorKey: 'status_code',
      meta: { label: t('system.auditLogs.columns.status') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.auditLogs.columns.status')}
        />
      ),
      cell: ({ row }) => (
        <Badge
          variant='outline'
          className={`font-mono ${httpStatusBadgeClass(row.original.status_code)}`}
        >
          {row.original.status_code}
        </Badge>
      ),
    },
    {
      accessorKey: 'latency_ms',
      enableSorting: true,
      meta: { label: t('system.auditLogs.columns.latency') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.auditLogs.columns.latency')}
        />
      ),
      cell: ({ row }) => (
        <span className='text-xs text-muted-foreground'>
          {row.original.latency_ms} ms
        </span>
      ),
    },
    {
      accessorKey: 'client_ip',
      meta: { label: t('system.auditLogs.columns.clientIp') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.auditLogs.columns.clientIp')}
        />
      ),
      cell: ({ row }) => (
        <span className='font-mono text-xs'>
          {row.original.client_ip || '-'}
        </span>
      ),
    },
    {
      id: 'actions',
      cell: ({ row }) => (
        <div className='flex justify-end'>
          <Button
            variant='ghost'
            className='h-8 w-8 p-0'
            onClick={() => setSelectedLog(row.original)}
          >
            <Eye className='h-4 w-4' />
            <span className='sr-only'>{t('system.auditLogs.view')}</span>
          </Button>
        </div>
      ),
    },
  ]

  const table = useReactTable({
    data: query.data?.items ?? [],
    columns,
    defaultColumn: { enableSorting: false },
    rowCount: query.data?.pagination.total ?? 0,
    state: {
      pagination,
      globalFilter,
      columnFilters,
      columnVisibility,
      sorting,
    },
    manualPagination: true,
    manualFiltering: true,
    manualSorting: true,
    onSortingChange: (updater) => {
      setSorting(updater)
      setPagination((prev) => ({ ...prev, pageIndex: 0 }))
    },
    onPaginationChange: setPagination,
    onColumnVisibilityChange: setColumnVisibility,
    onColumnFiltersChange: (updater) => {
      setColumnFilters((prev) =>
        normalizeColumnFilters(
          typeof updater === 'function' ? updater(prev) : updater
        )
      )
      setPagination((prev) => ({ ...prev, pageIndex: 0 }))
    },
    onGlobalFilterChange: (updater) => {
      setGlobalFilter(updater)
      setPagination((prev) => ({ ...prev, pageIndex: 0 }))
    },
    getCoreRowModel: getCoreRowModel(),
  })

  return (
    <div className='flex flex-1 flex-col gap-4'>
      <DataTableToolbar
        table={table}
        searchPlaceholder={t('system.auditLogs.filters.searchOperations')}
        extraFilters={
          <AuditLogDateRangeFilter
            value={dateRange}
            onChange={(nextRange) => {
              setDateRange(nextRange)
              setPagination((prev) => ({ ...prev, pageIndex: 0 }))
            }}
          />
        }
        hasExtraFilters={Boolean(dateRange?.from)}
        onResetExtraFilters={() => {
          setDateRange(undefined)
          setPagination((prev) => ({ ...prev, pageIndex: 0 }))
        }}
        filters={[
          {
            columnId: 'module',
            title: t('system.auditLogs.columns.module'),
            options: AUDIT_MODULE_KEYS.map((key) => ({
              label: getModuleLabel(t, key),
              value: key,
            })),
          },
          {
            columnId: 'method',
            title: t('system.auditLogs.columns.method'),
            options: [
              { label: 'POST', value: 'POST' },
              { label: 'PUT', value: 'PUT' },
              { label: 'PATCH', value: 'PATCH' },
              { label: 'DELETE', value: 'DELETE' },
            ],
          },
          {
            columnId: 'status_code',
            title: t('system.auditLogs.columns.status'),
            options: [
              {
                label: t('system.auditLogs.filters.success'),
                value: 'success',
              },
              {
                label: t('system.auditLogs.filters.failed'),
                value: 'failed',
              },
            ],
          },
        ]}
      />

      <div className='overflow-hidden rounded-md border'>
        <Table>
          <TableHeader>
            {table.getHeaderGroups().map((headerGroup) => (
              <TableRow key={headerGroup.id}>
                {headerGroup.headers.map((header) => (
                  <TableHead
                    key={header.id}
                    colSpan={header.colSpan}
                    className='first:ps-2.5'
                  >
                    {header.isPlaceholder
                      ? null
                      : flexRender(
                          header.column.columnDef.header,
                          header.getContext()
                        )}
                  </TableHead>
                ))}
              </TableRow>
            ))}
          </TableHeader>
          <TableBody>
            {query.isLoading ? (
              <TableRow>
                <TableCell
                  colSpan={columns.length}
                  className='h-24 text-center'
                >
                  {t('system.common.loading')}
                </TableCell>
              </TableRow>
            ) : table.getRowModel().rows.length ? (
              table.getRowModel().rows.map((row) => (
                <TableRow key={row.id}>
                  {row.getVisibleCells().map((cell) => (
                    <TableCell key={cell.id} className='first:ps-2.5'>
                      {flexRender(
                        cell.column.columnDef.cell,
                        cell.getContext()
                      )}
                    </TableCell>
                  ))}
                </TableRow>
              ))
            ) : (
              <TableRow>
                <TableCell
                  colSpan={columns.length}
                  className='h-24 text-center'
                >
                  {t('system.auditLogs.empty')}
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </div>

      <DataTablePagination table={table} className='mt-auto' />

      <OperationLogDetailSheet
        log={selectedLog}
        onClose={() => setSelectedLog(null)}
      />
    </div>
  )
}
