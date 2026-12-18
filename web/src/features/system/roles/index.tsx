import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  type ColumnDef,
  type ColumnFiltersState,
  type VisibilityState,
  flexRender,
  getCoreRowModel,
  getFacetedRowModel,
  getFacetedUniqueValues,
  getFilteredRowModel,
  getPaginationRowModel,
  useReactTable,
} from '@tanstack/react-table'
import { KeyRound, MoreHorizontal, Pencil, Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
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
import { PermissionGuard } from '@/components/permission-guard'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { Search } from '@/components/search'
import { ThemeSwitch } from '@/components/theme-switch'
import { systemApi, type RoleItem } from '../api'
import {
  AssignRolePermissionsDialog,
  CreateRoleDialog,
  EditRoleDialog,
} from './components/role-dialogs'

export function SystemRolesPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [globalFilter, setGlobalFilter] = useState('')
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>([])
  const [columnVisibility, setColumnVisibility] = useState<VisibilityState>({})
  const [createOpen, setCreateOpen] = useState(false)
  const [editRole, setEditRole] = useState<RoleItem | null>(null)
  const [deleteRole, setDeleteRole] = useState<RoleItem | null>(null)
  const [assignRole, setAssignRole] = useState<RoleItem | null>(null)
  const [selectedPermIds, setSelectedPermIds] = useState<string[]>([])

  const { data: roles = [], isLoading } = useQuery({
    queryKey: ['system-roles'],
    queryFn: () => systemApi.listRoles(),
  })

  const { data: permTree = [] } = useQuery({
    queryKey: ['system-permissions-tree'],
    queryFn: () => systemApi.listPermissionTree(),
  })

  const createMutation = useMutation({
    mutationFn: systemApi.createRole,
    onSuccess: () => {
      toast.success(t('system.roles.created'))
      setCreateOpen(false)
      void queryClient.invalidateQueries({ queryKey: ['system-roles'] })
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const updateMutation = useMutation({
    mutationFn: ({
      id,
      body,
    }: {
      id: string
      body: { name: string; description: string; status: string }
    }) => systemApi.updateRole(id, body),
    onSuccess: () => {
      toast.success(t('system.roles.updated'))
      setEditRole(null)
      void queryClient.invalidateQueries({ queryKey: ['system-roles'] })
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const deleteMutation = useMutation({
    mutationFn: systemApi.deleteRole,
    onSuccess: () => {
      toast.success(t('system.roles.deleted'))
      setDeleteRole(null)
      void queryClient.invalidateQueries({ queryKey: ['system-roles'] })
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const assignMutation = useMutation({
    mutationFn: ({ id, permIds }: { id: string; permIds: string[] }) =>
      systemApi.setRolePermissions(id, permIds),
    onSuccess: () => {
      toast.success(t('system.roles.permissionsUpdated'))
      setAssignRole(null)
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const openAssignPermissions = async (role: RoleItem) => {
    setAssignRole(role)
    try {
      const ids = await systemApi.getRolePermissions(role.id)
      setSelectedPermIds(ids)
    } catch (err) {
      toast.error(
        err instanceof Error ? err.message : 'Failed to load permissions'
      )
    }
  }

  const columns: ColumnDef<RoleItem>[] = [
    {
      accessorKey: 'code',
      meta: { label: t('system.roles.code') },
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title={t('system.roles.code')} />
      ),
      cell: ({ row }) => (
        <span className='font-mono text-xs'>{row.original.code}</span>
      ),
    },
    {
      accessorKey: 'name',
      meta: { label: t('system.roles.name') },
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title={t('system.roles.name')} />
      ),
      cell: ({ row }) => (
        <span className='font-medium'>
          {row.original.name}{' '}
          {row.original.is_system && (
            <Badge variant='outline' className='ml-1'>
              {t('system.roles.systemBadge')}
            </Badge>
          )}
        </span>
      ),
    },
    {
      accessorKey: 'description',
      meta: { label: t('system.roles.roleDescription') },
      header: ({ column }) => (
        <DataTableColumnHeader
          column={column}
          title={t('system.roles.roleDescription')}
        />
      ),
      cell: ({ row }) => (
        <span className='text-muted-foreground'>
          {row.original.description}
        </span>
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
      cell: ({ row }) => (
        <Badge
          variant={row.original.status === 'active' ? 'default' : 'secondary'}
        >
          {t(`system.common.${row.original.status}`)}
        </Badge>
      ),
    },
    {
      id: 'actions',
      cell: ({ row }) => {
        const r = row.original
        return (
          <div className='flex justify-end'>
            <DropdownMenu modal={false}>
              <DropdownMenuTrigger asChild>
                <Button variant='ghost' className='h-8 w-8 p-0'>
                  <MoreHorizontal className='h-4 w-4' />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align='end' className='w-[180px]'>
                <PermissionGuard code='role:assign'>
                  <DropdownMenuItem
                    onClick={() => void openAssignPermissions(r)}
                  >
                    <KeyRound className='mr-2 h-4 w-4' />
                    {t('system.roles.assignPermissions')}
                  </DropdownMenuItem>
                </PermissionGuard>
                <PermissionGuard code='role:update'>
                  <DropdownMenuItem onClick={() => setEditRole(r)}>
                    <Pencil className='mr-2 h-4 w-4' />
                    {t('system.common.edit')}
                  </DropdownMenuItem>
                </PermissionGuard>
                {!r.is_system && (
                  <PermissionGuard code='role:delete'>
                    <DropdownMenuSeparator />
                    <DropdownMenuItem
                      className='text-destructive focus:text-destructive'
                      onClick={() => setDeleteRole(r)}
                    >
                      <Trash2 className='mr-2 h-4 w-4' />
                      {t('system.common.delete')}
                    </DropdownMenuItem>
                  </PermissionGuard>
                )}
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
        )
      },
    },
  ]

  const table = useReactTable({
    data: roles,
    columns,
    state: { globalFilter, columnFilters, columnVisibility },
    onGlobalFilterChange: setGlobalFilter,
    onColumnFiltersChange: setColumnFilters,
    onColumnVisibilityChange: setColumnVisibility,
    getCoreRowModel: getCoreRowModel(),
    getFilteredRowModel: getFilteredRowModel(),
    getPaginationRowModel: getPaginationRowModel(),
    getFacetedRowModel: getFacetedRowModel(),
    getFacetedUniqueValues: getFacetedUniqueValues(),
  })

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
              {t('system.roles.title')}
            </h2>
            <p className='text-muted-foreground'>
              {t('system.roles.description')}
            </p>
          </div>
          <PermissionGuard code='role:create'>
            <Button onClick={() => setCreateOpen(true)} className='space-x-1'>
              <span>{t('system.roles.newRole')}</span>
              <Plus size={18} />
            </Button>
          </PermissionGuard>
        </div>

        <div className='flex flex-1 flex-col gap-4'>
          <DataTableToolbar
            table={table}
            searchPlaceholder={t('system.roles.searchPlaceholder')}
            filters={[
              {
                columnId: 'status',
                title: t('system.common.status'),
                options: [
                  { label: t('system.common.active'), value: 'active' },
                  { label: t('system.common.disabled'), value: 'disabled' },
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
                {isLoading ? (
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
                      {t('system.roles.empty')}
                    </TableCell>
                  </TableRow>
                )}
              </TableBody>
            </Table>
          </div>

          <DataTablePagination table={table} className='mt-auto' />
        </div>

        <CreateRoleDialog
          open={createOpen}
          onOpenChange={setCreateOpen}
          isPending={createMutation.isPending}
          onSubmit={(body) => createMutation.mutate(body)}
        />

        <EditRoleDialog
          key={editRole?.id ?? 'edit-none'}
          role={editRole}
          onClose={() => setEditRole(null)}
          isPending={updateMutation.isPending}
          onSubmit={(id, body) => updateMutation.mutate({ id, body })}
        />

        <AssignRolePermissionsDialog
          role={assignRole}
          permTree={permTree}
          selectedPermIds={selectedPermIds}
          onChangeSelected={setSelectedPermIds}
          onClose={() => setAssignRole(null)}
          isPending={assignMutation.isPending}
          onSave={(id, permIds) => assignMutation.mutate({ id, permIds })}
        />

        <ConfirmDialog
          open={!!deleteRole}
          onOpenChange={(open) => !open && setDeleteRole(null)}
          title={t('system.common.delete')}
          desc={t('system.roles.confirmDelete', {
            name: deleteRole?.name ?? '',
          })}
          destructive
          isLoading={deleteMutation.isPending}
          handleConfirm={() => {
            if (deleteRole) {
              deleteMutation.mutate(deleteRole.id)
            }
          }}
        />
      </Main>
    </>
  )
}
