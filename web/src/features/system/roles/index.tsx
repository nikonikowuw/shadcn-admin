import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { KeyRound, Pencil, Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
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
import { systemApi, type RoleItem } from '../api'
import {
  AssignRolePermissionsDialog,
  CreateRoleDialog,
  EditRoleDialog,
} from './components/role-dialogs'

export function SystemRolesPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [createOpen, setCreateOpen] = useState(false)
  const [editRole, setEditRole] = useState<RoleItem | null>(null)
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
      toast.success('Role created')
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
      toast.success('Role updated')
      setEditRole(null)
      void queryClient.invalidateQueries({ queryKey: ['system-roles'] })
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const deleteMutation = useMutation({
    mutationFn: systemApi.deleteRole,
    onSuccess: () => {
      toast.success('Role deleted')
      void queryClient.invalidateQueries({ queryKey: ['system-roles'] })
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const assignMutation = useMutation({
    mutationFn: ({ id, permIds }: { id: string; permIds: string[] }) =>
      systemApi.setRolePermissions(id, permIds),
    onSuccess: () => {
      toast.success('Permissions updated')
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

  return (
    <>
      <Header fixed />
      <Main>
        <div className='mb-4 flex flex-wrap items-center justify-between gap-2'>
          <div>
            <h2 className='text-2xl font-bold tracking-tight'>
              {t('system.roles.title')}
            </h2>
            <p className='text-muted-foreground'>
              {t('system.roles.description')}
            </p>
          </div>
          <PermissionGuard code='role:create'>
            <Button onClick={() => setCreateOpen(true)}>
              <Plus className='mr-2 h-4 w-4' /> {t('system.roles.newRole')}
            </Button>
          </PermissionGuard>
        </div>

        <div className='rounded-md border'>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Code</TableHead>
                <TableHead>Name</TableHead>
                <TableHead>Description</TableHead>
                <TableHead>Status</TableHead>
                <TableHead className='text-right'>Actions</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {isLoading ? (
                <TableRow>
                  <TableCell colSpan={5} className='text-center'>
                    Loading...
                  </TableCell>
                </TableRow>
              ) : (
                roles.map((r) => (
                  <TableRow key={r.id}>
                    <TableCell className='font-mono text-xs'>
                      {r.code}
                    </TableCell>
                    <TableCell className='font-medium'>
                      {r.name}{' '}
                      {r.is_system && (
                        <Badge variant='outline' className='ml-1'>
                          system
                        </Badge>
                      )}
                    </TableCell>
                    <TableCell className='text-muted-foreground'>
                      {r.description}
                    </TableCell>
                    <TableCell>
                      <Badge
                        variant={
                          r.status === 'active' ? 'default' : 'secondary'
                        }
                      >
                        {r.status}
                      </Badge>
                    </TableCell>
                    <TableCell className='text-right'>
                      <div className='flex justify-end gap-1'>
                        <PermissionGuard code='role:assign'>
                          <Button
                            variant='ghost'
                            size='sm'
                            onClick={() => void openAssignPermissions(r)}
                            title='Assign Permissions'
                          >
                            <KeyRound className='h-4 w-4' />
                          </Button>
                        </PermissionGuard>
                        <PermissionGuard code='role:update'>
                          <Button
                            variant='ghost'
                            size='sm'
                            onClick={() => setEditRole(r)}
                            title='Edit'
                          >
                            <Pencil className='h-4 w-4' />
                          </Button>
                        </PermissionGuard>
                        {!r.is_system && (
                          <PermissionGuard code='role:delete'>
                            <Button
                              variant='ghost'
                              size='sm'
                              onClick={() => {
                                if (window.confirm(`Delete role ${r.name}?`)) {
                                  deleteMutation.mutate(r.id)
                                }
                              }}
                              title='Delete'
                            >
                              <Trash2 className='h-4 w-4 text-destructive' />
                            </Button>
                          </PermissionGuard>
                        )}
                      </div>
                    </TableCell>
                  </TableRow>
                ))
              )}
            </TableBody>
          </Table>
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
      </Main>
    </>
  )
}
