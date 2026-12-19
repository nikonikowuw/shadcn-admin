import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  type ColumnDef,
  type ColumnFiltersState,
  type Row,
  type SortingState,
  type VisibilityState,
  flexRender,
  getCoreRowModel,
  getFacetedRowModel,
  getFacetedUniqueValues,
  getFilteredRowModel,
  getPaginationRowModel,
  getSortedRowModel,
  useReactTable,
} from '@tanstack/react-table'
import {
  ChevronRight,
  MoreHorizontal,
  Pencil,
  Plus,
  Trash2,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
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
import { ConfirmDialog } from '@/components/confirm-dialog'
import {
  DataTableColumnHeader,
  DataTablePagination,
  DataTableToolbar,
} from '@/components/data-table'
import { LanguageSwitch } from '@/components/language-switch'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { PermissionGuard, usePermission } from '@/components/permission-guard'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { Search } from '@/components/search'
import { ThemeSwitch } from '@/components/theme-switch'
import { ForbiddenError } from '@/features/errors/forbidden'
import {
  type DictColor,
  type DictItem,
  type DictTypeItem,
  sysconfigApi,
} from '../sysconfig-api'
import { DictItemDialog, DictTypeDialog } from './components/dict-dialogs'

// Static color class allowlist prevents dynamic Tailwind class generation issues.
const COLOR_DOT_CLASSES: Record<Exclude<DictColor, ''>, string> = {
  slate: 'bg-slate-500',
  blue: 'bg-blue-500',
  emerald: 'bg-emerald-500',
  amber: 'bg-amber-500',
  rose: 'bg-rose-500',
  violet: 'bg-violet-500',
}

const STATUS_FILTER_VALUES = ['active', 'disabled'] as const

function matchesStatusFilter<T>(
  row: Row<T>,
  _id: string,
  value: unknown
): boolean {
  if (!Array.isArray(value) || value.length === 0) return true
  return value.includes(row.getValue('status'))
}

export function SystemDictsPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const canRead = usePermission('dict:read')
  const canUpdate = usePermission('dict:update')
  const canDelete = usePermission('dict:delete')

  const [selectedTypeId, setSelectedTypeId] = useState<string | null>(null)
  const [typeGlobalFilter, setTypeGlobalFilter] = useState('')
  const [typeColumnFilters, setTypeColumnFilters] =
    useState<ColumnFiltersState>([])
  const [typeSorting, setTypeSorting] = useState<SortingState>([])
  const [typeColumnVisibility, setTypeColumnVisibility] =
    useState<VisibilityState>({})
  const [itemGlobalFilter, setItemGlobalFilter] = useState('')
  const [itemColumnFilters, setItemColumnFilters] =
    useState<ColumnFiltersState>([])
  const [itemSorting, setItemSorting] = useState<SortingState>([])
  const [itemColumnVisibility, setItemColumnVisibility] =
    useState<VisibilityState>({})
  const [createTypeOpen, setCreateTypeOpen] = useState(false)
  const [editType, setEditType] = useState<DictTypeItem | null>(null)
  const [deleteType, setDeleteType] = useState<DictTypeItem | null>(null)
  const [createItemOpen, setCreateItemOpen] = useState(false)
  const [editItem, setEditItem] = useState<DictItem | null>(null)
  const [deleteItem, setDeleteItem] = useState<DictItem | null>(null)

  const typesQuery = useQuery({
    queryKey: ['system-dict-types'],
    queryFn: () => sysconfigApi.listDictTypes(),
    enabled: canRead,
  })

  const hasTypeActions = canUpdate || canDelete

  const typeColumns: ColumnDef<DictTypeItem>[] = [
    {
      accessorKey: 'name',
      meta: { label: t('system.dicts.name') },
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title={t('system.dicts.name')} />
      ),
      cell: ({ row }) => (
        <div className='flex items-center gap-1.5'>
          <span className='font-medium'>{row.original.name}</span>
          {row.original.is_system && (
            <Badge variant='outline' className='text-[10px]'>
              {t('system.dicts.systemBadge')}
            </Badge>
          )}
        </div>
      ),
    },
    {
      accessorKey: 'code',
      meta: { label: t('system.dicts.code') },
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title={t('system.dicts.code')} />
      ),
      cell: ({ row }) => (
        <code className='font-mono text-xs'>{row.original.code}</code>
      ),
    },
    {
      accessorKey: 'description',
      meta: { label: t('system.dicts.typeDescription') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.dicts.typeDescription')}
        />
      ),
      cell: ({ row }) => (
        <span className='block max-w-[260px] truncate text-xs text-muted-foreground'>
          {row.original.description || '-'}
        </span>
      ),
    },
    {
      accessorKey: 'item_count',
      meta: { label: t('system.dicts.itemCountColumn') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.dicts.itemCountColumn')}
        />
      ),
      cell: ({ row }) => (
        <span className='text-xs tabular-nums'>{row.original.item_count}</span>
      ),
    },
    {
      accessorKey: 'status',
      meta: { label: t('system.common.status') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.common.status')}
        />
      ),
      filterFn: matchesStatusFilter,
      cell: ({ row }) => (
        <Badge
          variant={row.original.status === 'active' ? 'default' : 'secondary'}
        >
          {t(`system.common.${row.original.status}`)}
        </Badge>
      ),
    },
    ...(hasTypeActions
      ? [
          {
            id: 'actions',
            cell: ({ row }) => {
              const dictType = row.original
              const canDeleteRow = canDelete && !dictType.is_system
              if (!canUpdate && !canDeleteRow) return null
              return (
                <div
                  className='flex justify-end'
                  onClick={(e) => e.stopPropagation()}
                >
                  <DropdownMenu modal={false}>
                    <DropdownMenuTrigger asChild>
                      <Button variant='ghost' className='h-8 w-8 p-0'>
                        <MoreHorizontal className='h-4 w-4' />
                        <span className='sr-only'>
                          {t('system.common.actions')}
                        </span>
                      </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align='end' className='w-[180px]'>
                      <DropdownMenuItem
                        onClick={() => setSelectedTypeId(dictType.id)}
                      >
                        <ChevronRight className='mr-2 h-4 w-4' />
                        {t('system.dicts.manageItems')}
                      </DropdownMenuItem>
                      {canUpdate ? (
                        <DropdownMenuItem onClick={() => setEditType(dictType)}>
                          <Pencil className='mr-2 h-4 w-4' />
                          {t('system.common.edit')}
                        </DropdownMenuItem>
                      ) : null}
                      {canDeleteRow ? (
                        <>
                          {canUpdate && <DropdownMenuSeparator />}
                          <DropdownMenuItem
                            className='text-destructive focus:text-destructive'
                            onClick={() => setDeleteType(dictType)}
                          >
                            <Trash2 className='mr-2 h-4 w-4' />
                            {t('system.common.delete')}
                          </DropdownMenuItem>
                        </>
                      ) : null}
                    </DropdownMenuContent>
                  </DropdownMenu>
                </div>
              )
            },
          } satisfies ColumnDef<DictTypeItem>,
        ]
      : []),
  ]

  const typesTable = useReactTable({
    data: typesQuery.data ?? [],
    columns: typeColumns,
    state: {
      globalFilter: typeGlobalFilter,
      columnFilters: typeColumnFilters,
      sorting: typeSorting,
      columnVisibility: typeColumnVisibility,
    },
    onGlobalFilterChange: setTypeGlobalFilter,
    onColumnFiltersChange: setTypeColumnFilters,
    onSortingChange: setTypeSorting,
    onColumnVisibilityChange: setTypeColumnVisibility,
    globalFilterFn: (row, _columnId, filterValue) => {
      const q = String(filterValue ?? '')
        .trim()
        .toLowerCase()
      if (!q) return true
      return (
        row.original.name.toLowerCase().includes(q) ||
        row.original.code.toLowerCase().includes(q)
      )
    },
    getCoreRowModel: getCoreRowModel(),
    getFilteredRowModel: getFilteredRowModel(),
    getSortedRowModel: getSortedRowModel(),
    getPaginationRowModel: getPaginationRowModel(),
    getFacetedRowModel: getFacetedRowModel(),
    getFacetedUniqueValues: getFacetedUniqueValues(),
  })

  // 当前选中类型被筛选条件隐藏时回退到筛选结果首项，避免右侧表格展示已不可见的字典
  const filteredTypes = typesTable
    .getFilteredRowModel()
    .rows.map((row) => row.original)
  const activeType =
    filteredTypes.find((item) => item.id === selectedTypeId) ??
    filteredTypes[0] ??
    null

  const showItemActions = canUpdate || canDelete

  const itemsQuery = useQuery({
    queryKey: ['system-dict-items', activeType?.id],
    queryFn: () => sysconfigApi.listDictItems(activeType!.id),
    enabled: canRead && !!activeType,
  })

  const itemColumns: ColumnDef<DictItem>[] = [
    {
      accessorKey: 'label',
      meta: { label: t('system.dicts.label') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.dicts.label')}
        />
      ),
      cell: ({ row }) => (
        <div className='flex items-center gap-2'>
          {row.original.color && (
            <span
              className={cn(
                'h-2.5 w-2.5 rounded-full',
                COLOR_DOT_CLASSES[row.original.color]
              )}
            />
          )}
          <span className='font-medium'>{row.original.label}</span>
          {row.original.is_system && (
            <Badge variant='outline' className='text-[10px]'>
              {t('system.dicts.systemBadge')}
            </Badge>
          )}
        </div>
      ),
    },
    {
      accessorKey: 'value',
      meta: { label: t('system.dicts.value') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.dicts.value')}
        />
      ),
      cell: ({ row }) => (
        <code className='font-mono text-xs'>{row.original.value}</code>
      ),
    },
    {
      accessorKey: 'sort_order',
      meta: { label: t('system.dicts.sortOrder') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.dicts.sortOrder')}
        />
      ),
      cell: ({ row }) => (
        <span className='text-xs tabular-nums'>{row.original.sort_order}</span>
      ),
    },
    {
      accessorKey: 'status',
      meta: { label: t('system.common.status') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.common.status')}
        />
      ),
      filterFn: matchesStatusFilter,
      cell: ({ row }) => (
        <Badge
          variant={row.original.status === 'active' ? 'default' : 'secondary'}
        >
          {t(`system.common.${row.original.status}`)}
        </Badge>
      ),
    },
    {
      accessorKey: 'remark',
      meta: { label: t('system.dicts.remark') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.dicts.remark')}
        />
      ),
      cell: ({ row }) => (
        <span
          className='block max-w-[200px] truncate text-xs text-muted-foreground'
          title={row.original.remark || undefined}
        >
          {row.original.remark || '-'}
        </span>
      ),
    },
    ...(showItemActions
      ? [
          {
            id: 'actions',
            cell: ({ row }) => {
              const item = row.original
              const canDeleteRow = canDelete && !item.is_system
              if (!canUpdate && !canDeleteRow) return null
              return (
                <div className='flex justify-end'>
                  <DropdownMenu modal={false}>
                    <DropdownMenuTrigger asChild>
                      <Button variant='ghost' className='h-8 w-8 p-0'>
                        <MoreHorizontal className='h-4 w-4' />
                        <span className='sr-only'>
                          {t('system.common.actions')}
                        </span>
                      </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align='end' className='w-[160px]'>
                      {canUpdate ? (
                        <DropdownMenuItem onClick={() => setEditItem(item)}>
                          <Pencil className='mr-2 h-4 w-4' />
                          {t('system.common.edit')}
                        </DropdownMenuItem>
                      ) : null}
                      {canDeleteRow ? (
                        <>
                          {canUpdate && <DropdownMenuSeparator />}
                          <DropdownMenuItem
                            className='text-destructive focus:text-destructive'
                            onClick={() => setDeleteItem(item)}
                          >
                            <Trash2 className='mr-2 h-4 w-4' />
                            {t('system.common.delete')}
                          </DropdownMenuItem>
                        </>
                      ) : null}
                    </DropdownMenuContent>
                  </DropdownMenu>
                </div>
              )
            },
          } satisfies ColumnDef<DictItem>,
        ]
      : []),
  ]

  const itemsTable = useReactTable({
    data: itemsQuery.data ?? [],
    columns: itemColumns,
    state: {
      globalFilter: itemGlobalFilter,
      columnFilters: itemColumnFilters,
      sorting: itemSorting,
      columnVisibility: itemColumnVisibility,
    },
    onGlobalFilterChange: setItemGlobalFilter,
    onColumnFiltersChange: setItemColumnFilters,
    onSortingChange: setItemSorting,
    onColumnVisibilityChange: setItemColumnVisibility,
    globalFilterFn: (row, _columnId, filterValue) => {
      const q = String(filterValue ?? '')
        .trim()
        .toLowerCase()
      if (!q) return true
      return (
        row.original.label.toLowerCase().includes(q) ||
        row.original.value.toLowerCase().includes(q)
      )
    },
    getCoreRowModel: getCoreRowModel(),
    getFilteredRowModel: getFilteredRowModel(),
    getSortedRowModel: getSortedRowModel(),
    getPaginationRowModel: getPaginationRowModel(),
    getFacetedRowModel: getFacetedRowModel(),
    getFacetedUniqueValues: getFacetedUniqueValues(),
  })

  const createTypeMutation = useMutation({
    mutationFn: sysconfigApi.createDictType,
    onSuccess: (created) => {
      toast.success(t('system.dicts.typeCreated'))
      setCreateTypeOpen(false)
      setSelectedTypeId(created.id)
      void queryClient.invalidateQueries({ queryKey: ['system-dict-types'] })
    },
  })

  const updateTypeMutation = useMutation({
    mutationFn: ({
      id,
      body,
    }: {
      id: string
      body: Parameters<typeof sysconfigApi.updateDictType>[1]
    }) => sysconfigApi.updateDictType(id, body),
    onSuccess: () => {
      toast.success(t('system.dicts.typeUpdated'))
      setEditType(null)
      void queryClient.invalidateQueries({ queryKey: ['system-dict-types'] })
    },
  })

  const deleteTypeMutation = useMutation({
    mutationFn: sysconfigApi.deleteDictType,
    onSuccess: (_data, id) => {
      toast.success(t('system.dicts.typeDeleted'))
      setDeleteType(null)
      if (selectedTypeId === id) setSelectedTypeId(null)
      queryClient.removeQueries({ queryKey: ['system-dict-items', id] })
      void queryClient.invalidateQueries({ queryKey: ['system-dict-types'] })
    },
  })

  const createItemMutation = useMutation({
    mutationFn: ({
      typeId,
      body,
    }: {
      typeId: string
      body: Parameters<typeof sysconfigApi.createDictItem>[1]
    }) => sysconfigApi.createDictItem(typeId, body),
    onSuccess: (_data, vars) => {
      toast.success(t('system.dicts.itemCreated'))
      setCreateItemOpen(false)
      void queryClient.invalidateQueries({ queryKey: ['system-dict-types'] })
      void queryClient.invalidateQueries({
        queryKey: ['system-dict-items', vars.typeId],
      })
    },
  })

  const updateItemMutation = useMutation({
    mutationFn: ({
      id,
      body,
    }: {
      id: string
      body: Parameters<typeof sysconfigApi.updateDictItem>[1]
    }) => sysconfigApi.updateDictItem(id, body),
    onSuccess: (updated) => {
      toast.success(t('system.dicts.itemUpdated'))
      setEditItem(null)
      void queryClient.invalidateQueries({
        queryKey: ['system-dict-items', updated.type_id],
      })
    },
  })

  const deleteItemMutation = useMutation({
    mutationFn: ({ id }: { id: string; typeId: string }) =>
      sysconfigApi.deleteDictItem(id),
    onSuccess: (_data, vars) => {
      toast.success(t('system.dicts.itemDeleted'))
      setDeleteItem(null)
      void queryClient.invalidateQueries({ queryKey: ['system-dict-types'] })
      void queryClient.invalidateQueries({
        queryKey: ['system-dict-items', vars.typeId],
      })
    },
  })

  if (!canRead) {
    return <ForbiddenError />
  }

  const statusFilterOptions = STATUS_FILTER_VALUES.map((status) => ({
    label: t(`system.common.${status}`),
    value: status as string,
  }))

  return (
    <>
      <Header fixed>
        <Search />
        <div className='ms-auto flex items-center space-x-4'>
          <LanguageSwitch />
          <ThemeSwitch />
          <ProfileDropdown />
        </div>
      </Header>

      <Main className='flex flex-1 flex-col gap-4 sm:gap-6'>
        <div className='flex flex-wrap items-end justify-between gap-2'>
          <div>
            <h2 className='text-2xl font-bold tracking-tight'>
              {t('system.dicts.title')}
            </h2>
            <p className='text-muted-foreground'>
              {t('system.dicts.description')}
            </p>
          </div>
          <PermissionGuard code='dict:create'>
            <Button
              onClick={() => setCreateTypeOpen(true)}
              className='space-x-1'
            >
              <span>{t('system.dicts.newType')}</span>
              <Plus size={18} />
            </Button>
          </PermissionGuard>
        </div>

        <div className='flex flex-1 flex-col gap-4'>
          <h3 className='text-lg font-semibold tracking-tight'>
            {t('system.dicts.typesSectionTitle')}
          </h3>

          <DataTableToolbar
            table={typesTable}
            searchPlaceholder={t('system.dicts.searchTypePlaceholder')}
            filters={[
              {
                columnId: 'status',
                title: t('system.common.status'),
                options: statusFilterOptions,
              },
            ]}
          />

          <div className='overflow-hidden rounded-md border'>
            <Table>
              <TableHeader>
                {typesTable.getHeaderGroups().map((headerGroup) => (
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
                {typesQuery.isLoading ? (
                  <TableRow>
                    <TableCell
                      colSpan={typeColumns.length}
                      className='h-24 text-center'
                    >
                      {t('system.common.loading')}
                    </TableCell>
                  </TableRow>
                ) : typesQuery.isError ? (
                  <TableRow>
                    <TableCell
                      colSpan={typeColumns.length}
                      className='h-24 text-center'
                    >
                      <div className='flex flex-col items-center gap-2'>
                        <p className='text-sm text-destructive'>
                          {t('system.dicts.loadError')}
                        </p>
                        <Button
                          size='sm'
                          variant='outline'
                          onClick={() => void typesQuery.refetch()}
                        >
                          {t('system.dicts.retry')}
                        </Button>
                      </div>
                    </TableCell>
                  </TableRow>
                ) : typesTable.getRowModel().rows.length ? (
                  typesTable.getRowModel().rows.map((row) => {
                    const isActive = activeType?.id === row.original.id
                    const isDisabled = row.original.status === 'disabled'
                    return (
                      <TableRow
                        key={row.id}
                        data-state={isActive ? 'selected' : undefined}
                        onClick={() => setSelectedTypeId(row.original.id)}
                        className={cn(
                          'cursor-pointer',
                          isActive && 'bg-muted/50',
                          isDisabled && 'text-muted-foreground'
                        )}
                      >
                        {row.getVisibleCells().map((cell) => (
                          <TableCell key={cell.id} className='first:ps-2.5'>
                            {flexRender(
                              cell.column.columnDef.cell,
                              cell.getContext()
                            )}
                          </TableCell>
                        ))}
                      </TableRow>
                    )
                  })
                ) : (
                  <TableRow>
                    <TableCell
                      colSpan={typeColumns.length}
                      className='h-24 text-center text-muted-foreground'
                    >
                      {t('system.dicts.emptyTypes')}
                    </TableCell>
                  </TableRow>
                )}
              </TableBody>
            </Table>
          </div>

          <DataTablePagination table={typesTable} />

          <div className='flex flex-wrap items-end justify-between gap-2'>
            <div className='space-y-1'>
              <div className='flex items-center gap-2'>
                <h3 className='text-lg font-semibold tracking-tight'>
                  {activeType
                    ? activeType.name
                    : t('system.dicts.itemsSectionTitle')}
                </h3>
                {activeType?.status === 'disabled' && (
                  <Badge variant='secondary'>
                    {t('system.common.disabled')}
                  </Badge>
                )}
              </div>
              <p className='text-sm text-muted-foreground'>
                {activeType
                  ? `${activeType.code}${activeType.description ? ` · ${activeType.description}` : ''}`
                  : t('system.dicts.selectTypeHint')}
              </p>
            </div>
            {activeType && (
              <PermissionGuard code='dict:create'>
                <Button
                  onClick={() => setCreateItemOpen(true)}
                  className='space-x-1'
                >
                  <span>{t('system.dicts.newItem')}</span>
                  <Plus size={18} />
                </Button>
              </PermissionGuard>
            )}
          </div>

          {!activeType ? (
            <div className='flex h-40 items-center justify-center rounded-md border border-dashed text-sm text-muted-foreground'>
              {t('system.dicts.selectTypeHint')}
            </div>
          ) : (
            <>
              <DataTableToolbar
                table={itemsTable}
                searchPlaceholder={t('system.dicts.searchItemPlaceholder')}
                filters={[
                  {
                    columnId: 'status',
                    title: t('system.common.status'),
                    options: statusFilterOptions,
                  },
                ]}
              />

              <div className='overflow-hidden rounded-md border'>
                <Table>
                  <TableHeader>
                    {itemsTable.getHeaderGroups().map((headerGroup) => (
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
                    {itemsQuery.isLoading ? (
                      <TableRow>
                        <TableCell
                          colSpan={itemColumns.length}
                          className='h-24 text-center'
                        >
                          {t('system.common.loading')}
                        </TableCell>
                      </TableRow>
                    ) : itemsQuery.isError ? (
                      <TableRow>
                        <TableCell
                          colSpan={itemColumns.length}
                          className='h-24 text-center'
                        >
                          <div className='flex flex-col items-center gap-2'>
                            <p className='text-sm text-destructive'>
                              {t('system.dicts.loadError')}
                            </p>
                            <Button
                              size='sm'
                              variant='outline'
                              onClick={() => void itemsQuery.refetch()}
                            >
                              {t('system.dicts.retry')}
                            </Button>
                          </div>
                        </TableCell>
                      </TableRow>
                    ) : itemsTable.getRowModel().rows.length ? (
                      itemsTable.getRowModel().rows.map((row) => (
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
                          colSpan={itemColumns.length}
                          className='h-24 text-center text-muted-foreground'
                        >
                          {t('system.dicts.emptyItems')}
                        </TableCell>
                      </TableRow>
                    )}
                  </TableBody>
                </Table>
              </div>

              <DataTablePagination table={itemsTable} className='mt-auto' />
            </>
          )}
        </div>

        {createTypeOpen && (
          <DictTypeDialog
            open
            mode='create'
            isPending={createTypeMutation.isPending}
            onClose={() => setCreateTypeOpen(false)}
            onCreate={(body) => createTypeMutation.mutate(body)}
            onUpdate={() => undefined}
          />
        )}

        {editType && (
          <DictTypeDialog
            key={editType.id}
            open
            mode='edit'
            initial={editType}
            isPending={updateTypeMutation.isPending}
            onClose={() => setEditType(null)}
            onCreate={() => undefined}
            onUpdate={(id, body) => updateTypeMutation.mutate({ id, body })}
          />
        )}

        {createItemOpen && (
          <DictItemDialog
            open
            mode='create'
            isPending={createItemMutation.isPending}
            onClose={() => setCreateItemOpen(false)}
            onCreate={(body) => {
              if (activeType) {
                createItemMutation.mutate({ typeId: activeType.id, body })
              }
            }}
            onUpdate={() => undefined}
          />
        )}

        {editItem && (
          <DictItemDialog
            key={editItem.id}
            open
            mode='edit'
            initial={editItem}
            isPending={updateItemMutation.isPending}
            onClose={() => setEditItem(null)}
            onCreate={() => undefined}
            onUpdate={(id, body) => updateItemMutation.mutate({ id, body })}
          />
        )}

        <ConfirmDialog
          open={!!deleteType}
          onOpenChange={(open) => !open && setDeleteType(null)}
          title={t('system.common.delete')}
          desc={t('system.dicts.confirmDeleteType', {
            name: deleteType?.name ?? '',
          })}
          cancelBtnText={t('system.common.cancel')}
          confirmText={t('system.common.delete')}
          destructive
          isLoading={deleteTypeMutation.isPending}
          handleConfirm={() => {
            if (deleteType) deleteTypeMutation.mutate(deleteType.id)
          }}
        />

        <ConfirmDialog
          open={!!deleteItem}
          onOpenChange={(open) => !open && setDeleteItem(null)}
          title={t('system.common.delete')}
          desc={t('system.dicts.confirmDeleteItem', {
            label: deleteItem?.label ?? '',
          })}
          cancelBtnText={t('system.common.cancel')}
          confirmText={t('system.common.delete')}
          destructive
          isLoading={deleteItemMutation.isPending}
          handleConfirm={() => {
            if (deleteItem) {
              deleteItemMutation.mutate({
                id: deleteItem.id,
                typeId: deleteItem.type_id,
              })
            }
          }}
        />
      </Main>
    </>
  )
}
