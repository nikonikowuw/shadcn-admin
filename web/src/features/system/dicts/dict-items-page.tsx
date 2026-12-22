import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import {
  type ColumnDef,
  type ColumnFiltersState,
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
import { Button, buttonVariants } from '@/components/ui/button'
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
import { ConfirmDialog } from '@/components/confirm-dialog'
import {
  DataTableColumnHeader,
  DataTablePagination,
  DataTableToolbar,
} from '@/components/data-table'
import { Header } from '@/components/layout/header'
import { HeaderActions } from '@/components/layout/header-actions'
import { Main } from '@/components/layout/main'
import { PermissionGuard } from '@/components/permission-guard'
import { Search } from '@/components/search'
import { usePermission } from '@/components/use-permission'
import { ForbiddenError } from '@/features/errors/forbidden'
import { sysconfigApi, type DictItem } from '../sysconfig-api'
import { DictItemDialog } from './components/dict-dialogs'
import {
  DICT_COLOR_BADGE_CLASSES,
  DICT_COLOR_DOT_CLASSES,
  STATUS_FILTER_VALUES,
  dictStatusBadgeClass,
  dictStatusDotClass,
  matchesDictStatusFilter,
} from './table-utils'

export function SystemDictItemsPage({ typeId }: { typeId: string }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const canRead = usePermission('dict:read')
  const canUpdate = usePermission('dict:update')
  const canDelete = usePermission('dict:delete')
  const [globalFilter, setGlobalFilter] = useState('')
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>([])
  const [sorting, setSorting] = useState<SortingState>([])
  const [columnVisibility, setColumnVisibility] = useState<VisibilityState>({})
  const [createOpen, setCreateOpen] = useState(false)
  const [editItem, setEditItem] = useState<DictItem | null>(null)
  const [deleteItem, setDeleteItem] = useState<DictItem | null>(null)

  const typesQuery = useQuery({
    queryKey: ['system-dict-types'],
    queryFn: () => sysconfigApi.listDictTypes(),
    enabled: canRead,
  })
  const dictType = typesQuery.data?.find((item) => item.id === typeId)

  // Gate item fetch on the resolved type to avoid spurious 404 toasts on invalid IDs
  // while the backend exposes list-by-type without a standalone get-type-by-id endpoint.
  const itemsQuery = useQuery({
    queryKey: ['system-dict-items', typeId],
    queryFn: () => sysconfigApi.listDictItems(typeId),
    enabled: canRead && !!dictType,
  })

  const hasItemActions = canUpdate || canDelete
  const itemColumns: ColumnDef<DictItem>[] = [
    {
      accessorKey: 'label',
      enableSorting: true,
      meta: { label: t('system.dicts.label') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.dicts.label')}
        />
      ),
      cell: ({ row }) => {
        const colorLabel = row.original.color
          ? t(`system.dicts.colors.${row.original.color}`)
          : ''
        return (
          <div className='flex items-center gap-2'>
            {row.original.color ? (
              <Badge
                variant='outline'
                title={colorLabel}
                className={cn(
                  'gap-1.5 whitespace-nowrap',
                  DICT_COLOR_BADGE_CLASSES[row.original.color]
                )}
              >
                <span
                  aria-hidden='true'
                  className={cn(
                    'h-1.5 w-1.5 shrink-0 rounded-full',
                    DICT_COLOR_DOT_CLASSES[row.original.color]
                  )}
                />
                <span>{row.original.label}</span>
                <span className='sr-only'>{colorLabel}</span>
              </Badge>
            ) : (
              <span className='font-medium'>{row.original.label}</span>
            )}
            {row.original.is_system && (
              <Badge variant='outline' className='text-[10px]'>
                {t('system.dicts.systemBadge')}
              </Badge>
            )}
          </div>
        )
      },
    },
    {
      accessorKey: 'value',
      enableSorting: true,
      meta: { label: t('system.dicts.value') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.dicts.value')}
        />
      ),
      cell: ({ row }) => (
        <code className='rounded bg-muted px-1.5 py-0.5 font-mono text-xs'>
          {row.original.value}
        </code>
      ),
    },
    {
      accessorKey: 'sort_order',
      enableSorting: true,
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
      filterFn: matchesDictStatusFilter,
      cell: ({ row }) => (
        <Badge
          variant='outline'
          className={cn(
            'gap-1.5 whitespace-nowrap',
            dictStatusBadgeClass(row.original.status)
          )}
        >
          <span
            aria-hidden='true'
            className={cn(
              'h-1.5 w-1.5 shrink-0 rounded-full',
              dictStatusDotClass(row.original.status)
            )}
          />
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
    ...(hasItemActions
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
                        <MoreHorizontal
                          aria-hidden='true'
                          className='h-4 w-4'
                        />
                        <span className='sr-only'>
                          {t('system.common.actions')}
                        </span>
                      </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align='end' className='w-[160px]'>
                      {canUpdate ? (
                        <DropdownMenuItem onClick={() => setEditItem(item)}>
                          <Pencil aria-hidden='true' className='me-2 h-4 w-4' />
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
                            <Trash2
                              aria-hidden='true'
                              className='me-2 h-4 w-4'
                            />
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

  // eslint-disable-next-line react-hooks/incompatible-library -- TanStack Table's table instance is intentionally excluded from compiler memoization.
  const itemsTable = useReactTable({
    data: itemsQuery.data ?? [],
    columns: itemColumns,
    defaultColumn: { enableSorting: false },
    state: {
      globalFilter,
      columnFilters,
      sorting,
      columnVisibility,
    },
    onGlobalFilterChange: setGlobalFilter,
    onColumnFiltersChange: setColumnFilters,
    onSortingChange: setSorting,
    onColumnVisibilityChange: setColumnVisibility,
    globalFilterFn: (row, _columnId, filterValue) => {
      const query = String(filterValue ?? '')
        .trim()
        .toLowerCase()
      if (!query) return true
      return (
        row.original.label.toLowerCase().includes(query) ||
        row.original.value.toLowerCase().includes(query)
      )
    },
    getCoreRowModel: getCoreRowModel(),
    getFilteredRowModel: getFilteredRowModel(),
    getSortedRowModel: getSortedRowModel(),
    getPaginationRowModel: getPaginationRowModel(),
    getFacetedRowModel: getFacetedRowModel(),
    getFacetedUniqueValues: getFacetedUniqueValues(),
  })

  const createMutation = useMutation({
    mutationFn: (body: Parameters<typeof sysconfigApi.createDictItem>[1]) =>
      sysconfigApi.createDictItem(typeId, body),
    onSuccess: (created) => {
      toast.success(t('system.dicts.itemCreated'))
      setCreateOpen(false)
      void queryClient.invalidateQueries({ queryKey: ['system-dict-types'] })
      void queryClient.invalidateQueries({
        queryKey: ['system-dict-items', created.type_id],
      })
    },
  })

  const updateMutation = useMutation({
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

  const deleteMutation = useMutation({
    mutationFn: ({ id }: { id: string; itemTypeId: string }) =>
      sysconfigApi.deleteDictItem(id),
    onSuccess: (_data, variables) => {
      toast.success(t('system.dicts.itemDeleted'))
      setDeleteItem(null)
      void queryClient.invalidateQueries({ queryKey: ['system-dict-types'] })
      void queryClient.invalidateQueries({
        queryKey: ['system-dict-items', variables.itemTypeId],
      })
    },
  })

  if (!canRead) return <ForbiddenError />

  const statusFilterOptions = STATUS_FILTER_VALUES.map((status) => ({
    label: t(`system.common.${status}`),
    value: status,
  }))
  const isFiltered = globalFilter.trim().length > 0 || columnFilters.length > 0

  return (
    <>
      <Header fixed>
        <Search />
        <HeaderActions />
      </Header>

      <Main className='flex flex-1 flex-col gap-4 sm:gap-6'>
        <nav aria-label={t('system.dicts.title')}>
          <ol className='flex items-center gap-1 text-sm'>
            <li>
              <Link
                to='/system/dicts'
                className={cn(
                  buttonVariants({ variant: 'link', size: 'sm' }),
                  'h-auto px-0'
                )}
              >
                {t('system.dicts.title')}
              </Link>
            </li>
            <li aria-hidden='true' className='flex items-center'>
              <ChevronRight className='size-4 text-muted-foreground' />
            </li>
            <li aria-current='page' className='font-medium text-foreground'>
              {dictType?.name ?? t('system.dicts.itemsSectionTitle')}
            </li>
          </ol>
        </nav>

        {typesQuery.isLoading ? (
          <div
            aria-busy='true'
            aria-label={t('system.common.loading')}
            className='space-y-4'
          >
            <div className='flex items-end justify-between gap-2'>
              <div className='space-y-2'>
                <Skeleton className='h-7 w-40' />
                <Skeleton className='h-4 w-64 max-w-full' />
              </div>
              <Skeleton className='h-9 w-28 shrink-0' />
            </div>
            <Skeleton className='h-48 w-full rounded-md' />
          </div>
        ) : typesQuery.isError ? (
          <div className='flex h-24 flex-col items-center justify-center gap-2'>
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
        ) : !dictType ? (
          <div className='flex flex-col items-center gap-3 rounded-md border border-dashed p-8 text-center'>
            <p className='text-sm text-muted-foreground'>
              {t('system.dicts.typeNotFound')}
            </p>
          </div>
        ) : (
          <>
            <div className='flex flex-wrap items-end justify-between gap-2'>
              <div>
                <div className='flex flex-wrap items-center gap-2'>
                  <h2 className='text-2xl font-bold tracking-tight'>
                    {dictType.name}
                  </h2>
                  {dictType.is_system && (
                    <Badge variant='outline'>
                      {t('system.dicts.systemBadge')}
                    </Badge>
                  )}
                  {dictType.status === 'disabled' && (
                    <Badge variant='secondary'>
                      {t('system.common.disabled')}
                    </Badge>
                  )}
                </div>
                <p className='mt-1 flex flex-wrap items-center gap-1.5 text-sm text-muted-foreground'>
                  <code className='rounded bg-muted px-1.5 py-0.5 font-mono text-xs text-foreground'>
                    {dictType.code}
                  </code>
                  {dictType.description ? (
                    <>
                      <span aria-hidden='true'>·</span>
                      <span>{dictType.description}</span>
                    </>
                  ) : null}
                </p>
              </div>
              <PermissionGuard code='dict:create'>
                <Button onClick={() => setCreateOpen(true)} className='gap-1'>
                  <span>{t('system.dicts.newItem')}</span>
                  <Plus size={18} aria-hidden='true' />
                </Button>
              </PermissionGuard>
            </div>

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
                    Array.from({ length: 4 }).map((_, i) => (
                      <TableRow key={i} aria-busy='true'>
                        <TableCell className='ps-2.5'>
                          <Skeleton className='h-5 w-20 rounded-md' />
                        </TableCell>
                        <TableCell>
                          <Skeleton className='h-5 w-24 rounded' />
                        </TableCell>
                        <TableCell>
                          <Skeleton className='h-4 w-8' />
                        </TableCell>
                        <TableCell>
                          <Skeleton className='h-5 w-14 rounded-md' />
                        </TableCell>
                        <TableCell>
                          <Skeleton className='h-4 w-32' />
                        </TableCell>
                        {hasItemActions && (
                          <TableCell>
                            <Skeleton className='ms-auto h-8 w-8 rounded-md' />
                          </TableCell>
                        )}
                      </TableRow>
                    ))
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
                        {isFiltered
                          ? t('system.dicts.emptyItemsFiltered')
                          : t('system.dicts.emptyItems')}
                      </TableCell>
                    </TableRow>
                  )}
                </TableBody>
              </Table>
            </div>
            <DataTablePagination table={itemsTable} className='mt-auto' />
          </>
        )}

        {createOpen && dictType && (
          <DictItemDialog
            open
            mode='create'
            isPending={createMutation.isPending}
            onClose={() => setCreateOpen(false)}
            onCreate={(body) => createMutation.mutate(body)}
          />
        )}

        {editItem && (
          <DictItemDialog
            key={editItem.id}
            open
            mode='edit'
            initial={editItem}
            isPending={updateMutation.isPending}
            onClose={() => setEditItem(null)}
            onUpdate={(id, body) => updateMutation.mutate({ id, body })}
          />
        )}

        <ConfirmDialog
          open={!!deleteItem}
          onOpenChange={(open) => {
            if (!open && !deleteMutation.isPending) setDeleteItem(null)
          }}
          title={t('system.common.delete')}
          desc={t('system.dicts.confirmDeleteItem', {
            label: deleteItem?.label ?? '',
          })}
          cancelBtnText={t('system.common.cancel')}
          confirmText={t('system.common.delete')}
          destructive
          isLoading={deleteMutation.isPending}
          handleConfirm={() => {
            if (deleteItem) {
              deleteMutation.mutate({
                id: deleteItem.id,
                itemTypeId: deleteItem.type_id,
              })
            }
          }}
        />
      </Main>
    </>
  )
}
