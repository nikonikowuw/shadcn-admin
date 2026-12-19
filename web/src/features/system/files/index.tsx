import { useEffect, useRef, useState } from 'react'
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
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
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
import { usePermission } from '@/components/permission-guard'
import { Search } from '@/components/search'
import {
  batchDeleteFiles,
  deleteFile,
  downloadFile,
  type FileCategory,
  formatFileSize,
  listFiles,
  type StoredFileDTO,
  type UploadFileCategory,
  uploadFile,
} from './api'

const SAFE_PREVIEW_MIMES = new Set([
  'image/jpeg',
  'image/png',
  'image/gif',
  'image/webp',
])

const CATEGORY_FILTER_VALUES: FileCategory[] = [
  'attachment',
  'avatar',
  'import',
  'export',
]

function categoryVariant(
  category: FileCategory
): 'default' | 'secondary' | 'outline' {
  switch (category) {
    case 'avatar':
      return 'default'
    case 'export':
    case 'import':
      return 'secondary'
    default:
      return 'outline'
  }
}

// 后端仅接受单值 category，多选时保留最后一次选择，避免徽标与实际查询条件不一致。
function normalizeCategoryFilter(
  filters: ColumnFiltersState
): ColumnFiltersState {
  return filters.map((entry) => {
    if (entry.id !== 'category' || !Array.isArray(entry.value)) return entry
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

function ImagePreviewBody({ file }: { file: StoredFileDTO }) {
  const { t } = useTranslation()
  const { url, isLoading, error } = useAuthenticatedObjectUrl(
    `${file.download_url}?inline=1`
  )
  if (isLoading) {
    return (
      <div className='flex h-64 items-center justify-center'>
        <Loader2 className='h-6 w-6 animate-spin text-muted-foreground' />
      </div>
    )
  }
  if (error || !url) {
    return (
      <div className='flex h-64 items-center justify-center rounded-md border bg-muted/30 px-4 text-center text-sm text-destructive'>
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
  const [uploadCategory, setUploadCategory] =
    useState<UploadFileCategory>('attachment')
  const [selectedFile, setSelectedFile] = useState<File | null>(null)
  const fileInputRef = useRef<HTMLInputElement>(null)

  const resetUploadDialog = () => {
    setUploadCategory('attachment')
    setSelectedFile(null)
    if (fileInputRef.current) fileInputRef.current.value = ''
  }

  const [previewTarget, setPreviewTarget] = useState<StoredFileDTO | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<StoredFileDTO | null>(null)
  const [bulkDeleteOpen, setBulkDeleteOpen] = useState(false)

  const effectiveScope = canReadAll ? scope : 'mine'
  const categoryFilter = extractSingleFilterValue(columnFilters, 'category')

  const filesQuery = useQuery({
    queryKey: [
      'system',
      'files',
      {
        scope: effectiveScope,
        category: categoryFilter ?? '',
        search: debouncedSearch,
        page: pagination.pageIndex + 1,
        page_size: pagination.pageSize,
      },
    ],
    queryFn: () =>
      listFiles({
        scope: effectiveScope,
        category: (categoryFilter as FileCategory | undefined) ?? '',
        search: debouncedSearch,
        page: pagination.pageIndex + 1,
        page_size: pagination.pageSize,
      }),
    placeholderData: keepPreviousData,
  })

  const uploadMutation = useMutation({
    mutationFn: ({
      file,
      targetCategory,
    }: {
      file: File
      targetCategory: UploadFileCategory
    }) => uploadFile(file, targetCategory),
    onSuccess: () => {
      toast.success(t('system.files.toast.uploadSuccess'))
      setUploadOpen(false)
      resetUploadDialog()
      void queryClient.invalidateQueries({ queryKey: ['system', 'files'] })
    },
  })

  const deleteMutation = useMutation({
    mutationFn: (id: string) => deleteFile(id),
    onSuccess: () => {
      toast.success(t('system.files.toast.deleteSuccess'))
      setDeleteTarget(null)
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

  const handleDownload = async (file: StoredFileDTO) => {
    try {
      await downloadFile(file)
    } catch (err) {
      toast.error(
        isApiError(err) ? err.message : t('system.files.toast.downloadFailed')
      )
    }
  }

  const columns: ColumnDef<StoredFileDTO>[] = [
    {
      id: 'select',
      header: ({ table }) => (
        <Checkbox
          checked={
            table.getIsAllPageRowsSelected() ||
            (table.getIsSomePageRowsSelected() && 'indeterminate')
          }
          onCheckedChange={(value) => table.toggleAllPageRowsSelected(!!value)}
          aria-label='Select all'
          className='translate-y-[2px]'
        />
      ),
      cell: ({ row }) => (
        <Checkbox
          checked={row.getIsSelected()}
          disabled={!row.getCanSelect()}
          onCheckedChange={(value) => row.toggleSelected(!!value)}
          aria-label='Select row'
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
          <div className='truncate font-medium'>
            {row.original.original_name}
          </div>
          <div className='font-mono text-xs text-muted-foreground'>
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
        <Badge variant={categoryVariant(row.original.category)}>
          {t(`system.files.category.${row.original.category}`)}
        </Badge>
      ),
    },
    {
      id: 'typeSize',
      meta: { label: t('system.files.columns.typeSize') },
      header: () => <div>{t('system.files.columns.typeSize')}</div>,
      cell: ({ row }) => (
        <div>
          <div className='text-xs text-muted-foreground'>
            {row.original.mime_type}
          </div>
          <div className='text-sm'>
            {formatFileSize(row.original.size_bytes)}
          </div>
        </div>
      ),
    },
    {
      id: 'visibility',
      meta: { label: t('system.files.columns.visibility') },
      header: () => <div>{t('system.files.columns.visibility')}</div>,
      cell: ({ row }) => (
        <div className='flex flex-col gap-1'>
          <Badge variant='outline' className='w-fit'>
            {t(`system.files.visibility.${row.original.visibility}`)}
          </Badge>
          {row.original.expired ? (
            <Badge variant='destructive' className='w-fit'>
              {t('system.files.expired')}
            </Badge>
          ) : null}
        </div>
      ),
    },
    {
      accessorKey: 'created_at',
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
        const canPreview = canDownload && SAFE_PREVIEW_MIMES.has(file.mime_type)
        if (!canPreview && !canDownload && !canDelete) return null
        return (
          <div className='flex justify-end'>
            <DropdownMenu modal={false}>
              <DropdownMenuTrigger asChild>
                <Button variant='ghost' className='h-8 w-8 p-0'>
                  <MoreHorizontal className='h-4 w-4' />
                  <span className='sr-only'>{t('system.common.actions')}</span>
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align='end' className='w-[160px]'>
                {canPreview ? (
                  <DropdownMenuItem onClick={() => setPreviewTarget(file)}>
                    <Eye className='mr-2 h-4 w-4' />
                    {t('system.files.actions.preview')}
                  </DropdownMenuItem>
                ) : null}
                {canDownload ? (
                  <DropdownMenuItem onClick={() => void handleDownload(file)}>
                    <Download className='mr-2 h-4 w-4' />
                    {t('system.files.actions.download')}
                  </DropdownMenuItem>
                ) : null}
                {canDelete ? (
                  <>
                    {(canPreview || canDownload) && <DropdownMenuSeparator />}
                    <DropdownMenuItem
                      className='text-destructive focus:text-destructive'
                      onClick={() => setDeleteTarget(file)}
                    >
                      <Trash2 className='mr-2 h-4 w-4' />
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
  ]

  const table = useReactTable({
    data: filesQuery.data?.items ?? [],
    columns,
    defaultColumn: { enableSorting: false },
    rowCount: filesQuery.data?.pagination.total ?? 0,
    getRowId: (row) => row.id,
    enableRowSelection: (row) =>
      row.original.category !== 'avatar' &&
      (canManage ||
        (!!currentUserId && row.original.uploaded_by === currentUserId)),
    state: {
      pagination,
      globalFilter,
      columnFilters,
      columnVisibility,
      rowSelection,
    },
    manualPagination: true,
    manualFiltering: true,
    onRowSelectionChange: setRowSelection,
    onPaginationChange: (updater) => {
      setPagination(updater)
      setRowSelection({})
    },
    onColumnVisibilityChange: setColumnVisibility,
    onColumnFiltersChange: (updater) => {
      setColumnFilters((prev) =>
        normalizeCategoryFilter(
          typeof updater === 'function' ? updater(prev) : updater
        )
      )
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

  return (
    <>
      <Header fixed>
        <Search />
        <HeaderActions />
      </Header>

      <Main className='flex flex-1 flex-col gap-4 sm:gap-6'>
        <div className='flex flex-wrap items-end justify-between gap-2'>
          <div>
            <h2 className='text-2xl font-bold tracking-tight'>
              {t('system.files.title')}
            </h2>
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
                className={`me-1.5 h-4 w-4 ${filesQuery.isFetching ? 'animate-spin' : ''}`}
              />
              {t('system.files.actions.refresh')}
            </Button>
            <Button onClick={() => setUploadOpen(true)}>
              <Upload className='me-1.5 h-4 w-4' />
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
                options: CATEGORY_FILTER_VALUES.map((category) => ({
                  label: t(`system.files.category.${category}`),
                  value: category,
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
                {filesQuery.isLoading ? (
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
                      className='h-24 text-center text-muted-foreground'
                    >
                      {t('system.files.empty')}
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
            <Trash2 className='me-1.5 h-3.5 w-3.5' />
            {t('system.files.bulk.delete')}
          </Button>
        </DataTableBulkActions>
      </Main>

      <Dialog
        open={uploadOpen}
        onOpenChange={(open) => {
          setUploadOpen(open)
          if (!open) {
            resetUploadDialog()
          }
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('system.files.uploadDialog.title')}</DialogTitle>
            <DialogDescription>
              {t('system.files.uploadDialog.description')}
            </DialogDescription>
          </DialogHeader>
          <div className='space-y-4'>
            <div className='space-y-2'>
              <Label>{t('system.files.columns.category')}</Label>
              <Select
                value={uploadCategory}
                onValueChange={(value) =>
                  setUploadCategory(value as UploadFileCategory)
                }
              >
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value='attachment'>
                    {t('system.files.category.attachment')}
                  </SelectItem>
                  <SelectItem value='import'>
                    {t('system.files.category.import')}
                  </SelectItem>
                  <SelectItem value='export'>
                    {t('system.files.category.export')}
                  </SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div className='space-y-2'>
              <Label htmlFor='storage-file-input'>
                {t('system.files.uploadDialog.fileLabel')}
              </Label>
              <Input
                id='storage-file-input'
                ref={fileInputRef}
                type='file'
                onChange={(e) => setSelectedFile(e.target.files?.[0] ?? null)}
              />
            </div>
          </div>
          <DialogFooter>
            <Button
              variant='outline'
              onClick={() => {
                setUploadOpen(false)
                resetUploadDialog()
              }}
              disabled={uploadMutation.isPending}
            >
              {t('common.cancel')}
            </Button>
            <Button
              disabled={!selectedFile || uploadMutation.isPending}
              onClick={() => {
                if (selectedFile) {
                  uploadMutation.mutate({
                    file: selectedFile,
                    targetCategory: uploadCategory,
                  })
                }
              }}
            >
              {uploadMutation.isPending ? (
                <Loader2 className='me-1.5 h-4 w-4 animate-spin' />
              ) : null}
              {t('system.files.actions.upload')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog
        open={!!previewTarget}
        onOpenChange={(open) => {
          if (!open) setPreviewTarget(null)
        }}
      >
        <DialogContent className='max-w-2xl'>
          <DialogHeader>
            <DialogTitle className='truncate'>
              {previewTarget?.original_name}
            </DialogTitle>
            <DialogDescription>
              {previewTarget
                ? `${previewTarget.mime_type} · ${formatFileSize(previewTarget.size_bytes)}`
                : ''}
            </DialogDescription>
          </DialogHeader>
          {previewTarget ? <ImagePreviewBody file={previewTarget} /> : null}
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
