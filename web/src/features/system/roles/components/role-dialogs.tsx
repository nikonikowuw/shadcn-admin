import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import type { PermissionNode, RoleItem } from '../../api'

function collectNodeIds(node: PermissionNode): string[] {
  return [node.id, ...node.children.flatMap(collectNodeIds)]
}

function PermissionTreeCheckboxes({
  nodes,
  selectedIds,
  onToggle,
  depth = 0,
}: {
  nodes: PermissionNode[]
  selectedIds: string[]
  onToggle: (ids: string[], checked: boolean) => void
  depth?: number
}) {
  return (
    <div className='space-y-1'>
      {nodes.map((node) => {
        const checked = selectedIds.includes(node.id)
        return (
          <div key={node.id}>
            <label
              className='flex cursor-pointer items-center gap-2 rounded px-2 py-1 hover:bg-muted/50'
              style={{ paddingLeft: `${depth * 20 + 8}px` }}
            >
              <Checkbox
                checked={checked}
                onCheckedChange={(val) =>
                  onToggle(collectNodeIds(node), Boolean(val))
                }
              />
              <span className='text-sm font-medium'>{node.name}</span>
              <span className='text-xs text-muted-foreground'>
                ({node.code})
              </span>
            </label>
            {node.children.length > 0 && (
              <PermissionTreeCheckboxes
                nodes={node.children}
                selectedIds={selectedIds}
                onToggle={onToggle}
                depth={depth + 1}
              />
            )}
          </div>
        )
      })}
    </div>
  )
}

export function CreateRoleDialog({
  open,
  onOpenChange,
  isPending,
  onSubmit,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  isPending: boolean
  onSubmit: (body: { code: string; name: string; description: string }) => void
}) {
  const { t } = useTranslation()
  const [code, setCode] = useState('')
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('system.roles.createTitle')}</DialogTitle>
        </DialogHeader>
        <div className='grid gap-4 py-2'>
          <div className='grid gap-2'>
            <Label>{t('system.roles.code')}</Label>
            <Input value={code} onChange={(e) => setCode(e.target.value)} />
          </div>
          <div className='grid gap-2'>
            <Label>{t('system.roles.name')}</Label>
            <Input value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <div className='grid gap-2'>
            <Label>{t('system.roles.roleDescription')}</Label>
            <Input
              value={description}
              onChange={(e) => setDescription(e.target.value)}
            />
          </div>
        </div>
        <DialogFooter>
          <Button variant='outline' onClick={() => onOpenChange(false)}>
            {t('system.common.cancel')}
          </Button>
          <Button
            disabled={isPending}
            onClick={() => onSubmit({ code, name, description })}
          >
            {t('system.common.create')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

export function EditRoleDialog({
  role,
  onClose,
  isPending,
  onSubmit,
}: {
  role: RoleItem | null
  onClose: () => void
  isPending: boolean
  onSubmit: (
    id: string,
    body: { name: string; description: string; status: string }
  ) => void
}) {
  const { t } = useTranslation()
  const [name, setName] = useState(role?.name ?? '')
  const [description, setDescription] = useState(role?.description ?? '')
  const [status, setStatus] = useState<'active' | 'disabled'>(
    role?.status ?? 'active'
  )

  return (
    <Dialog open={!!role} onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('system.roles.editTitle')}</DialogTitle>
        </DialogHeader>
        <div className='grid gap-4 py-2'>
          <div className='grid gap-2'>
            <Label>{t('system.roles.name')}</Label>
            <Input value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <div className='grid gap-2'>
            <Label>{t('system.roles.roleDescription')}</Label>
            <Input
              value={description}
              onChange={(e) => setDescription(e.target.value)}
            />
          </div>
          <div className='grid gap-2'>
            <Label>{t('system.common.status')}</Label>
            <select
              className='flex h-9 w-full rounded-md border border-input bg-transparent px-3 py-1 text-sm'
              value={status}
              onChange={(e) =>
                setStatus(e.target.value as 'active' | 'disabled')
              }
            >
              <option value='active'>{t('system.common.active')}</option>
              <option value='disabled'>{t('system.common.disabled')}</option>
            </select>
          </div>
        </div>
        <DialogFooter>
          <Button variant='outline' onClick={onClose}>
            {t('system.common.cancel')}
          </Button>
          <Button
            disabled={isPending}
            onClick={() =>
              role && onSubmit(role.id, { name, description, status })
            }
          >
            {t('system.common.save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

export function AssignRolePermissionsDialog({
  role,
  permTree,
  selectedPermIds,
  onChangeSelected,
  onClose,
  isPending,
  onSave,
}: {
  role: RoleItem | null
  permTree: PermissionNode[]
  selectedPermIds: string[]
  onChangeSelected: (ids: string[]) => void
  onClose: () => void
  isPending: boolean
  onSave: (roleId: string, permIds: string[]) => void
}) {
  const { t } = useTranslation()

  const handleToggle = (ids: string[], checked: boolean) => {
    if (checked) {
      onChangeSelected(Array.from(new Set([...selectedPermIds, ...ids])))
    } else {
      onChangeSelected(selectedPermIds.filter((id) => !ids.includes(id)))
    }
  }

  return (
    <Dialog open={!!role} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className='max-w-lg'>
        <DialogHeader>
          <DialogTitle>
            {t('system.roles.assignPermissions')} — {role?.name}
          </DialogTitle>
        </DialogHeader>
        <div className='max-h-96 overflow-y-auto rounded-md border p-2'>
          <PermissionTreeCheckboxes
            nodes={permTree}
            selectedIds={selectedPermIds}
            onToggle={handleToggle}
          />
        </div>
        <DialogFooter>
          <Button variant='outline' onClick={onClose}>
            {t('system.common.cancel')}
          </Button>
          <Button
            disabled={isPending}
            onClick={() => role && onSave(role.id, selectedPermIds)}
          >
            {t('system.roles.savePermissions')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
