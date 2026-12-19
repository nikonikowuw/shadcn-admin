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
  type RowSelectionState,
  type VisibilityState,
  flexRender,
  getCoreRowModel,
  useReactTable,
} from '@tanstack/react-table'
import {
  Archive,
  Loader2,
  MoreHorizontal,
  Pencil,
  Pin,
  Plus,
  RefreshCw,
  Send,
  Trash2,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { isApiError } from '@/lib/api-client'
import { formatDateTime } from '@/lib/datetime'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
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
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Switch } from '@/components/ui/switch'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Textarea } from '@/components/ui/textarea'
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
import { PermissionGuard, usePermission } from '@/components/permission-guard'
import { Search } from '@/components/search'
import { notificationKeys } from '@/features/notifications/api'
import {
  type AnnouncementItem,
  type AnnouncementPayload,
  type AnnouncementSeverity,
  type AnnouncementStatus,
  announcementAdminKeys,
  announcementsAdminApi,
} from './api'

const STATUS_FILTER_VALUES: AnnouncementStatus[] = [
  'draft',
  'published',
  'archived',
]

const SEVERITY_FILTER_VALUES: AnnouncementSeverity[] = [
  'info',
  'warning',
  'critical',
]

// 后端仅接受单值 status / severity，多选时保留最后一次选择，避免徽标与实际查询条件不一致。
function normalizeSingleFilters(
  filters: ColumnFiltersState
): ColumnFiltersState {
  return filters.map((entry) => {
    if (
      (entry.id !== 'status' && entry.id !== 'severity') ||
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

function toLocalDateTimeInput(iso?: string | null): string {
  if (!iso) return ''
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return ''
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}

function fromLocalDateTimeInput(val: string): string | null {
  if (!val.trim()) return null
  const date = new Date(val)
  return Number.isNaN(date.getTime()) ? null : date.toISOString()
}

type FormState = {
  title: string
  content: string
  severity: AnnouncementSeverity
  status: AnnouncementStatus
  pinned: boolean
  startsAt: string
  expiresAt: string
}

const DEFAULT_FORM: FormState = {
  title: '',
  content: '',
  severity: 'info',
  status: 'draft',
  pinned: false,
  startsAt: '',
  expiresAt: '',
}

export function SystemAnnouncementsPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const canUpdate = usePermission('announcement:update')
  const canDelete = usePermission('announcement:delete')

  const [globalFilter, setGlobalFilter] = useState('')
  const [debouncedSearch, setDebouncedSearch] = useState('')
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>([])
  const [columnVisibility, setColumnVisibility] = useState<VisibilityState>({})
  const [rowSelection, setRowSelection] = useState<RowSelectionState>({})
  const [pagination, setPagination] = useState<PaginationState>({
    pageIndex: 0,
    pageSize: 20,
  })

  const [sheetOpen, setSheetOpen] = useState(false)
  const [editing, setEditing] = useState<AnnouncementItem | null>(null)
  const [form, setForm] = useState<FormState>(DEFAULT_FORM)
  const [formError, setFormError] = useState('')
  const [deleting, setDeleting] = useState<AnnouncementItem | null>(null)
  const [bulkDeleteOpen, setBulkDeleteOpen] = useState(false)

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

  const statusFilter = extractSingleFilterValue(columnFilters, 'status')
  const severityFilter = extractSingleFilterValue(columnFilters, 'severity')

  const queryParams = {
    page: pagination.pageIndex + 1,
    limit: pagination.pageSize,
    status: statusFilter,
    severity: severityFilter,
    search: debouncedSearch || undefined,
  }

  const listQuery = useQuery({
    queryKey: announcementAdminKeys.list(queryParams),
    queryFn: () => announcementsAdminApi.list(queryParams),
    placeholderData: keepPreviousData,
  })

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: announcementAdminKeys.all })
    void queryClient.invalidateQueries({
      queryKey: notificationKeys.activeAnnouncements,
    })
    void queryClient.invalidateQueries({ queryKey: notificationKeys.unread })
  }

  const saveMutation = useMutation({
    mutationFn: (payload: AnnouncementPayload) =>
      editing
        ? announcementsAdminApi.update(editing.id, payload)
        : announcementsAdminApi.create(payload),
    onSuccess: () => {
      invalidate()
      setSheetOpen(false)
      setEditing(null)
      setForm(DEFAULT_FORM)
      toast.success(
        editing
          ? t('system.announcements.toast.updated')
          : t('system.announcements.toast.created')
      )
    },
    onError: (err) => {
      toast.error(
        isApiError(err)
          ? err.message
          : t('system.announcements.toast.actionFailed')
      )
    },
  })

  const quickStatusMutation = useMutation({
    mutationFn: ({
      item,
      status,
    }: {
      item: AnnouncementItem
      status: AnnouncementStatus
    }) =>
      announcementsAdminApi.update(item.id, {
        title: item.title,
        content: item.content,
        severity: item.severity,
        status,
        pinned: item.pinned,
        starts_at: item.starts_at ?? null,
        expires_at: item.expires_at ?? null,
      }),
    onSuccess: () => {
      invalidate()
      toast.success(t('system.announcements.toast.updated'))
    },
    onError: (err) => {
      toast.error(
        isApiError(err)
          ? err.message
          : t('system.announcements.toast.actionFailed')
      )
    },
  })

  const deleteMutation = useMutation({
    mutationFn: (id: string) => announcementsAdminApi.remove(id),
    onSuccess: () => {
      toast.success(t('system.announcements.toast.deleted'))
      setDeleting(null)
      setRowSelection({})
      // 删除当前页最后一条时回退一页，避免停留在空页。
      if (
        (listQuery.data?.items.length ?? 0) === 1 &&
        pagination.pageIndex > 0
      ) {
        setPagination((prev) => ({
          ...prev,
          pageIndex: Math.max(0, prev.pageIndex - 1),
        }))
      }
      invalidate()
    },
    onError: (err) => {
      toast.error(
        isApiError(err)
          ? err.message
          : t('system.announcements.toast.actionFailed')
      )
    },
  })

  const batchStatusMutation = useMutation({
    mutationFn: ({
      ids,
      status,
    }: {
      ids: string[]
      status: AnnouncementStatus
    }) => announcementsAdminApi.batchStatus(ids, status),
    onSuccess: (res) => {
      setRowSelection({})
      invalidate()
      toast.success(
        t('system.announcements.bulk.updated', { count: res.affected })
      )
    },
    onError: (err) => {
      toast.error(
        isApiError(err)
          ? err.message
          : t('system.announcements.toast.actionFailed')
      )
    },
  })

  const batchDeleteMutation = useMutation({
    mutationFn: (ids: string[]) => announcementsAdminApi.batchDelete(ids),
    onSuccess: (res) => {
      setBulkDeleteOpen(false)
      setRowSelection({})
      if (
        res.affected >= (listQuery.data?.items.length ?? 0) &&
        pagination.pageIndex > 0
      ) {
        setPagination((prev) => ({
          ...prev,
          pageIndex: Math.max(0, prev.pageIndex - 1),
        }))
      }
      invalidate()
      toast.success(
        t('system.announcements.bulk.deleted', { count: res.affected })
      )
    },
    onError: (err) => {
      toast.error(
        isApiError(err)
          ? err.message
          : t('system.announcements.toast.actionFailed')
      )
    },
  })

  const openCreate = () => {
    setEditing(null)
    setForm(DEFAULT_FORM)
    setFormError('')
    setSheetOpen(true)
  }

  const openEdit = (item: AnnouncementItem) => {
    setEditing(item)
    setForm({
      title: item.title,
      content: item.content,
      severity: item.severity,
      status: item.status,
      pinned: item.pinned,
      startsAt: toLocalDateTimeInput(item.starts_at),
      expiresAt: toLocalDateTimeInput(item.expires_at),
    })
    setFormError('')
    setSheetOpen(true)
  }

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    const startsAt = fromLocalDateTimeInput(form.startsAt)
    const expiresAt = fromLocalDateTimeInput(form.expiresAt)
    if (startsAt && expiresAt && new Date(expiresAt) <= new Date(startsAt)) {
      setFormError(t('system.announcements.form.invalidWindow'))
      return
    }
    setFormError('')
    saveMutation.mutate({
      title: form.title.trim(),
      content: form.content.trim(),
      severity: form.severity,
      status: form.status,
      pinned: form.pinned,
      starts_at: startsAt,
      expires_at: expiresAt,
    })
  }

  const renderWindow = (item: AnnouncementItem) => {
    if (!item.starts_at && !item.expires_at) {
      return t('system.announcements.window.always')
    }
    const parts: string[] = []
    if (item.starts_at) {
      parts.push(
        t('system.announcements.window.from', {
          time: formatDateTime(item.starts_at),
        })
      )
    }
    if (item.expires_at) {
      parts.push(
        t('system.announcements.window.until', {
          time: formatDateTime(item.expires_at),
        })
      )
    }
    return parts.join(' / ')
  }

  const canBulk = canUpdate || canDelete

  const columns: ColumnDef<AnnouncementItem>[] = [
    ...(canBulk
      ? ([
          {
            id: 'select',
            header: ({ table }) => (
              <Checkbox
                checked={
                  table.getIsAllPageRowsSelected() ||
                  (table.getIsSomePageRowsSelected() && 'indeterminate')
                }
                onCheckedChange={(value) =>
                  table.toggleAllPageRowsSelected(!!value)
                }
                aria-label='Select all'
                className='translate-y-[2px]'
              />
            ),
            cell: ({ row }) => (
              <Checkbox
                checked={row.getIsSelected()}
                onCheckedChange={(value) => row.toggleSelected(!!value)}
                aria-label='Select row'
                className='translate-y-[2px]'
              />
            ),
            enableSorting: false,
            enableHiding: false,
          },
        ] satisfies ColumnDef<AnnouncementItem>[])
      : []),
    {
      accessorKey: 'title',
      meta: { label: t('system.announcements.columns.title') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.announcements.columns.title')}
        />
      ),
      cell: ({ row }) => {
        const item = row.original
        return (
          <div className='max-w-[320px]'>
            <div className='flex items-center gap-2'>
              <span className='truncate font-medium'>{item.title}</span>
              {item.pinned ? (
                <Badge variant='outline' className='shrink-0 gap-1 text-xs'>
                  <Pin className='h-3 w-3' />
                  {t('system.announcements.pinned')}
                </Badge>
              ) : null}
            </div>
            <p className='truncate text-xs text-muted-foreground'>
              {item.content}
            </p>
          </div>
        )
      },
    },
    {
      accessorKey: 'severity',
      meta: { label: t('system.announcements.columns.severity') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.announcements.columns.severity')}
        />
      ),
      cell: ({ row }) => (
        <Badge
          variant={
            row.original.severity === 'critical'
              ? 'destructive'
              : row.original.severity === 'warning'
                ? 'secondary'
                : 'outline'
          }
        >
          {t(`system.announcements.severity.${row.original.severity}`)}
        </Badge>
      ),
    },
    {
      accessorKey: 'status',
      meta: { label: t('system.announcements.columns.status') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.announcements.columns.status')}
        />
      ),
      cell: ({ row }) => (
        <Badge
          variant={row.original.status === 'published' ? 'default' : 'outline'}
        >
          {t(`system.announcements.status.${row.original.status}`)}
        </Badge>
      ),
    },
    {
      id: 'window',
      meta: { label: t('system.announcements.columns.window') },
      header: () => <div>{t('system.announcements.columns.window')}</div>,
      cell: ({ row }) => (
        <span className='text-xs text-muted-foreground'>
          {renderWindow(row.original)}
        </span>
      ),
    },
    {
      accessorKey: 'updated_at',
      meta: { label: t('system.announcements.columns.updatedAt') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.announcements.columns.updatedAt')}
        />
      ),
      cell: ({ row }) => (
        <span className='text-xs whitespace-nowrap text-muted-foreground'>
          {formatDateTime(row.original.updated_at)}
        </span>
      ),
    },
    {
      id: 'actions',
      cell: ({ row }) => {
        const item = row.original
        if (!canUpdate && !canDelete) return null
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
                {canUpdate ? (
                  <>
                    {item.status !== 'published' ? (
                      <DropdownMenuItem
                        disabled={quickStatusMutation.isPending}
                        onClick={() =>
                          quickStatusMutation.mutate({
                            item,
                            status: 'published',
                          })
                        }
                      >
                        <Send className='mr-2 h-4 w-4' />
                        {t('system.announcements.actions.publish')}
                      </DropdownMenuItem>
                    ) : (
                      <DropdownMenuItem
                        disabled={quickStatusMutation.isPending}
                        onClick={() =>
                          quickStatusMutation.mutate({
                            item,
                            status: 'archived',
                          })
                        }
                      >
                        <Archive className='mr-2 h-4 w-4' />
                        {t('system.announcements.actions.archive')}
                      </DropdownMenuItem>
                    )}
                    <DropdownMenuItem onClick={() => openEdit(item)}>
                      <Pencil className='mr-2 h-4 w-4' />
                      {t('system.announcements.edit')}
                    </DropdownMenuItem>
                  </>
                ) : null}
                {canDelete ? (
                  <>
                    {canUpdate ? <DropdownMenuSeparator /> : null}
                    <DropdownMenuItem
                      className='text-destructive focus:text-destructive'
                      onClick={() => setDeleting(item)}
                    >
                      <Trash2 className='mr-2 h-4 w-4' />
                      {t('common.delete')}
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
    data: listQuery.data?.items ?? [],
    columns,
    defaultColumn: { enableSorting: false },
    rowCount: listQuery.data?.pagination.total ?? 0,
    getRowId: (row) => row.id,
    enableRowSelection: canBulk,
    state: {
      pagination,
      globalFilter,
      columnFilters,
      columnVisibility,
      rowSelection,
    },
    manualPagination: true,
    manualFiltering: true,
    onPaginationChange: (updater) => {
      setPagination(updater)
      setRowSelection({})
    },
    onColumnVisibilityChange: setColumnVisibility,
    onRowSelectionChange: setRowSelection,
    onColumnFiltersChange: (updater) => {
      setColumnFilters((prev) =>
        normalizeSingleFilters(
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
              {t('system.announcements.title')}
            </h2>
            <p className='text-muted-foreground'>
              {t('system.announcements.description')}
            </p>
          </div>
          <div className='flex items-center gap-2'>
            <Button
              variant='outline'
              onClick={() => void listQuery.refetch()}
              disabled={listQuery.isFetching}
            >
              <RefreshCw
                className={`me-1.5 h-4 w-4 ${listQuery.isFetching ? 'animate-spin' : ''}`}
              />
              {t('system.announcements.actions.refresh')}
            </Button>
            <PermissionGuard code='announcement:create'>
              <Button onClick={openCreate}>
                <Plus className='me-1.5 h-4 w-4' />
                {t('system.announcements.create')}
              </Button>
            </PermissionGuard>
          </div>
        </div>

        <div className='flex flex-1 flex-col gap-4'>
          <DataTableToolbar
            table={table}
            searchPlaceholder={t(
              'system.announcements.filters.searchPlaceholder'
            )}
            filters={[
              {
                columnId: 'status',
                title: t('system.announcements.columns.status'),
                options: STATUS_FILTER_VALUES.map((status) => ({
                  label: t(`system.announcements.status.${status}`),
                  value: status,
                })),
              },
              {
                columnId: 'severity',
                title: t('system.announcements.columns.severity'),
                options: SEVERITY_FILTER_VALUES.map((severity) => ({
                  label: t(`system.announcements.severity.${severity}`),
                  value: severity,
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
                {listQuery.isLoading ? (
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
                      colSpan={columns.length}
                      className='h-24 text-center text-muted-foreground'
                    >
                      {t('system.announcements.empty')}
                    </TableCell>
                  </TableRow>
                )}
              </TableBody>
            </Table>
          </div>

          <DataTablePagination table={table} className='mt-auto' />
        </div>

        {canBulk ? (
          <DataTableBulkActions table={table} entityName='announcement'>
            {canUpdate ? (
              <>
                <Button
                  variant='outline'
                  size='sm'
                  disabled={batchStatusMutation.isPending}
                  onClick={() =>
                    batchStatusMutation.mutate({
                      ids: selectedIds,
                      status: 'published',
                    })
                  }
                >
                  <Send className='me-1.5 h-3.5 w-3.5' />
                  {t('system.announcements.bulk.publish')}
                </Button>
                <Button
                  variant='outline'
                  size='sm'
                  disabled={batchStatusMutation.isPending}
                  onClick={() =>
                    batchStatusMutation.mutate({
                      ids: selectedIds,
                      status: 'archived',
                    })
                  }
                >
                  <Archive className='me-1.5 h-3.5 w-3.5' />
                  {t('system.announcements.bulk.archive')}
                </Button>
              </>
            ) : null}
            {canDelete ? (
              <Button
                variant='destructive'
                size='sm'
                disabled={batchDeleteMutation.isPending}
                onClick={() => setBulkDeleteOpen(true)}
              >
                <Trash2 className='me-1.5 h-3.5 w-3.5' />
                {t('system.announcements.bulk.delete')}
              </Button>
            ) : null}
          </DataTableBulkActions>
        ) : null}
      </Main>

      <Sheet
        open={sheetOpen}
        onOpenChange={(open) => {
          setSheetOpen(open)
          if (!open) {
            setEditing(null)
            setForm(DEFAULT_FORM)
            setFormError('')
          }
        }}
      >
        <SheetContent className='flex flex-col gap-0 sm:max-w-lg'>
          <SheetHeader className='text-start'>
            <SheetTitle>
              {editing
                ? t('system.announcements.form.editTitle')
                : t('system.announcements.form.createTitle')}
            </SheetTitle>
            <SheetDescription>
              {t('system.announcements.form.description')}
            </SheetDescription>
          </SheetHeader>
          <form
            id='announcement-form'
            onSubmit={handleSubmit}
            className='flex-1 space-y-4 overflow-y-auto px-4 py-4'
          >
            <div className='space-y-2'>
              <Label htmlFor='ann-title'>
                {t('system.announcements.form.titleLabel')}
              </Label>
              <Input
                id='ann-title'
                required
                maxLength={200}
                value={form.title}
                onChange={(e) =>
                  setForm((f) => ({ ...f, title: e.target.value }))
                }
                placeholder={t('system.announcements.form.titlePlaceholder')}
              />
            </div>

            <div className='space-y-2'>
              <Label htmlFor='ann-content'>
                {t('system.announcements.form.contentLabel')}
              </Label>
              <Textarea
                id='ann-content'
                required
                maxLength={5000}
                rows={6}
                value={form.content}
                onChange={(e) =>
                  setForm((f) => ({ ...f, content: e.target.value }))
                }
                placeholder={t('system.announcements.form.contentPlaceholder')}
              />
            </div>

            <div className='grid grid-cols-2 gap-4'>
              <div className='space-y-2'>
                <Label>{t('system.announcements.form.severityLabel')}</Label>
                <Select
                  value={form.severity}
                  onValueChange={(val) =>
                    setForm((f) => ({
                      ...f,
                      severity: val as AnnouncementSeverity,
                    }))
                  }
                >
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value='info'>
                      {t('system.announcements.severity.info')}
                    </SelectItem>
                    <SelectItem value='warning'>
                      {t('system.announcements.severity.warning')}
                    </SelectItem>
                    <SelectItem value='critical'>
                      {t('system.announcements.severity.critical')}
                    </SelectItem>
                  </SelectContent>
                </Select>
              </div>
              <div className='space-y-2'>
                <Label>{t('system.announcements.form.statusLabel')}</Label>
                <Select
                  value={form.status}
                  onValueChange={(val) =>
                    setForm((f) => ({
                      ...f,
                      status: val as AnnouncementStatus,
                    }))
                  }
                >
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value='draft'>
                      {t('system.announcements.status.draft')}
                    </SelectItem>
                    <SelectItem value='published'>
                      {t('system.announcements.status.published')}
                    </SelectItem>
                    <SelectItem value='archived'>
                      {t('system.announcements.status.archived')}
                    </SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>

            <div className='grid grid-cols-1 gap-4 sm:grid-cols-2'>
              <div className='space-y-2'>
                <Label htmlFor='ann-starts'>
                  {t('system.announcements.form.startsAtLabel')}
                </Label>
                <Input
                  id='ann-starts'
                  type='datetime-local'
                  value={form.startsAt}
                  onChange={(e) =>
                    setForm((f) => ({ ...f, startsAt: e.target.value }))
                  }
                />
              </div>
              <div className='space-y-2'>
                <Label htmlFor='ann-expires'>
                  {t('system.announcements.form.expiresAtLabel')}
                </Label>
                <Input
                  id='ann-expires'
                  type='datetime-local'
                  value={form.expiresAt}
                  onChange={(e) =>
                    setForm((f) => ({ ...f, expiresAt: e.target.value }))
                  }
                />
              </div>
            </div>

            <div className='flex items-center justify-between rounded-md border p-3'>
              <div className='space-y-0.5'>
                <Label htmlFor='ann-pinned'>
                  {t('system.announcements.form.pinnedLabel')}
                </Label>
                <p className='text-xs text-muted-foreground'>
                  {t('system.announcements.form.pinnedHint')}
                </p>
              </div>
              <Switch
                id='ann-pinned'
                checked={form.pinned}
                onCheckedChange={(checked) =>
                  setForm((f) => ({ ...f, pinned: checked }))
                }
              />
            </div>

            {formError ? (
              <p className='text-sm text-destructive'>{formError}</p>
            ) : null}
          </form>
          <SheetFooter className='border-t pt-4'>
            <Button
              type='button'
              variant='outline'
              disabled={saveMutation.isPending}
              onClick={() => setSheetOpen(false)}
            >
              {t('common.cancel')}
            </Button>
            <Button
              type='submit'
              form='announcement-form'
              disabled={saveMutation.isPending}
            >
              {saveMutation.isPending ? (
                <Loader2 className='me-1.5 h-4 w-4 animate-spin' />
              ) : null}
              {saveMutation.isPending ? t('common.saving') : t('common.save')}
            </Button>
          </SheetFooter>
        </SheetContent>
      </Sheet>

      <ConfirmDialog
        open={Boolean(deleting)}
        onOpenChange={(open) => {
          if (!open) setDeleting(null)
        }}
        title={t('system.announcements.deleteDialog.title')}
        desc={t('system.announcements.deleteDialog.description', {
          title: deleting?.title ?? '',
        })}
        cancelBtnText={t('common.cancel')}
        confirmText={t('common.delete')}
        destructive
        isLoading={deleteMutation.isPending}
        handleConfirm={() => {
          if (deleting) deleteMutation.mutate(deleting.id)
        }}
      />

      <ConfirmDialog
        open={bulkDeleteOpen}
        onOpenChange={setBulkDeleteOpen}
        title={t('system.announcements.bulk.deleteTitle')}
        desc={t('system.announcements.bulk.deleteDescription', {
          count: selectedIds.length,
        })}
        cancelBtnText={t('common.cancel')}
        confirmText={t('common.delete')}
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
