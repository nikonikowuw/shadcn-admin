import { useCallback, useEffect, useMemo, useState } from 'react'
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
  type RowSelectionState,
  type SortingState,
  type VisibilityState,
  flexRender,
  getCoreRowModel,
  useReactTable,
} from '@tanstack/react-table'
import {
  Download,
  Eye,
  Loader2,
  MoreHorizontal,
  RefreshCw,
  Trash2,
  Upload,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { isApiError } from '@/lib/api-client'
import { formatDateTime } from '@/lib/datetime'
import { handleClientError } from '@/lib/query-client'
import { cn } from '@/lib/utils'
import { useAuthenticatedObjectUrl } from '@/hooks/use-authenticated-object-url'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { ConfirmDialog } from '@/components/confirm-dialog'
import {
  DataTableBulkActions,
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
  batchDeleteFiles,
  deleteFile,
  downloadFile,
  type FileCategory,
  type FileSortBy,
  type FileSortOrder,
  type FileVisibility,
  formatFileSize,
  listFiles,
  type StoredFileDTO,
} from './api'
import { FileUploadDialog } from './upload-dialog'

const SAFE_PREVIEW_MIMES = new Set([
  'image/jpeg',
  'image/png',
  'image/gif',
  'image/webp',
])

const CATEGORY_FILTER_VALUES: FileCategory[] = [
  'attachment',
  'avatar',
  'branding',
  'import',
  'export',
]

const SKELETON_ROW_COUNT = 5

const EXPIRED_BADGE_CLASS =
  'border-rose-500/25 bg-rose-500/10 text-rose-700 dark:text-rose-300'

function categoryBadgeClass(category: FileCategory): string {
  switch (category) {
    case 'avatar':
      return 'border-indigo-500/25 bg-indigo-500/10 text-indigo-700 dark:text-indigo-300'
    case 'branding':
      return 'border-violet-500/25 bg-violet-500/10 text-violet-700 dark:text-violet-300'
    case 'import':
      return 'border-amber-500/25 bg-amber-500/10 text-amber-700 dark:text-amber-300'
    case 'export':
      return 'border-sky-500/25 bg-sky-500/10 text-sky-700 dark:text-sky-300'
    default:
      return 'border-slate-500/25 bg-slate-500/10 text-slate-700 dark:text-slate-300'
  }
}

function visibilityBadgeClass(visibility: FileVisibility): string {
  return visibility === 'authenticated'
    ? 'border-teal-500/25 bg-teal-500/10 text-teal-700 dark:text-teal-300'
    : 'border-amber-500/25 bg-amber-500/10 text-amber-700 dark:text-amber-300'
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

function ImagePreviewBody({ file }: { file: StoredFileDTO }) {
  const { t } = useTranslation()
  const { url, isLoading, error } = useAuthenticatedObjectUrl(
    `${file.download_url}?inline=1`
  )
  if (isLoading) {
    return (
      <div
        role='status'
        className='flex h-64 items-center justify-center rounded-md border bg-muted/20'
      >
        <Loader2
          className='h-6 w-6 animate-spin text-muted-foreground'
          aria-hidden='true'
        />
        <span className='sr-only'>{t('system.common.loading')}</span>
      </div>
    )
  }
  if (error || !url) {
    return (
      <div
        role='alert'
        className='flex h-64 items-center justify-center rounded-md border bg-muted/30 px-4 text-center text-sm text-destructive'
      >
        {isApiError(error) ? error.message : t('system.files.previewFailed')}
      </div>
    )
  }
  return (
    <div className='flex max-h-[65vh] items-center justify-center overflow-auto rounded-md border bg-muted/30 p-2'>
      <img
        src={url}
        alt={file.original_name}
        className='max-h-[60vh] max-w-full rounded object-contain'
      />
    </div>
  )
}

export function SystemFilesPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const currentUserId = useAuthStore((state) => state.auth.user?.id)
  const canReadAll = usePermission('file:read_all')
  const canDownloadAll = usePermission('file:download_all')
  const canManage = usePermission('file:manage')

  const [scope, setScope] = useState<'mine' | 'all'>('mine')
  const [globalFilter, setGlobalFilter] = useState('')
  const [debouncedSearch, setDebouncedSearch] = useState('')
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>([])
  const [columnVisibility, setColumnVisibility] = useState<VisibilityState>({})
  const [sorting, setSorting] = useState<SortingState>([])
  const [rowSelection, setRowSelection] = useState<RowSelectionState>({})
  const [pagination, setPagination] = useState<PaginationState>({
    pageIndex: 0,
    pageSize: 20,
  })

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

  const [uploadOpen, setUploadOpen] = useState(false)
  const [downloadingId, setDownloadingId] = useState<string | null>(null)

  const [previewTarget, setPreviewTarget] = useState<StoredFileDTO | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<StoredFileDTO | null>(null)
  const [bulkDeleteOpen, setBulkDeleteOpen] = useState(false)

  const effectiveScope = canReadAll ? scope : 'mine'
  const categoryFilter = extractSingleFilterValue(columnFilters, 'category')
  const activeSort = sorting[0]
  const sortBy = activeSort?.id as FileSortBy | undefined
  const sortOrder: FileSortOrder | undefined = activeSort
    ? activeSort.desc
      ? 'desc'
      : 'asc'
    : undefined

  const filesQuery = useQuery({
    queryKey: [
      'system',
      'files',
      {
        scope: effectiveScope,
        category: categoryFilter ?? '',
        search: debouncedSearch,
        sort_by: sortBy ?? '',
        sort_order: sortOrder ?? '',
        page: pagination.pageIndex + 1,
        page_size: pagination.pageSize,
      },
    ],
    queryFn: () =>
      listFiles({
        scope: effectiveScope,
        category: (categoryFilter as FileCategory | undefined) ?? '',
        search: debouncedSearch,
        sort_by: sortBy,
        sort_order: sortOrder,
        page: pagination.pageIndex + 1,
        page_size: pagination.pageSize,
      }),
    placeholderData: keepPreviousData,
  })

  // 删除或数据变化导致 total 缩小时回收越界页码，避免停留在空页
  const totalFiles = filesQuery.data?.pagination.total
  useEffect(() => {
    if (totalFiles === undefined) return
    const maxPageIndex = Math.max(
      0,
      Math.ceil(totalFiles / pagination.pageSize) - 1
    )
    if (pagination.pageIndex > maxPageIndex) {
      setPagination((prev) => ({ ...prev, pageIndex: maxPageIndex }))
    }
  }, [totalFiles, pagination.pageIndex, pagination.pageSize])

  const deleteMutation = useMutation({
    mutationFn: (id: string) => deleteFile(id),
    onSuccess: (_data, deletedId) => {
      toast.success(t('system.files.toast.deleteSuccess'))
      setDeleteTarget(null)
      setRowSelection((prev) => {
        if (!(deletedId in prev)) return prev
        const next = { ...prev }
        delete next[deletedId]
        return next
      })
      // 删除当前页最后一条时回退一页，避免停留在一个空页上
      if (
        (filesQuery.data?.items.length ?? 0) === 1 &&
        pagination.pageIndex > 0
      ) {
        setPagination((prev) => ({
          ...prev,
          pageIndex: Math.max(0, prev.pageIndex - 1),
        }))
      }
      void queryClient.invalidateQueries({ queryKey: ['system', 'files'] })
    },
  })

  const batchDeleteMutation = useMutation({
    mutationFn: (ids: string[]) => batchDeleteFiles(ids),
    onSuccess: (res) => {
      toast.success(t('system.files.bulk.deleted', { count: res.affected }))
      setBulkDeleteOpen(false)
      setRowSelection({})
      const visibleCount = filesQuery.data?.items.length ?? 0
      if (
        visibleCount > 0 &&
        res.affected >= visibleCount &&
        pagination.pageIndex > 0
      ) {
        setPagination((prev) => ({
          ...prev,
          pageIndex: Math.max(0, prev.pageIndex - 1),
        }))
      }
      void queryClient.invalidateQueries({ queryKey: ['system', 'files'] })
    },
  })

  const handleDownload = useCallback(
    async (file: StoredFileDTO) => {
      if (downloadingId === file.id) return
      setDownloadingId(file.id)
      try {
        await downloadFile(file)
      } catch (err) {
        if (isApiError(err) && err.status === 401) {
          handleClientError(err)
          return
        }
        toast.error(
          isApiError(err) ? err.message : t('system.files.toast.downloadFailed')
        )
      } finally {
        setDownloadingId((current) => (current === file.id ? null : current))
      }
    },
    [downloadingId, t]
  )

  const columns = useMemo<ColumnDef<StoredFileDTO>[]>(
    () => [
      {
        id: 'select',
        header: ({ table }) => {
          const hasSelectableRows = table
            .getRowModel()
            .rows.some((row) => row.getCanSelect())
          return (
            <Checkbox
              checked={
                hasSelectableRows &&
                (table.getIsAllPageRowsSelected() ||
                  (table.getIsSomePageRowsSelected() && 'indeterminate'))
              }
              disabled={!hasSelectableRows}
              onCheckedChange={(value) =>
                table.toggleAllPageRowsSelected(!!value)
              }
              aria-label={t('system.files.selectAll')}
              className='translate-y-[2px]'
            />
          )
        },
        cell: ({ row }) => (
          <Checkbox
            checked={row.getIsSelected()}
            disabled={!row.getCanSelect()}
            onCheckedChange={(value) => row.toggleSelected(!!value)}
            aria-label={t('system.files.selectRow')}
            className='translate-y-[2px]'
          />
        ),
        enableSorting: false,
        enableHiding: false,
        meta: { className: 'w-9' },
      },
      {
        accessorKey: 'original_name',
        meta: { label: t('system.files.columns.name') },
        header: ({ column }) => (
          <DataTableColumnHeader
            column={column}
            title={t('system.files.columns.name')}
          />
        ),
        cell: ({ row }) => (
          <div className='max-w-[260px]'>
            <div
              className='truncate font-medium'
              title={row.original.original_name}
            >
              {row.original.original_name}
            </div>
            <div
              className='font-mono text-xs text-muted-foreground'
              title={row.original.sha256}
            >
              {row.original.sha256.slice(0, 12)}
            </div>
          </div>
        ),
      },
      {
        accessorKey: 'category',
        meta: { label: t('system.files.columns.category') },
        header: ({ column }) => (
          <DataTableColumnHeader
            column={column}
            title={t('system.files.columns.category')}
          />
        ),
        cell: ({ row }) => (
          <Badge
            variant='outline'
            className={categoryBadgeClass(row.original.category)}
          >
            {t(`system.files.category.${row.original.category}`)}
          </Badge>
        ),
      },
      {
        accessorKey: 'mime_type',
        meta: { label: t('system.files.columns.type') },
        header: () => <div>{t('system.files.columns.type')}</div>,
        cell: ({ row }) => (
          <span className='text-xs text-muted-foreground'>
            {row.original.mime_type}
          </span>
        ),
      },
      {
        accessorKey: 'size_bytes',
        meta: { label: t('system.files.columns.size') },
        header: ({ column }) => (
          <DataTableColumnHeader
            column={column}
            title={t('system.files.columns.size')}
          />
        ),
        cell: ({ row }) => (
          <span className='text-sm tabular-nums'>
            {formatFileSize(row.original.size_bytes)}
          </span>
        ),
      },
      {
        id: 'visibility',
        meta: { label: t('system.files.columns.visibility') },
        header: () => <div>{t('system.files.columns.visibility')}</div>,
        cell: ({ row }) => (
          <div className='flex flex-wrap items-center gap-1'>
            <Badge
              variant='outline'
              className={visibilityBadgeClass(row.original.visibility)}
            >
              {t(`system.files.visibility.${row.original.visibility}`)}
            </Badge>
            {row.original.expired ? (
              <Badge variant='outline' className={EXPIRED_BADGE_CLASS}>
                {t('system.files.expired')}
              </Badge>
            ) : null}
          </div>
        ),
      },
      {
        accessorKey: 'created_at',
        enableSorting: true,
        meta: { label: t('system.files.columns.createdAt') },
        header: ({ column }) => (
          <DataTableColumnHeader
            column={column}
            title={t('system.files.columns.createdAt')}
          />
        ),
        cell: ({ row }) => (
          <span className='text-sm whitespace-nowrap text-muted-foreground'>
            {formatDateTime(row.original.created_at)}
          </span>
        ),
      },
      {
        id: 'actions',
        cell: ({ row }) => {
          const file = row.original
          const isOwner = !!currentUserId && file.uploaded_by === currentUserId
          const canDownload =
            !file.expired &&
            (file.visibility === 'authenticated' || isOwner || canDownloadAll)
          const canDelete = isOwner || canManage
          const canPreview =
            canDownload && SAFE_PREVIEW_MIMES.has(file.mime_type)
          const isDownloading = downloadingId === file.id
          if (!canPreview && !canDownload && !canDelete) return null
          return (
            <div className='flex justify-end'>
              <DropdownMenu modal={false}>
                <DropdownMenuTrigger asChild>
                  <Button variant='ghost' className='h-8 w-8 p-0'>
                    <MoreHorizontal className='h-4 w-4' aria-hidden='true' />
                    <span className='sr-only'>
                      {t('system.common.actions')}
                    </span>
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align='end' className='w-[160px]'>
                  {canPreview ? (
                    <DropdownMenuItem onClick={() => setPreviewTarget(file)}>
                      <Eye className='mr-2 h-4 w-4' aria-hidden='true' />
                      {t('system.files.actions.preview')}
                    </DropdownMenuItem>
                  ) : null}
                  {canDownload ? (
                    <DropdownMenuItem
                      disabled={isDownloading}
                      onClick={() => void handleDownload(file)}
                    >
                      {isDownloading ? (
                        <Loader2
                          className='mr-2 h-4 w-4 animate-spin'
                          aria-hidden='true'
                        />
                      ) : (
                        <Download className='mr-2 h-4 w-4' aria-hidden='true' />
                      )}
                      {isDownloading
                        ? t('system.files.actions.downloading')
                        : t('system.files.actions.download')}
                    </DropdownMenuItem>
                  ) : null}
                  {canDelete ? (
                    <>
                      {(canPreview || canDownload) && <DropdownMenuSeparator />}
                      <DropdownMenuItem
                        className='text-destructive focus:text-destructive'
                        onClick={() => setDeleteTarget(file)}
                      >
                        <Trash2 className='mr-2 h-4 w-4' aria-hidden='true' />
                        {t('system.files.actions.delete')}
                      </DropdownMenuItem>
                    </>
                  ) : null}
                </DropdownMenuContent>
              </DropdownMenu>
            </div>
          )
        },
      },
    ],
    [canDownloadAll, canManage, currentUserId, downloadingId, handleDownload, t]
  )

  // eslint-disable-next-line react-hooks/incompatible-library -- TanStack Table's table instance is intentionally excluded from compiler memoization.
  const table = useReactTable({
    data: filesQuery.data?.items ?? [],
    columns,
    defaultColumn: { enableSorting: false },
    rowCount: filesQuery.data?.pagination.total ?? 0,
    getRowId: (row) => row.id,
    enableRowSelection: (row) =>
      row.original.category !== 'avatar' &&
      row.original.category !== 'branding' &&
      (canManage ||
        (!!currentUserId && row.original.uploaded_by === currentUserId)),
    state: {
      pagination,
      globalFilter,
      columnFilters,
      columnVisibility,
      sorting,
      rowSelection,
    },
    manualPagination: true,
    manualFiltering: true,
    manualSorting: true,
    onSortingChange: (updater) => {
      setSorting(updater)
      setPagination((prev) => ({ ...prev, pageIndex: 0 }))
      setRowSelection({})
    },
    onRowSelectionChange: setRowSelection,
    onPaginationChange: (updater) => {
      setPagination(updater)
      setRowSelection({})
    },
    onColumnVisibilityChange: setColumnVisibility,
    onColumnFiltersChange: (updater) => {
      setColumnFilters(updater)
      setPagination((prev) => ({ ...prev, pageIndex: 0 }))
      setRowSelection({})
    },
    onGlobalFilterChange: (updater) => {
      setGlobalFilter(updater)
      setPagination((prev) => ({ ...prev, pageIndex: 0 }))
      setRowSelection({})
    },
    getCoreRowModel: getCoreRowModel(),
  })

  const selectedIds = table
    .getFilteredSelectedRowModel()
    .rows.map((row) => row.original.id)
  const visibleColumnCount = table.getVisibleLeafColumns().length
  const hasActiveFilters =
    columnFilters.length > 0 || Boolean(globalFilter.trim())
  const isPreviewDownloading =
    !!previewTarget && downloadingId === previewTarget.id

  return (
    <>
      <Header fixed>
        <Search />
        <HeaderActions />
      </Header>

      <Main className='flex flex-1 flex-col gap-4 sm:gap-6'>
        <div className='flex flex-wrap items-end justify-between gap-2'>
          <div>
            <div className='flex items-center gap-2'>
              <h2 className='text-2xl font-bold tracking-tight'>
                {t('system.files.title')}
              </h2>
              {filesQuery.isFetching ? (
                <Loader2
                  className='h-4 w-4 animate-spin text-muted-foreground'
                  aria-hidden='true'
                />
              ) : null}
            </div>
            <p className='text-muted-foreground'>
              {t('system.files.description')}
            </p>
          </div>
          <div className='flex items-center gap-2'>
            <Button
              variant='outline'
              onClick={() => void filesQuery.refetch()}
              disabled={filesQuery.isFetching}
            >
              <RefreshCw
                className={cn(
                  'me-1.5 h-4 w-4',
                  filesQuery.isFetching && 'animate-spin'
                )}
                aria-hidden='true'
              />
              {t('system.files.actions.refresh')}
            </Button>
            <Button onClick={() => setUploadOpen(true)}>
              <Upload className='me-1.5 h-4 w-4' aria-hidden='true' />
              {t('system.files.actions.upload')}
            </Button>
          </div>
        </div>

        <div className='flex flex-1 flex-col gap-4'>
          {canReadAll ? (
            <Tabs
              value={scope}
              onValueChange={(value) => {
                setScope(value as 'mine' | 'all')
                setPagination((prev) => ({ ...prev, pageIndex: 0 }))
                setRowSelection({})
              }}
            >
              <TabsList>
                <TabsTrigger value='mine'>
                  {t('system.files.scope.mine')}
                </TabsTrigger>
                <TabsTrigger value='all'>
                  {t('system.files.scope.all')}
                </TabsTrigger>
              </TabsList>
            </Tabs>
          ) : null}

          <DataTableToolbar
            table={table}
            searchPlaceholder={t('system.files.filters.searchPlaceholder')}
            filters={[
              {
                columnId: 'category',
                title: t('system.files.columns.category'),
                selectionMode: 'single',
                options: CATEGORY_FILTER_VALUES.map((category) => ({
                  label: t(`system.files.category.${category}`),
                  value: category,
                })),
              },
            ]}
          />

          <div
            className={cn(
              'overflow-hidden rounded-md border transition-opacity',
              filesQuery.isFetching && !filesQuery.isLoading && 'opacity-60'
            )}
            aria-busy={filesQuery.isFetching}
          >
            <Table>
              <TableHeader>
                {table.getHeaderGroups().map((headerGroup) => (
                  <TableRow key={headerGroup.id}>
                    {headerGroup.headers.map((header) => (
                      <TableHead
                        key={header.id}
                        colSpan={header.colSpan}
                        className={
                          header.id === 'select' ? 'w-9 ps-2.5' : 'first:ps-2.5'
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
                {filesQuery.isLoading ? (
                  Array.from({ length: SKELETON_ROW_COUNT }, (_, rowIdx) => (
                    <TableRow key={`skeleton-${rowIdx}`} aria-hidden='true'>
                      {table.getVisibleLeafColumns().map((column) => (
                        <TableCell
                          key={column.id}
                          className={
                            column.id === 'select'
                              ? 'w-9 ps-2.5'
                              : 'first:ps-2.5'
                          }
                        >
                          {column.id === 'select' ? (
                            <Skeleton className='h-4 w-4' />
                          ) : column.id === 'actions' ? (
                            <div className='flex justify-end'>
                              <Skeleton className='h-8 w-8' />
                            </div>
                          ) : (
                            <Skeleton className='h-4 w-24' />
                          )}
                        </TableCell>
                      ))}
                    </TableRow>
                  ))
                ) : filesQuery.isError ? (
                  <TableRow>
                    <TableCell
                      colSpan={visibleColumnCount}
                      className='h-24 text-center'
                    >
                      <div className='flex flex-col items-center gap-2'>
                        <p className='text-sm text-destructive'>
                          {t('system.files.loadError')}
                        </p>
                        <Button
                          size='sm'
                          variant='outline'
                          onClick={() => void filesQuery.refetch()}
                        >
                          {t('system.files.retry')}
                        </Button>
                      </div>
                    </TableCell>
                  </TableRow>
                ) : table.getRowModel().rows.length ? (
                  table.getRowModel().rows.map((row) => (
                    <TableRow
                      key={row.id}
                      data-state={row.getIsSelected() ? 'selected' : undefined}
                    >
                      {row.getVisibleCells().map((cell) => (
                        <TableCell
                          key={cell.id}
                          className={
                            cell.column.id === 'select'
                              ? 'w-9 ps-2.5'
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
                      colSpan={visibleColumnCount}
                      className='h-32 text-center'
                    >
                      <div className='flex flex-col items-center justify-center gap-2'>
                        <p className='text-sm text-muted-foreground'>
                          {hasActiveFilters
                            ? t('system.files.emptyFiltered')
                            : t('system.files.empty')}
                        </p>
                        {hasActiveFilters ? (
                          <Button
                            size='sm'
                            variant='outline'
                            onClick={() => {
                              table.resetColumnFilters()
                              table.setGlobalFilter('')
                            }}
                          >
                            {t('system.files.resetFilters')}
                          </Button>
                        ) : (
                          <Button
                            size='sm'
                            variant='outline'
                            onClick={() => setUploadOpen(true)}
                          >
                            <Upload
                              className='me-1.5 h-3.5 w-3.5'
                              aria-hidden='true'
                            />
                            {t('system.files.actions.upload')}
                          </Button>
                        )}
                      </div>
                    </TableCell>
                  </TableRow>
                )}
              </TableBody>
            </Table>
          </div>

          <DataTablePagination table={table} className='mt-auto' />
        </div>

        <DataTableBulkActions table={table} entityName='file'>
          <Button
            variant='destructive'
            size='sm'
            disabled={batchDeleteMutation.isPending}
            onClick={() => setBulkDeleteOpen(true)}
          >
            <Trash2 className='me-1.5 h-3.5 w-3.5' aria-hidden='true' />
            {t('system.files.bulk.delete')}
          </Button>
        </DataTableBulkActions>
      </Main>

      <FileUploadDialog
        open={uploadOpen}
        onOpenChange={setUploadOpen}
        onUploaded={() => {
          void queryClient.invalidateQueries({ queryKey: ['system', 'files'] })
        }}
      />

      <Dialog
        open={!!previewTarget}
        onOpenChange={(open) => {
          if (!open) setPreviewTarget(null)
        }}
      >
        <DialogContent className='max-w-2xl'>
          <DialogHeader>
            <DialogTitle
              className='truncate pe-6'
              title={previewTarget?.original_name}
            >
              {previewTarget?.original_name}
            </DialogTitle>
            <DialogDescription>
              {previewTarget
                ? `${previewTarget.mime_type} · ${formatFileSize(previewTarget.size_bytes)}`
                : ''}
            </DialogDescription>
          </DialogHeader>
          {previewTarget ? <ImagePreviewBody file={previewTarget} /> : null}
          {previewTarget ? (
            <DialogFooter>
              <Button
                variant='outline'
                disabled={isPreviewDownloading}
                onClick={() => void handleDownload(previewTarget)}
              >
                {isPreviewDownloading ? (
                  <Loader2
                    className='me-1.5 h-4 w-4 animate-spin'
                    aria-hidden='true'
                  />
                ) : (
                  <Download className='me-1.5 h-4 w-4' aria-hidden='true' />
                )}
                {isPreviewDownloading
                  ? t('system.files.actions.downloading')
                  : t('system.files.actions.download')}
              </Button>
            </DialogFooter>
          ) : null}
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={!!deleteTarget}
        onOpenChange={(open) => !open && setDeleteTarget(null)}
        title={t('system.files.deleteDialog.title')}
        desc={t('system.files.deleteDialog.description', {
          name: deleteTarget?.original_name ?? '',
        })}
        cancelBtnText={t('common.cancel')}
        confirmText={t('system.files.actions.delete')}
        destructive
        isLoading={deleteMutation.isPending}
        handleConfirm={() => {
          if (deleteTarget) {
            deleteMutation.mutate(deleteTarget.id)
          }
        }}
      />

      <ConfirmDialog
        open={bulkDeleteOpen}
        onOpenChange={(open) => !open && setBulkDeleteOpen(false)}
        title={t('system.files.bulk.deleteTitle')}
        desc={t('system.files.bulk.deleteDescription', {
          count: selectedIds.length,
        })}
        cancelBtnText={t('common.cancel')}
        confirmText={t('system.files.bulk.delete')}
        destructive
        isLoading={batchDeleteMutation.isPending}
        handleConfirm={() => {
          if (selectedIds.length > 0) {
            batchDeleteMutation.mutate(selectedIds)
          }
        }}
      />
    </>
  )
}
