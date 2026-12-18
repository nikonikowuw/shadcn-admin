import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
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
import { systemApi, type PermissionNode } from '../api'
import { PermissionFormDialog } from './components/permission-dialog'
import { PermissionTreeRows } from './components/permission-tree-table'

export function SystemPermissionsPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [expanded, setExpanded] = useState<Record<string, boolean>>({})
  const [dialogOpen, setDialogOpen] = useState(false)
  const [editing, setEditing] = useState<PermissionNode | null>(null)
  const [parentId, setParentId] = useState<string | null>(null)

  const { data: tree = [], isLoading } = useQuery({
    queryKey: ['system-permissions-tree'],
    queryFn: () => systemApi.listPermissionTree(),
  })

  const createMutation = useMutation({
    mutationFn: systemApi.createPermission,
    onSuccess: () => {
      toast.success('Permission created')
      setDialogOpen(false)
      void queryClient.invalidateQueries({
        queryKey: ['system-permissions-tree'],
      })
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const updateMutation = useMutation({
    mutationFn: ({
      id,
      body,
    }: {
      id: string
      body: Parameters<typeof systemApi.updatePermission>[1]
    }) => systemApi.updatePermission(id, body),
    onSuccess: () => {
      toast.success('Permission updated')
      setDialogOpen(false)
      void queryClient.invalidateQueries({
        queryKey: ['system-permissions-tree'],
      })
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const deleteMutation = useMutation({
    mutationFn: systemApi.deletePermission,
    onSuccess: () => {
      toast.success('Permission deleted')
      void queryClient.invalidateQueries({
        queryKey: ['system-permissions-tree'],
      })
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const openCreate = (parent: PermissionNode | null) => {
    setEditing(null)
    setParentId(parent ? parent.id : null)
    setDialogOpen(true)
  }

  const openEdit = (node: PermissionNode) => {
    setEditing(node)
    setParentId(node.parent_id)
    setDialogOpen(true)
  }

  return (
    <>
      <Header fixed />
      <Main>
        <div className='mb-4 flex flex-wrap items-center justify-between gap-2'>
          <div>
            <h2 className='text-2xl font-bold tracking-tight'>
              {t('system.permissions.title')}
            </h2>
            <p className='text-muted-foreground'>
              {t('system.permissions.description')}
            </p>
          </div>
          <PermissionGuard code='permission:create'>
            <Button onClick={() => openCreate(null)}>
              <Plus className='mr-2 h-4 w-4' />{' '}
              {t('system.permissions.newRoot')}
            </Button>
          </PermissionGuard>
        </div>

        <div className='rounded-md border'>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Name</TableHead>
                <TableHead>Code</TableHead>
                <TableHead>Type</TableHead>
                <TableHead>Path</TableHead>
                <TableHead>Sort</TableHead>
                <TableHead>Status</TableHead>
                <TableHead className='text-right'>Actions</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {isLoading ? (
                <TableRow>
                  <TableCell colSpan={7} className='text-center'>
                    Loading...
                  </TableCell>
                </TableRow>
              ) : tree.length === 0 ? (
                <TableRow>
                  <TableCell colSpan={7} className='text-center'>
                    No permissions found.
                  </TableCell>
                </TableRow>
              ) : (
                <PermissionTreeRows
                  nodes={tree}
                  expanded={expanded}
                  onToggleExpand={(id) =>
                    setExpanded((prev) => ({
                      ...prev,
                      [id]: !(prev[id] ?? true),
                    }))
                  }
                  onAddChild={(node) => openCreate(node)}
                  onEdit={openEdit}
                  onDelete={(node) => {
                    if (window.confirm(`Delete permission "${node.name}"?`)) {
                      deleteMutation.mutate(node.id)
                    }
                  }}
                />
              )}
            </TableBody>
          </Table>
        </div>

        <PermissionFormDialog
          key={`${editing?.id ?? 'new'}-${parentId ?? 'root'}-${dialogOpen}`}
          open={dialogOpen}
          onOpenChange={setDialogOpen}
          editing={editing}
          parentId={parentId}
          isPending={createMutation.isPending || updateMutation.isPending}
          onCreate={(body) => createMutation.mutate(body)}
          onUpdate={(id, body) => updateMutation.mutate({ id, body })}
        />
      </Main>
    </>
  )
}
