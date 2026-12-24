import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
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
  BookText,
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
import { sysconfigApi, type DictTypeItem } from '../sysconfig-api'
import { DictTypeDialog } from './components/dict-dialogs'
import {
  STATUS_FILTER_VALUES,
  dictStatusBadgeClass,
  dictStatusDotClass,
  matchesDictStatusFilter,
} from './table-utils'

export function SystemDictsPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const canRead = usePermission('dict:read')
  const canUpdate = usePermission('dict:update')
  const canDelete = usePermission('dict:delete')

  const [globalFilter, setGlobalFilter] = useState('')
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>([])
  const [sorting, setSorting] = useState<SortingState>([])
  const [columnVisibility, setColumnVisibility] = useState<VisibilityState>({})
  const [createOpen, setCreateOpen] = useState(false)
  const [editType, setEditType] = useState<DictTypeItem | null>(null)
  const [deleteType, setDeleteType] = useState<DictTypeItem | null>(null)

  const typesQuery = useQuery({
    queryKey: ['system-dict-types'],
    queryFn: () => sysconfigApi.listDictTypes(),
    enabled: canRead,
  })

  const hasTypeActions = canUpdate || canDelete
  const typeColumns: ColumnDef<DictTypeItem>[] = [
    {
      accessorKey: 'name',
      enableSorting: true,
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
      enableSorting: true,
      meta: { label: t('system.dicts.code') },
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title={t('system.dicts.code')} />
      ),
      cell: ({ row }) => (
        <code className='rounded bg-muted px-1.5 py-0.5 font-mono text-xs'>
          {row.original.code}
        </code>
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
        <span
          className='block max-w-[260px] truncate text-xs text-muted-foreground'
          title={row.original.description || undefined}
        >
          {row.original.description || '-'}
        </span>
      ),
    },
    {
      accessorKey: 'item_count',
      enableSorting: true,
      meta: { label: t('system.dicts.itemCountColumn') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.dicts.itemCountColumn')}
        />
      ),
      cell: ({ row }) => (
        <Link
          to='/system/dicts/$typeId'
          params={{ typeId: row.original.id }}
          aria-label={`${t('system.dicts.manageItems')}: ${row.original.name}`}
          className='inline-flex items-center gap-1 rounded-md border bg-muted/40 px-2 py-0.5 text-xs font-medium whitespace-nowrap tabular-nums transition-colors hover:border-border hover:bg-accent hover:text-accent-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none'
        >
          <span>{row.original.item_count}</span>
          <ChevronRight
            aria-hidden='true'
            className='size-3.5 text-muted-foreground'
          />
        </Link>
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
    ...(hasTypeActions
      ? [
          {
            id: 'actions',
            cell: ({ row }) => {
              const dictType = row.original
              const canDeleteRow = canDelete && !dictType.is_system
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
                        <DropdownMenuItem onClick={() => setEditType(dictType)}>
                          <Pencil aria-hidden='true' className='me-2 h-4 w-4' />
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
          } satisfies ColumnDef<DictTypeItem>,
        ]
      : []),
  ]

  // eslint-disable-next-line react-hooks/incompatible-library -- TanStack Table's table instance is intentionally excluded from compiler memoization.
  const typesTable = useReactTable({
    data: typesQuery.data ?? [],
    columns: typeColumns,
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
        row.original.name.toLowerCase().includes(query) ||
        row.original.code.toLowerCase().includes(query)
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
    mutationFn: sysconfigApi.createDictType,
    onSuccess: (created) => {
      toast.success(t('system.dicts.typeCreated'))
      setCreateOpen(false)
      void queryClient.invalidateQueries({ queryKey: ['system-dict-types'] })
      void navigate({
        to: '/system/dicts/$typeId',
        params: { typeId: created.id },
      })
    },
  })

  const updateMutation = useMutation({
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

  const deleteMutation = useMutation({
    mutationFn: sysconfigApi.deleteDictType,
    onSuccess: (_data, id) => {
      toast.success(t('system.dicts.typeDeleted'))
      setDeleteType(null)
      queryClient.removeQueries({ queryKey: ['system-dict-items', id] })
      void queryClient.invalidateQueries({ queryKey: ['system-dict-types'] })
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
            <Button onClick={() => setCreateOpen(true)} className='gap-1'>
              <span>{t('system.dicts.newType')}</span>
              <Plus size={18} aria-hidden='true' />
            </Button>
          </PermissionGuard>
        </div>

        <div className='flex flex-1 flex-col gap-4'>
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
                  Array.from({ length: 5 }).map((_, i) => (
                    <TableRow key={i} aria-busy='true'>
                      <TableCell className='ps-2.5'>
                        <Skeleton className='h-4 w-28' />
                      </TableCell>
                      <TableCell>
                        <Skeleton className='h-5 w-32 rounded' />
                      </TableCell>
                      <TableCell>
                        <Skeleton className='h-4 w-44' />
                      </TableCell>
                      <TableCell>
                        <Skeleton className='h-5 w-12 rounded-md' />
                      </TableCell>
                      <TableCell>
                        <Skeleton className='h-5 w-14 rounded-md' />
                      </TableCell>
                      {hasTypeActions && (
                        <TableCell>
                          <Skeleton className='ms-auto h-8 w-8 rounded-md' />
                        </TableCell>
                      )}
                    </TableRow>
                  ))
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
                  typesTable.getRowModel().rows.map((row) => (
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
                      colSpan={typeColumns.length}
                      className='h-36 text-center'
                    >
                      <div className='flex flex-col items-center justify-center gap-2 text-muted-foreground'>
                        <BookText
                          aria-hidden='true'
                          className='size-8 opacity-40'
                        />
                        <p className='text-sm'>
                          {isFiltered
                            ? t('system.dicts.emptyTypesFiltered')
                            : t('system.dicts.emptyTypes')}
                        </p>
                        {!isFiltered && (
                          <PermissionGuard code='dict:create'>
                            <Button
                              size='sm'
                              variant='outline'
                              onClick={() => setCreateOpen(true)}
                            >
                              <Plus
                                aria-hidden='true'
                                className='me-1 h-4 w-4'
                              />
                              {t('system.dicts.newType')}
                            </Button>
                          </PermissionGuard>
                        )}
                      </div>
                    </TableCell>
                  </TableRow>
                )}
              </TableBody>
            </Table>
          </div>
          <DataTablePagination table={typesTable} className='mt-auto' />
        </div>

        {createOpen && (
          <DictTypeDialog
            open
            mode='create'
            isPending={createMutation.isPending}
            onClose={() => setCreateOpen(false)}
            onCreate={(body) => createMutation.mutate(body)}
          />
        )}

        {editType && (
          <DictTypeDialog
            key={editType.id}
            open
            mode='edit'
            initial={editType}
            isPending={updateMutation.isPending}
            onClose={() => setEditType(null)}
            onUpdate={(id, body) => updateMutation.mutate({ id, body })}
          />
        )}

        <ConfirmDialog
          open={!!deleteType}
          onOpenChange={(open) => {
            if (!open && !deleteMutation.isPending) setDeleteType(null)
          }}
          title={t('system.common.delete')}
          desc={t('system.dicts.confirmDeleteType', {
            name: deleteType?.name ?? '',
          })}
          cancelBtnText={t('system.common.cancel')}
          confirmText={t('system.common.delete')}
          destructive
          isLoading={deleteMutation.isPending}
          handleConfirm={() => {
            if (deleteType) deleteMutation.mutate(deleteType.id)
          }}
        />
      </Main>
    </>
  )
}
