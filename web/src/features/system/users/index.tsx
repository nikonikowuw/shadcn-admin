import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Pencil, Plus, Shield, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { PermissionGuard } from '@/components/permission-guard'
import { systemApi, type UserItem } from '../api'
import {
  AssignUserRolesDialog,
  CreateUserDialog,
  EditUserDialog,
} from './components/user-dialogs'

export function SystemUsersPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [createOpen, setCreateOpen] = useState(false)
  const [editUser, setEditUser] = useState<UserItem | null>(null)
  const [assignUser, setAssignUser] = useState<UserItem | null>(null)
  const [selectedRoleIds, setSelectedRoleIds] = useState<string[]>([])

  const { data, isLoading } = useQuery({
    queryKey: ['system-users', search, page],
    queryFn: () => systemApi.listUsers({ search, page, limit: 20 }),
  })

  const { data: roles = [] } = useQuery({
    queryKey: ['system-roles'],
    queryFn: () => systemApi.listRoles(),
  })

  const createMutation = useMutation({
    mutationFn: systemApi.createUser,
    onSuccess: () => {
      toast.success('User created')
      setCreateOpen(false)
      void queryClient.invalidateQueries({ queryKey: ['system-users'] })
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const updateMutation = useMutation({
    mutationFn: ({
      id,
      body,
    }: {
      id: string
      body: { display_name: string; status: string }
    }) => systemApi.updateUser(id, body),
    onSuccess: () => {
      toast.success('User updated')
      setEditUser(null)
      void queryClient.invalidateQueries({ queryKey: ['system-users'] })
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const deleteMutation = useMutation({
    mutationFn: systemApi.deleteUser,
    onSuccess: () => {
      toast.success('User deleted')
      void queryClient.invalidateQueries({ queryKey: ['system-users'] })
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const assignRolesMutation = useMutation({
    mutationFn: ({ id, roleIds }: { id: string; roleIds: string[] }) =>
      systemApi.setUserRoles(id, roleIds),
    onSuccess: () => {
      toast.success('Roles assigned')
      setAssignUser(null)
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const openAssignRoles = async (user: UserItem) => {
    setAssignUser(user)
    try {
      const ids = await systemApi.getUserRoles(user.id)
      setSelectedRoleIds(ids)
    } catch (err) {
      toast.error(
        err instanceof Error ? err.message : 'Failed to load user roles'
      )
    }
  }

  return (
    <>
      <Header fixed />
      <Main>
        <div className='mb-4 flex flex-wrap items-center justify-between gap-2'>
          <div>
            <h2 className='text-2xl font-bold tracking-tight'>
              {t('system.users.title')}
            </h2>
            <p className='text-muted-foreground'>
              {t('system.users.description')}
            </p>
          </div>
          <PermissionGuard code='user:create'>
            <Button onClick={() => setCreateOpen(true)}>
              <Plus className='mr-2 h-4 w-4' /> {t('system.users.newUser')}
            </Button>
          </PermissionGuard>
        </div>

        <div className='mb-4 flex items-center gap-2'>
          <Input
            placeholder='Search by email or name...'
            value={search}
            onChange={(e) => {
              setSearch(e.target.value)
              setPage(1)
            }}
            className='max-w-xs'
          />
        </div>

        <div className='rounded-md border'>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Email</TableHead>
                <TableHead>Display Name</TableHead>
                <TableHead>Status</TableHead>
                <TableHead className='text-right'>Actions</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {isLoading ? (
                <TableRow>
                  <TableCell colSpan={4} className='text-center'>
                    Loading...
                  </TableCell>
                </TableRow>
              ) : (data?.items ?? []).length === 0 ? (
                <TableRow>
                  <TableCell colSpan={4} className='text-center'>
                    No users found.
                  </TableCell>
                </TableRow>
              ) : (
                data?.items.map((u) => (
                  <TableRow key={u.id}>
                    <TableCell className='font-medium'>{u.email}</TableCell>
                    <TableCell>{u.display_name}</TableCell>
                    <TableCell>
                      <Badge
                        variant={
                          u.status === 'active' ? 'default' : 'secondary'
                        }
                      >
                        {u.status}
                      </Badge>
                    </TableCell>
                    <TableCell className='text-right'>
                      <div className='flex justify-end gap-1'>
                        <PermissionGuard code='user:assign'>
                          <Button
                            variant='ghost'
                            size='sm'
                            onClick={() => void openAssignRoles(u)}
                            title='Assign Roles'
                          >
                            <Shield className='h-4 w-4' />
                          </Button>
                        </PermissionGuard>
                        <PermissionGuard code='user:update'>
                          <Button
                            variant='ghost'
                            size='sm'
                            onClick={() => setEditUser(u)}
                            title='Edit'
                          >
                            <Pencil className='h-4 w-4' />
                          </Button>
                        </PermissionGuard>
                        <PermissionGuard code='user:delete'>
                          <Button
                            variant='ghost'
                            size='sm'
                            onClick={() => {
                              if (window.confirm(`Delete user ${u.email}?`)) {
                                deleteMutation.mutate(u.id)
                              }
                            }}
                            title='Delete'
                          >
                            <Trash2 className='h-4 w-4 text-destructive' />
                          </Button>
                        </PermissionGuard>
                      </div>
                    </TableCell>
                  </TableRow>
                ))
              )}
            </TableBody>
          </Table>
        </div>

        <CreateUserDialog
          open={createOpen}
          onOpenChange={setCreateOpen}
          isPending={createMutation.isPending}
          onSubmit={(body) => createMutation.mutate(body)}
        />

        <EditUserDialog
          key={editUser?.id ?? 'edit-none'}
          user={editUser}
          onClose={() => setEditUser(null)}
          isPending={updateMutation.isPending}
          onSubmit={(id, body) => updateMutation.mutate({ id, body })}
        />

        <AssignUserRolesDialog
          user={assignUser}
          roles={roles}
          selectedRoleIds={selectedRoleIds}
          onChangeSelected={setSelectedRoleIds}
          onClose={() => setAssignUser(null)}
          isPending={assignRolesMutation.isPending}
          onSave={(id, roleIds) => assignRolesMutation.mutate({ id, roleIds })}
        />
      </Main>
    </>
  )
}
