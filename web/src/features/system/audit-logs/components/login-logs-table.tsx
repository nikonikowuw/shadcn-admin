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
  type LoginLogItem,
  type LoginLogSortBy,
  type SortOrder,
} from '../../api'
import {
  type AuditLogTimeRange,
  statusBadgeClass,
  toUtcHalfOpenRange,
} from '../audit-log-meta'
import { AuditLogDateRangeFilter } from './audit-log-date-range-filter'
import { LoginLogDetailSheet } from './audit-log-detail-sheets'

const SINGLE_SELECT_FILTER_IDS = new Set(['event'])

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
  return values.length === 1 ? values[0] : undefined
}

export function LoginLogsTable({ enabled = true }: { enabled?: boolean }) {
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
  const [selectedLog, setSelectedLog] = useState<LoginLogItem | null>(null)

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

  const event = extractSingleFilterValue(columnFilters, 'event')
  const status = extractBinaryStatusFilter(columnFilters, 'status')
  const { start_at: startAt, end_at: endAt } = toUtcHalfOpenRange(dateRange)
  const activeSort = sorting[0]
  const sortBy = activeSort?.id as LoginLogSortBy | undefined
  const sortOrder: SortOrder | undefined = activeSort
    ? activeSort.desc
      ? 'desc'
      : 'asc'
    : undefined

  const query = useQuery({
    queryKey: [
      'audit-logs',
      'logins',
      debouncedSearch,
      event,
      status,
      startAt,
      endAt,
      sortBy ?? '',
      sortOrder ?? '',
      pagination.pageIndex,
      pagination.pageSize,
    ],
    queryFn: () =>
      systemApi.listLoginLogs({
        search: debouncedSearch || undefined,
        event,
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

  const columns: ColumnDef<LoginLogItem>[] = [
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
      accessorKey: 'email',
      meta: { label: t('system.auditLogs.columns.email') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.auditLogs.columns.email')}
        />
      ),
      cell: ({ row }) => (
        <span className='font-medium'>{row.original.email || '-'}</span>
      ),
    },
    {
      accessorKey: 'event',
      meta: { label: t('system.auditLogs.columns.event') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.auditLogs.columns.event')}
        />
      ),
      cell: ({ row }) => (
        <Badge variant='outline'>
          {t(`system.auditLogs.events.${row.original.event}`, {
            defaultValue: row.original.event,
          })}
        </Badge>
      ),
    },
    {
      accessorKey: 'status',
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
          className={statusBadgeClass(row.original.status === 'success')}
        >
          {t(`system.auditLogs.statuses.${row.original.status}`, {
            defaultValue: row.original.status,
          })}
        </Badge>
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
      accessorKey: 'fail_reason',
      meta: { label: t('system.auditLogs.columns.failReason') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.auditLogs.columns.failReason')}
        />
      ),
      cell: ({ row }) => (
        <span className='block max-w-[220px] truncate text-xs text-muted-foreground'>
          {row.original.fail_reason || '-'}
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
        searchPlaceholder={t('system.auditLogs.filters.searchLogins')}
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
            columnId: 'event',
            title: t('system.auditLogs.columns.event'),
            options: [
              { label: t('system.auditLogs.events.login'), value: 'login' },
              { label: t('system.auditLogs.events.logout'), value: 'logout' },
              {
                label: t('system.auditLogs.events.register'),
                value: 'register',
              },
              { label: t('system.auditLogs.events.setup'), value: 'setup' },
              {
                label: t('system.auditLogs.events.refresh_failed'),
                value: 'refresh_failed',
              },
            ],
          },
          {
            columnId: 'status',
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

      <LoginLogDetailSheet
        log={selectedLog}
        onClose={() => setSelectedLog(null)}
      />
    </div>
  )
}
