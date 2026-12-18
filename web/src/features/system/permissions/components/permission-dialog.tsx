import { useState } from 'react'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import type { PermissionNode } from '../../api'

export function PermissionFormDialog({
  open,
  onOpenChange,
  editing,
  parentId,
  isPending,
  onCreate,
  onUpdate,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing: PermissionNode | null
  parentId: string | null
  isPending: boolean
  onCreate: (body: {
    parent_id?: string | null
    code: string
    name: string
    type: 'menu' | 'button' | 'api'
    path?: string
    icon?: string
    sort_order?: number
    status?: string
  }) => void
  onUpdate: (
    id: string,
    body: {
      parent_id?: string | null
      name: string
      type: 'menu' | 'button' | 'api'
      path?: string
      icon?: string
      sort_order?: number
      status: string
    }
  ) => void
}) {
  const [code, setCode] = useState(editing?.code ?? '')
  const [name, setName] = useState(editing?.name ?? '')
  const [type, setType] = useState<'menu' | 'button' | 'api'>(
    editing?.type ?? (parentId ? 'button' : 'menu')
  )
  const [path, setPath] = useState(editing?.path ?? '')
  const [icon, setIcon] = useState(editing?.icon ?? '')
  const [sortOrder, setSortOrder] = useState(editing?.sort_order ?? 0)
  const [status, setStatus] = useState<'active' | 'disabled'>(
    editing?.status ?? 'active'
  )

  const handleSave = () => {
    if (editing) {
      onUpdate(editing.id, {
        parent_id: parentId,
        name,
        type,
        path,
        icon,
        sort_order: sortOrder,
        status,
      })
    } else {
      onCreate({
        parent_id: parentId,
        code,
        name,
        type,
        path,
        icon,
        sort_order: sortOrder,
        status,
      })
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            {editing ? `Edit ${editing.name}` : 'Create Permission'}
          </DialogTitle>
        </DialogHeader>
        <div className='grid gap-3 py-2'>
          {!editing && (
            <div className='grid gap-1.5'>
              <Label>Code</Label>
              <Input
                value={code}
                onChange={(e) => setCode(e.target.value)}
                placeholder='e.g. user:export'
              />
            </div>
          )}
          <div className='grid gap-1.5'>
            <Label>Name</Label>
            <Input value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <div className='grid grid-cols-2 gap-3'>
            <div className='grid gap-1.5'>
              <Label>Type</Label>
              <select
                className='flex h-9 w-full rounded-md border border-input bg-transparent px-3 py-1 text-sm'
                value={type}
                onChange={(e) =>
                  setType(e.target.value as 'menu' | 'button' | 'api')
                }
              >
                <option value='menu'>menu</option>
                <option value='button'>button</option>
                <option value='api'>api</option>
              </select>
            </div>
            <div className='grid gap-1.5'>
              <Label>Sort Order</Label>
              <Input
                type='number'
                value={sortOrder}
                onChange={(e) => setSortOrder(Number(e.target.value))}
              />
            </div>
          </div>
          <div className='grid gap-1.5'>
            <Label>Path (for menu)</Label>
            <Input
              value={path}
              onChange={(e) => setPath(e.target.value)}
              placeholder='/system/users'
            />
          </div>
          <div className='grid grid-cols-2 gap-3'>
            <div className='grid gap-1.5'>
              <Label>Icon</Label>
              <Input
                value={icon}
                onChange={(e) => setIcon(e.target.value)}
                placeholder='Users'
              />
            </div>
            <div className='grid gap-1.5'>
              <Label>Status</Label>
              <select
                className='flex h-9 w-full rounded-md border border-input bg-transparent px-3 py-1 text-sm'
                value={status}
                onChange={(e) =>
                  setStatus(e.target.value as 'active' | 'disabled')
                }
              >
                <option value='active'>active</option>
                <option value='disabled'>disabled</option>
              </select>
            </div>
          </div>
        </div>
        <DialogFooter>
          <Button variant='outline' onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button disabled={isPending} onClick={handleSave}>
            Save
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
