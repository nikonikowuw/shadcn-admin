import { useState } from 'react'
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
import { MoreHorizontal, Pencil, Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { isApiError } from '@/lib/api-client'
import { formatDateTime } from '@/lib/datetime'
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
import { Textarea } from '@/components/ui/textarea'
import {
  DataTableBulkActions,
  DataTableColumnHeader,
  DataTablePagination,
  DataTableToolbar,
} from '@/components/data-table'
import { LanguageSwitch } from '@/components/language-switch'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { Search } from '@/components/search'
import { ThemeSwitch } from '@/components/theme-switch'
import {
  itemsApi,
  type Item,
  type ItemStatus,
  type ListItemsQuery,
} from './api'

function statusBadgeVariant(
  status: ItemStatus
): 'secondary' | 'default' | 'outline' {
  switch (status) {
    case 'active':
      return 'default'
    case 'archived':
      return 'outline'
    default:
      return 'secondary'
  }
}

export function Items() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()

  const [sorting, setSorting] = useState<SortingState>([])
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>([])
  const [columnVisibility, setColumnVisibility] = useState<VisibilityState>({})
  const [rowSelection, setRowSelection] = useState({})
  const [globalFilter, setGlobalFilter] = useState('')
  const [pagination, setPagination] = useState<PaginationState>({
    pageIndex: 0,
    pageSize: 20,
  })

  const [editorOpen, setEditorOpen] = useState(false)
  const [editingItem, setEditingItem] = useState<Item | null>(null)
  const [formTitle, setFormTitle] = useState('')
  const [formDescription, setFormDescription] = useState('')
  const [formStatus, setFormStatus] = useState<ItemStatus>('draft')

  const statusFilter = columnFilters.find((f) => f.id === 'status')?.value as
    | ItemStatus[]
    | undefined
  const activeSort = sorting[0]
  const sortBy =
    activeSort?.id === 'title' || activeSort?.id === 'created_at'
      ? activeSort.id
      : undefined

  const listQuery: ListItemsQuery = {
    keyword: globalFilter.trim() || undefined,
    status: statusFilter?.length === 1 ? statusFilter[0] : undefined,
    sort_by: sortBy,
    sort_dir: activeSort ? (activeSort.desc ? 'desc' : 'asc') : undefined,
    page: pagination.pageIndex + 1,
    page_size: pagination.pageSize,
  }

  const itemsQuery = useQuery({
    queryKey: ['items', listQuery],
    queryFn: () => itemsApi.list(listQuery),
    placeholderData: keepPreviousData,
  })

  const saveMutation = useMutation({
    mutationFn: async () => {
      if (editingItem) {
        return itemsApi.update(editingItem.id, {
          title: formTitle.trim(),
          description: formDescription.trim(),
          status: formStatus,
        })
      }
      return itemsApi.create({
        title: formTitle.trim(),
        description: formDescription.trim(),
        status: formStatus,
      })
    },
    onSuccess: () => {
      toast.success(
        editingItem ? t('items.toast.updated') : t('items.toast.created')
      )
      setEditorOpen(false)
      void queryClient.invalidateQueries({ queryKey: ['items'] })
    },
    onError: (err) => {
      toast.error(isApiError(err) ? err.message : t('items.toast.saveFailed'))
    },
  })

  const deleteMutation = useMutation({
    mutationFn: (id: string) => itemsApi.remove(id),
    onSuccess: () => {
      toast.success(t('items.toast.deleted'))
      void queryClient.invalidateQueries({ queryKey: ['items'] })
    },
    onError: (err) => {
      toast.error(isApiError(err) ? err.message : t('items.toast.deleteFailed'))
    },
  })

  const batchDeleteMutation = useMutation({
    mutationFn: (ids: string[]) => itemsApi.batchDelete(ids),
    onSuccess: (res) => {
      toast.success(t('items.toast.batchDeleted', { count: res.affected }))
      setRowSelection({})
      void queryClient.invalidateQueries({ queryKey: ['items'] })
    },
    onError: (err) => {
      toast.error(
        isApiError(err) ? err.message : t('items.toast.batchDeleteFailed')
      )
    },
  })

  const batchStatusMutation = useMutation({
    mutationFn: ({ ids, status }: { ids: string[]; status: ItemStatus }) =>
      itemsApi.batchUpdateStatus(ids, status),
    onSuccess: (res) => {
      toast.success(t('items.toast.batchUpdated', { count: res.affected }))
      setRowSelection({})
      void queryClient.invalidateQueries({ queryKey: ['items'] })
    },
    onError: (err) => {
      toast.error(
        isApiError(err) ? err.message : t('items.toast.batchUpdateFailed')
      )
    },
  })

  function openCreate() {
    setEditingItem(null)
    setFormTitle('')
    setFormDescription('')
    setFormStatus('draft')
    setEditorOpen(true)
  }

  function openEdit(item: Item) {
    setEditingItem(item)
    setFormTitle(item.title)
    setFormDescription(item.description)
    setFormStatus(item.status)
    setEditorOpen(true)
  }

  const columns: ColumnDef<Item>[] = [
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
          onCheckedChange={(value) => row.toggleSelected(!!value)}
          aria-label='Select row'
          className='translate-y-[2px]'
        />
      ),
      enableSorting: false,
      enableHiding: false,
    },
    {
      accessorKey: 'title',
      meta: { label: t('items.colTitle') },
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title={t('items.colTitle')} />
      ),
      cell: ({ row }) => (
        <div className='max-w-[420px]'>
          <div className='truncate font-medium'>{row.original.title}</div>
          {row.original.description ? (
            <div className='truncate text-xs text-muted-foreground'>
              {row.original.description}
            </div>
          ) : null}
        </div>
      ),
    },
    {
      accessorKey: 'status',
      meta: { label: t('items.colStatus') },
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title={t('items.colStatus')} />
      ),
      cell: ({ row }) => (
        <Badge variant={statusBadgeVariant(row.original.status)}>
          {t(`items.status.${row.original.status}`)}
        </Badge>
      ),
      enableSorting: false,
    },
    {
      accessorKey: 'created_at',
      meta: { label: t('items.colCreated') },
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title={t('items.colCreated')} />
      ),
      cell: ({ row }) => (
        <span className='text-sm text-muted-foreground'>
          {formatDateTime(row.original.created_at)}
        </span>
      ),
    },
    {
      id: 'actions',
      cell: ({ row }) => (
        <div className='flex justify-end'>
          <DropdownMenu modal={false}>
            <DropdownMenuTrigger asChild>
              <Button
                variant='ghost'
                className='flex h-8 w-8 p-0 data-[state=open]:bg-muted'
                aria-label={t('items.colActions')}
              >
                <MoreHorizontal className='h-4 w-4' />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align='end' className='w-[140px]'>
              <DropdownMenuItem onClick={() => openEdit(row.original)}>
                <Pencil className='mr-2 h-4 w-4' />
                {t('common.edit')}
              </DropdownMenuItem>
              <DropdownMenuSeparator />
              <DropdownMenuItem
                className='text-destructive focus:text-destructive'
                onClick={() => deleteMutation.mutate(row.original.id)}
              >
                <Trash2 className='mr-2 h-4 w-4' />
                {t('common.delete')}
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      ),
    },
  ]

  const table = useReactTable({
    data: itemsQuery.data?.items ?? [],
    columns,
    rowCount: itemsQuery.data?.pagination.total ?? 0,
    manualPagination: true,
    manualSorting: true,
    manualFiltering: true,
    state: {
      sorting,
      columnFilters,
      columnVisibility,
      rowSelection,
      globalFilter,
      pagination,
    },
    enableRowSelection: true,
    onRowSelectionChange: setRowSelection,
    onSortingChange: (updater) => {
      setSorting(updater)
      setPagination((prev) => ({ ...prev, pageIndex: 0 }))
    },
    onColumnFiltersChange: (updater) => {
      setColumnFilters(updater)
      setPagination((prev) => ({ ...prev, pageIndex: 0 }))
    },
    onColumnVisibilityChange: setColumnVisibility,
    onGlobalFilterChange: (updater) => {
      setGlobalFilter(updater)
      setPagination((prev) => ({ ...prev, pageIndex: 0 }))
    },
    onPaginationChange: setPagination,
    getCoreRowModel: getCoreRowModel(),
  })

  return (
    <>
      <Header fixed>
        <Search />
        <div className='ms-auto flex items-center space-x-2'>
          <LanguageSwitch />
          <ThemeSwitch />
          <ProfileDropdown />
        </div>
      </Header>

      <Main className='flex flex-1 flex-col gap-4 sm:gap-6'>
        <div className='flex flex-wrap items-end justify-between gap-2'>
          <div>
            <h2 className='text-2xl font-bold tracking-tight'>
              {t('items.title')}
            </h2>
            <p className='text-muted-foreground'>{t('items.subtitle')}</p>
          </div>
          <div className='flex gap-2'>
            <Button onClick={openCreate} className='space-x-1'>
              <span>{t('common.create')}</span>
              <Plus size={18} />
            </Button>
          </div>
        </div>

        <div className='flex flex-1 flex-col gap-4'>
          <DataTableToolbar
            table={table}
            searchPlaceholder={t('items.filterPlaceholder')}
            filters={[
              {
                columnId: 'status',
                title: t('items.colStatus'),
                options: [
                  { label: t('items.status.draft'), value: 'draft' },
                  { label: t('items.status.active'), value: 'active' },
                  { label: t('items.status.archived'), value: 'archived' },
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
                      <TableHead key={header.id} colSpan={header.colSpan}>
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
                {itemsQuery.isLoading ? (
                  <TableRow>
                    <TableCell
                      colSpan={columns.length}
                      className='h-24 text-center'
                    >
                      {t('common.loading')}
                    </TableCell>
                  </TableRow>
                ) : table.getRowModel().rows?.length ? (
                  table.getRowModel().rows.map((row) => (
                    <TableRow key={row.id}>
                      {row.getVisibleCells().map((cell) => (
                        <TableCell key={cell.id}>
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
                      {t('common.noResults')}
                    </TableCell>
                  </TableRow>
                )}
              </TableBody>
            </Table>
          </div>

          <DataTablePagination table={table} className='mt-auto' />
          <DataTableBulkActions table={table} entityName='item'>
            {(['active', 'draft', 'archived'] as ItemStatus[]).map((status) => (
              <Button
                key={status}
                variant='outline'
                size='sm'
                className='h-8'
                onClick={() => {
                  const ids = table
                    .getFilteredSelectedRowModel()
                    .rows.map((r) => r.original.id)
                  batchStatusMutation.mutate({ ids, status })
                }}
              >
                {t(`items.status.${status}`)}
              </Button>
            ))}
            <Button
              variant='destructive'
              size='sm'
              className='h-8'
              onClick={() => {
                const ids = table
                  .getFilteredSelectedRowModel()
                  .rows.map((r) => r.original.id)
                batchDeleteMutation.mutate(ids)
              }}
            >
              {t('common.delete')}
            </Button>
          </DataTableBulkActions>
        </div>
      </Main>

      <Dialog open={editorOpen} onOpenChange={setEditorOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {editingItem ? t('items.editTitle') : t('items.createTitle')}
            </DialogTitle>
            <DialogDescription>
              {editingItem ? t('items.editDesc') : t('items.createDesc')}
            </DialogDescription>
          </DialogHeader>
          <form
            onSubmit={(e) => {
              e.preventDefault()
              saveMutation.mutate()
            }}
            className='space-y-4'
          >
            <div className='space-y-2'>
              <Label htmlFor='item-title'>{t('items.fieldTitle')}</Label>
              <Input
                id='item-title'
                required
                value={formTitle}
                onChange={(e) => setFormTitle(e.target.value)}
              />
            </div>
            <div className='space-y-2'>
              <Label htmlFor='item-desc'>{t('items.fieldDescription')}</Label>
              <Textarea
                id='item-desc'
                rows={3}
                value={formDescription}
                onChange={(e) => setFormDescription(e.target.value)}
              />
            </div>
            <div className='space-y-2'>
              <Label>{t('items.fieldStatus')}</Label>
              <Select
                value={formStatus}
                onValueChange={(v) => setFormStatus(v as ItemStatus)}
              >
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value='draft'>
                    {t('items.status.draft')}
                  </SelectItem>
                  <SelectItem value='active'>
                    {t('items.status.active')}
                  </SelectItem>
                  <SelectItem value='archived'>
                    {t('items.status.archived')}
                  </SelectItem>
                </SelectContent>
              </Select>
            </div>
            <DialogFooter>
              <Button
                type='button'
                variant='outline'
                onClick={() => setEditorOpen(false)}
              >
                {t('common.cancel')}
              </Button>
              <Button type='submit' disabled={saveMutation.isPending}>
                {saveMutation.isPending ? t('common.saving') : t('common.save')}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  )
}
