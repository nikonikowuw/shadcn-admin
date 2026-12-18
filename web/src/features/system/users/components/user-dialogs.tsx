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
import type { RoleItem, UserItem } from '../../api'

export function CreateUserDialog({
  open,
  onOpenChange,
  isPending,
  onSubmit,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  isPending: boolean
  onSubmit: (body: {
    email: string
    password: string
    display_name: string
  }) => void
}) {
  const { t } = useTranslation()
  const [email, setEmail] = useState('')
  const [name, setName] = useState('')
  const [password, setPassword] = useState('')

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('system.users.createTitle')}</DialogTitle>
        </DialogHeader>
        <div className='grid gap-4 py-2'>
          <div className='grid gap-2'>
            <Label>{t('system.users.email')}</Label>
            <Input
              type='email'
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          </div>
          <div className='grid gap-2'>
            <Label>{t('system.users.displayName')}</Label>
            <Input value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <div className='grid gap-2'>
            <Label>{t('system.users.password')}</Label>
            <Input
              type='password'
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </div>
        </div>
        <DialogFooter>
          <Button variant='outline' onClick={() => onOpenChange(false)}>
            {t('system.common.cancel')}
          </Button>
          <Button
            disabled={isPending}
            onClick={() => onSubmit({ email, password, display_name: name })}
          >
            {t('system.common.create')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

export function EditUserDialog({
  user,
  onClose,
  isPending,
  onSubmit,
}: {
  user: UserItem | null
  onClose: () => void
  isPending: boolean
  onSubmit: (id: string, body: { display_name: string; status: string }) => void
}) {
  const { t } = useTranslation()
  const [name, setName] = useState(user?.display_name ?? '')
  const [status, setStatus] = useState<'active' | 'disabled'>(
    user?.status ?? 'active'
  )

  return (
    <Dialog open={!!user} onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('system.users.editTitle')}</DialogTitle>
        </DialogHeader>
        <div className='grid gap-4 py-2'>
          <div className='grid gap-2'>
            <Label>{t('system.users.displayName')}</Label>
            <Input value={name} onChange={(e) => setName(e.target.value)} />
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
              user && onSubmit(user.id, { display_name: name, status })
            }
          >
            {t('system.common.save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

export function AssignUserRolesDialog({
  user,
  roles,
  selectedRoleIds,
  onChangeSelected,
  onClose,
  isPending,
  onSave,
}: {
  user: UserItem | null
  roles: RoleItem[]
  selectedRoleIds: string[]
  onChangeSelected: (ids: string[]) => void
  onClose: () => void
  isPending: boolean
  onSave: (userId: string, roleIds: string[]) => void
}) {
  const { t } = useTranslation()

  return (
    <Dialog open={!!user} onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            {t('system.users.assignRoles')} — {user?.email}
          </DialogTitle>
        </DialogHeader>
        <div className='grid max-h-72 gap-2 overflow-y-auto py-2'>
          {roles.map((role) => {
            const checked = selectedRoleIds.includes(role.id)
            return (
              <label
                key={role.id}
                className='flex cursor-pointer items-center gap-2 rounded-md border p-2'
              >
                <Checkbox
                  checked={checked}
                  onCheckedChange={(val) =>
                    onChangeSelected(
                      val
                        ? [...selectedRoleIds, role.id]
                        : selectedRoleIds.filter((id) => id !== role.id)
                    )
                  }
                />
                <div>
                  <div className='text-sm font-medium'>{role.name}</div>
                  <div className='text-xs text-muted-foreground'>
                    {role.code}
                  </div>
                </div>
              </label>
            )
          })}
        </div>
        <DialogFooter>
          <Button variant='outline' onClick={onClose}>
            {t('system.common.cancel')}
          </Button>
          <Button
            disabled={isPending}
            onClick={() => user && onSave(user.id, selectedRoleIds)}
          >
            {t('system.users.saveRoles')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
