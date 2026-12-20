import { useEffect, useState } from 'react'
import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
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
import {
  Ban,
  Download,
  MoreHorizontal,
  RefreshCw,
  RotateCcw,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { isApiError } from '@/lib/api-client'
import { formatDateTime } from '@/lib/datetime'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  DataTableColumnHeader,
  DataTablePagination,
  DataTableToolbar,
} from '@/components/data-table'
import { Header } from '@/components/layout/header'
import { HeaderActions } from '@/components/layout/header-actions'
import { Main } from '@/components/layout/main'
import { Search } from '@/components/search'
import { usePermission } from '@/components/use-permission'
import {
  type AsyncTaskDTO,
  type AsyncTaskSortBy,
  type AsyncTaskSortOrder,
  type AsyncTaskStatus,
  cancelTask,
  downloadTaskArtifact,
  listTasks,
  retryTask,
} from './api'
import { useTaskEvents } from './use-task-events'

function formatBytes(bytes?: number): string {
  if (!bytes || bytes <= 0) return ''
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

function statusBadgeVariant(
  status: AsyncTaskStatus
): 'default' | 'secondary' | 'destructive' | 'outline' {
  switch (status) {
    case 'succeeded':
      return 'default'
    case 'running':
    case 'pending':
      return 'secondary'
    case 'failed':
      return 'destructive'
    default:
      return 'outline'
  }
}

// 后端仅接受单值 status，多选时保留最后一次选择，避免徽标与实际查询条件不一致。
function normalizeStatusFilter(
  filters: ColumnFiltersState
): ColumnFiltersState {
  return filters.map((entry) => {
    if (entry.id !== 'status' || !Array.isArray(entry.value)) return entry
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

const STATUS_FILTER_VALUES: AsyncTaskStatus[] = [
  'pending',
  'running',
  'succeeded',
  'failed',
  'cancelled',
]

export function SystemTasksPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const canReadAll = usePermission('async_task:read_all')
  const canManage = usePermission('async_task:manage')
  const canDownloadAll = usePermission('async_task:download_all')

  const [scope, setScope] = useState<'mine' | 'all'>('mine')
  const [globalFilter, setGlobalFilter] = useState('')
  const [debouncedSearch, setDebouncedSearch] = useState('')
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>([])
  const [columnVisibility, setColumnVisibility] = useState<VisibilityState>({})
  const [sorting, setSorting] = useState<SortingState>([])
  const [pagination, setPagination] = useState<PaginationState>({
    pageIndex: 0,
    pageSize: 20,
  })

  useTaskEvents(true)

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

  const effectiveScope = canReadAll ? scope : 'mine'
  const statusFilter = extractSingleFilterValue(columnFilters, 'status')
  const activeSort = sorting[0]
  const sortBy = activeSort?.id as AsyncTaskSortBy | undefined
  const sortOrder: AsyncTaskSortOrder | undefined = activeSort
    ? activeSort.desc
      ? 'desc'
      : 'asc'
    : undefined

  const tasksQuery = useQuery({
    queryKey: [
      'system',
      'tasks',
      {
        scope: effectiveScope,
        status: statusFilter ?? '',
        search: debouncedSearch,
        sort_by: sortBy ?? '',
        sort_order: sortOrder ?? '',
        page: pagination.pageIndex + 1,
        limit: pagination.pageSize,
      },
    ],
    queryFn: () =>
      listTasks({
        scope: effectiveScope,
        status: (statusFilter as AsyncTaskStatus | undefined) ?? '',
        search: debouncedSearch || undefined,
        sort_by: sortBy,
        sort_order: sortOrder,
        page: pagination.pageIndex + 1,
        limit: pagination.pageSize,
      }),
    placeholderData: keepPreviousData,
  })

  const cancelMutation = useMutation({
    mutationFn: (id: string) => cancelTask(id),
    onSuccess: () => {
      toast.success(t('system.tasks.toast.cancelRequested'))
      void queryClient.invalidateQueries({ queryKey: ['system', 'tasks'] })
    },
  })

  const retryMutation = useMutation({
    mutationFn: (id: string) => retryTask(id),
    onSuccess: () => {
      toast.success(t('system.tasks.toast.retryQueued'))
      void queryClient.invalidateQueries({ queryKey: ['system', 'tasks'] })
    },
  })

  const handleDownload = async (task: AsyncTaskDTO) => {
    try {
      await downloadTaskArtifact(task)
    } catch (err) {
      toast.error(
        isApiError(err) ? err.message : t('system.tasks.toast.downloadFailed')
      )
    }
  }

  const columns: ColumnDef<AsyncTaskDTO>[] = [
    {
      accessorKey: 'title',
      meta: { label: t('system.tasks.columns.title') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.tasks.columns.title')}
        />
      ),
      cell: ({ row }) => (
        <div>
          <div className='font-medium'>{row.original.title}</div>
          <div className='text-xs text-muted-foreground'>
            {row.original.task_type}
          </div>
          {row.original.error_message ? (
            <div className='mt-1 text-xs text-destructive'>
              {row.original.error_message}
            </div>
          ) : null}
        </div>
      ),
    },
    {
      accessorKey: 'status',
      meta: { label: t('system.tasks.columns.status') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.tasks.columns.status')}
        />
      ),
      cell: ({ row }) => (
        <div>
          <Badge variant={statusBadgeVariant(row.original.status)}>
            {t(`system.tasks.status.${row.original.status}`)}
          </Badge>
          {row.original.cancel_requested &&
          row.original.status === 'running' ? (
            <div className='mt-1 text-xs text-muted-foreground'>
              {t('system.tasks.cancelling')}
            </div>
          ) : null}
        </div>
      ),
    },
    {
      id: 'progress',
      meta: { label: t('system.tasks.columns.progress') },
      header: () => (
        <div className='min-w-44'>{t('system.tasks.columns.progress')}</div>
      ),
      cell: ({ row }) => (
        <div>
          <div className='flex items-center gap-2'>
            <div className='h-2 w-full overflow-hidden rounded-full bg-muted'>
              <div
                className='h-full bg-primary transition-all duration-300'
                style={{ width: `${row.original.progress}%` }}
              />
            </div>
            <span className='w-9 text-end text-xs text-muted-foreground tabular-nums'>
              {row.original.progress}%
            </span>
          </div>
          {row.original.stage ? (
            <div className='mt-1 text-xs text-muted-foreground'>
              {row.original.stage}
            </div>
          ) : null}
        </div>
      ),
    },
    {
      id: 'queue',
      meta: { label: t('system.tasks.columns.queue') },
      header: () => <div>{t('system.tasks.columns.queue')}</div>,
      cell: ({ row }) => (
        <div className='text-xs'>
          <div>{row.original.queue_name}</div>
          <div className='text-muted-foreground'>
            {row.original.attempt}/{row.original.max_attempts}
          </div>
        </div>
      ),
    },
    {
      id: 'artifact',
      meta: { label: t('system.tasks.columns.artifact') },
      header: () => <div>{t('system.tasks.columns.artifact')}</div>,
      cell: ({ row }) => {
        const task = row.original
        if (task.has_artifact) {
          return (
            <div className='text-xs'>
              <div className='max-w-44 truncate'>{task.artifact_name}</div>
              <div className='text-muted-foreground'>
                {formatBytes(task.artifact_size)}
              </div>
            </div>
          )
        }
        if (task.artifact_expired) {
          return (
            <span className='text-xs text-muted-foreground'>
              {t('system.tasks.artifactExpired')}
            </span>
          )
        }
        return <span className='text-xs text-muted-foreground'>—</span>
      },
    },
    {
      accessorKey: 'created_at',
      enableSorting: true,
      meta: { label: t('system.common.createdAt') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.common.createdAt')}
        />
      ),
      cell: ({ row }) => (
        <span className='text-xs whitespace-nowrap text-muted-foreground'>
          {formatDateTime(row.original.created_at)}
        </span>
      ),
    },
    {
      id: 'actions',
      cell: ({ row }) => {
        const task = row.original
        const isMineScope = effectiveScope === 'mine'
        const canCancel =
          (task.status === 'pending' || task.status === 'running') &&
          !task.cancel_requested &&
          (isMineScope || canManage)
        const canRetry =
          (task.status === 'failed' || task.status === 'cancelled') &&
          (isMineScope || canManage)
        const canDownload = task.has_artifact && (isMineScope || canDownloadAll)
        if (!canCancel && !canRetry && !canDownload) return null
        return (
          <div className='flex justify-end'>
            <DropdownMenu modal={false}>
              <DropdownMenuTrigger asChild>
                <Button variant='ghost' className='h-8 w-8 p-0'>
                  <MoreHorizontal className='h-4 w-4' />
                  <span className='sr-only'>{t('system.common.actions')}</span>
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align='end' className='w-[180px]'>
                {canDownload ? (
                  <DropdownMenuItem onClick={() => void handleDownload(task)}>
                    <Download className='mr-2 h-4 w-4' />
                    {t('system.tasks.actions.download')}
                  </DropdownMenuItem>
                ) : null}
                {canRetry ? (
                  <DropdownMenuItem
                    onClick={() => retryMutation.mutate(task.id)}
                    disabled={retryMutation.isPending}
                  >
                    <RotateCcw className='mr-2 h-4 w-4' />
                    {t('system.tasks.actions.retry')}
                  </DropdownMenuItem>
                ) : null}
                {canCancel ? (
                  <DropdownMenuItem
                    onClick={() => cancelMutation.mutate(task.id)}
                    disabled={cancelMutation.isPending}
                  >
                    <Ban className='mr-2 h-4 w-4' />
                    {t('system.tasks.actions.cancel')}
                  </DropdownMenuItem>
                ) : null}
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
        )
      },
    },
  ]

  // eslint-disable-next-line react-hooks/incompatible-library -- TanStack Table's table instance is intentionally excluded from compiler memoization.
  const table = useReactTable({
    data: tasksQuery.data?.items ?? [],
    columns,
    defaultColumn: { enableSorting: false },
    rowCount: tasksQuery.data?.pagination.total ?? 0,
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
        normalizeStatusFilter(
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
    <>
      <Header fixed>
        <Search />
        <HeaderActions />
      </Header>

      <Main className='flex flex-1 flex-col gap-4 sm:gap-6'>
        <div className='flex flex-wrap items-end justify-between gap-3'>
          <div>
            <h2 className='text-2xl font-bold tracking-tight'>
              {t('system.tasks.title')}
            </h2>
            <p className='text-muted-foreground'>
              {t('system.tasks.description')}
            </p>
          </div>
          <Button
            variant='outline'
            onClick={() => void tasksQuery.refetch()}
            disabled={tasksQuery.isFetching}
          >
            <RefreshCw
              className={`me-2 h-4 w-4 ${tasksQuery.isFetching ? 'animate-spin' : ''}`}
            />
            {t('system.tasks.actions.refresh')}
          </Button>
        </div>

        <div className='flex flex-1 flex-col gap-4'>
          {canReadAll ? (
            <Tabs
              value={scope}
              onValueChange={(value) => {
                setScope(value as 'mine' | 'all')
                setPagination((prev) => ({ ...prev, pageIndex: 0 }))
              }}
            >
              <TabsList>
                <TabsTrigger value='mine'>
                  {t('system.tasks.scope.mine')}
                </TabsTrigger>
                <TabsTrigger value='all'>
                  {t('system.tasks.scope.all')}
                </TabsTrigger>
              </TabsList>
            </Tabs>
          ) : null}

          <DataTableToolbar
            table={table}
            searchPlaceholder={t('system.tasks.filters.searchPlaceholder')}
            filters={[
              {
                columnId: 'status',
                title: t('system.common.status'),
                options: STATUS_FILTER_VALUES.map((status) => ({
                  label: t(`system.tasks.status.${status}`),
                  value: status,
                })),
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
                {tasksQuery.isLoading ? (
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
                      {t('system.tasks.empty')}
                    </TableCell>
                  </TableRow>
                )}
              </TableBody>
            </Table>
          </div>

          <DataTablePagination table={table} className='mt-auto' />
        </div>
      </Main>
    </>
  )
}
