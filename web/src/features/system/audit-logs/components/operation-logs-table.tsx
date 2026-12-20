import { useEffect, useRef, useState } from 'react'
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
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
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
  type AuditLogsSearchParams,
  type AuditLogTimeRange,
  VALID_PAGE_SIZES,
  extractBinaryStatusFilter,
  extractSingleFilterValue,
  getActionLabel,
  getModuleLabel,
  httpStatusBadgeClass,
  methodBadgeClass,
  normalizeSingleSelectFilters,
  parseAuditDateRange,
  toUtcHalfOpenRange,
} from '../audit-log-meta'
import { AuditLogDateRangeFilter } from './audit-log-date-range-filter'
import { OperationLogDetailSheet } from './audit-log-detail-sheets'

const SINGLE_SELECT_FILTER_IDS = new Set(['module', 'method'])
const VALID_SORT_BY = new Set<string>(['created_at', 'latency_ms'])

function buildInitialFilters(
  initial?: AuditLogsSearchParams
): ColumnFiltersState {
  const filters: ColumnFiltersState = []
  if (initial?.module) filters.push({ id: 'module', value: [initial.module] })
  if (initial?.method) {
    filters.push({ id: 'method', value: [initial.method.toUpperCase()] })
  }
  if (initial?.status === 'success' || initial?.status === 'failed') {
    filters.push({ id: 'status_code', value: [initial.status] })
  }
  return filters
}

function buildInitialSorting(initial?: AuditLogsSearchParams): SortingState {
  if (!initial?.sort_by || !VALID_SORT_BY.has(initial.sort_by)) return []
  return [{ id: initial.sort_by, desc: initial.sort_order !== 'asc' }]
}

function buildInitialPagination(
  initial?: AuditLogsSearchParams
): PaginationState {
  const pageSize =
    initial?.limit && VALID_PAGE_SIZES.has(initial.limit) ? initial.limit : 20
  const pageIndex =
    initial?.page && Number.isInteger(initial.page) && initial.page > 0
      ? initial.page - 1
      : 0
  return { pageIndex, pageSize }
}

function isInteractiveTarget(target: EventTarget | null): boolean {
  return (
    target instanceof HTMLElement &&
    target.closest('button, a, input, [role="button"]') !== null
  )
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
  initialSearch,
  onFiltersChange,
  onStateChange,
}: {
  enabled?: boolean
  initialSearch?: AuditLogsSearchParams
  onFiltersChange?: (filters: OperationLogExportFilters) => void
  onStateChange?: (state: AuditLogsSearchParams) => void
}) {
  const { t } = useTranslation()
  const initialQuery = initialSearch?.search?.trim() ?? ''
  const [globalFilter, setGlobalFilter] = useState(initialQuery)
  const [debouncedSearch, setDebouncedSearch] = useState(initialQuery)
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>(() =>
    buildInitialFilters(initialSearch)
  )
  const [dateRange, setDateRange] = useState<AuditLogTimeRange | undefined>(
    () => parseAuditDateRange(initialSearch?.start_at, initialSearch?.end_at)
  )
  const [columnVisibility, setColumnVisibility] = useState<VisibilityState>({})
  const [sorting, setSorting] = useState<SortingState>(() =>
    buildInitialSorting(initialSearch)
  )
  const [pagination, setPagination] = useState<PaginationState>(() =>
    buildInitialPagination(initialSearch)
  )
  const [selectedLog, setSelectedLog] = useState<OperationLogItem | null>(null)
  const lastDebouncedRef = useRef(initialQuery)

  useEffect(() => {
    const trimmed = globalFilter.trim()
    if (trimmed === lastDebouncedRef.current) return

    const commitSearch = () => {
      lastDebouncedRef.current = trimmed
      setDebouncedSearch(trimmed)
      setPagination((prev) =>
        prev.pageIndex === 0 ? prev : { ...prev, pageIndex: 0 }
      )
    }

    if (!trimmed) {
      commitSearch()
      return
    }
    const timer = window.setTimeout(commitSearch, 300)
    return () => window.clearTimeout(timer)
  }, [globalFilter])

  const liveSearch = globalFilter.trim()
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

  // Sync live (un-debounced) search so clicking Export immediately after typing uses the visible query.
  useEffect(() => {
    onFiltersChange?.({
      search: liveSearch || undefined,
      module: mod,
      method,
      status,
      start_at: startAt,
      end_at: endAt,
    })
  }, [liveSearch, mod, method, status, startAt, endAt, onFiltersChange])

  useEffect(() => {
    if (!enabled) return
    onStateChange?.({
      tab: 'operations',
      search: debouncedSearch || undefined,
      module: mod,
      method,
      status: status === 'success' || status === 'failed' ? status : undefined,
      start_at: startAt,
      end_at: endAt,
      sort_by: sortBy,
      sort_order: sortOrder,
      page: pagination.pageIndex > 0 ? pagination.pageIndex + 1 : undefined,
      limit: pagination.pageSize !== 20 ? pagination.pageSize : undefined,
    })
  }, [
    enabled,
    debouncedSearch,
    mod,
    method,
    status,
    startAt,
    endAt,
    sortBy,
    sortOrder,
    pagination.pageIndex,
    pagination.pageSize,
    onStateChange,
  ])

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
        <span className='whitespace-nowrap text-muted-foreground tabular-nums'>
          {formatDateTime(row.original.created_at)}
        </span>
      ),
    },
    {
      accessorKey: 'actor_email',
      meta: { label: t('system.auditLogs.columns.actor') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.auditLogs.columns.actor')}
        />
      ),
      cell: ({ row }) => (
        <span
          className='block max-w-[180px] truncate text-xs text-muted-foreground'
          title={row.original.actor_email || undefined}
        >
          {row.original.actor_email || '-'}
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
      accessorKey: 'action',
      meta: { label: t('system.auditLogs.columns.action') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.auditLogs.columns.action')}
        />
      ),
      cell: ({ row }) => (
        <span className='text-xs text-muted-foreground'>
          {getActionLabel(t, row.original.action)}
        </span>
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
        <span
          className='block max-w-[260px] truncate font-mono text-xs'
          title={row.original.path}
        >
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
          className={`font-mono tabular-nums ${httpStatusBadgeClass(row.original.status_code)}`}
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
          className='justify-end'
        />
      ),
      cell: ({ row }) => (
        <span className='block text-end text-xs text-muted-foreground tabular-nums'>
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
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant='ghost'
                className='h-9 w-9 p-0'
                aria-label={t('system.auditLogs.view')}
                onClick={() => setSelectedLog(row.original)}
              >
                <Eye className='h-4 w-4' aria-hidden='true' />
              </Button>
            </TooltipTrigger>
            <TooltipContent>{t('system.auditLogs.view')}</TooltipContent>
          </Tooltip>
        </div>
      ),
    },
  ]

  // eslint-disable-next-line react-hooks/incompatible-library -- TanStack Table's table instance is intentionally excluded from compiler memoization.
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
        normalizeSingleSelectFilters(
          typeof updater === 'function' ? updater(prev) : updater,
          SINGLE_SELECT_FILTER_IDS
        )
      )
      setPagination((prev) => ({ ...prev, pageIndex: 0 }))
    },
    onGlobalFilterChange: setGlobalFilter,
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
            selectionMode: 'single',
            options: AUDIT_MODULE_KEYS.map((key) => ({
              label: getModuleLabel(t, key),
              value: key,
            })),
          },
          {
            columnId: 'method',
            title: t('system.auditLogs.columns.method'),
            selectionMode: 'single',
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
                    className={
                      header.column.id === 'actions'
                        ? 'sticky end-0 bg-background'
                        : 'first:ps-2.5'
                    }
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
            ) : query.isError ? (
              <TableRow>
                <TableCell
                  colSpan={columns.length}
                  className='h-24 text-center'
                >
                  <div
                    role='alert'
                    className='flex flex-col items-center gap-2'
                  >
                    <p className='text-sm text-destructive'>
                      {t('system.auditLogs.loadError')}
                    </p>
                    <Button
                      size='sm'
                      variant='outline'
                      onClick={() => void query.refetch()}
                    >
                      {t('system.auditLogs.retry')}
                    </Button>
                  </div>
                </TableCell>
              </TableRow>
            ) : table.getRowModel().rows.length ? (
              table.getRowModel().rows.map((row) => (
                <TableRow
                  key={row.id}
                  className='group cursor-pointer'
                  onClick={(e) => {
                    if (isInteractiveTarget(e.target)) return
                    setSelectedLog(row.original)
                  }}
                >
                  {row.getVisibleCells().map((cell) => (
                    <TableCell
                      key={cell.id}
                      className={
                        cell.column.id === 'actions'
                          ? 'sticky end-0 bg-background group-hover:bg-muted/50'
                          : 'first:ps-2.5'
                      }
                    >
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
