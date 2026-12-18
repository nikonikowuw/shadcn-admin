import { useState } from 'react'
import { useTranslation } from 'react-i18next'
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
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import type { DictColor, DictItem, DictTypeItem } from '../../sysconfig-api'

const DICT_CODE_PATTERN = /^[a-zA-Z0-9][a-zA-Z0-9._:-]{1,63}$/
const INTEGER_PATTERN = /^-?\d+$/
const INT32_MIN = -2147483648
const INT32_MAX = 2147483647
const COLOR_OPTIONS: Exclude<DictColor, ''>[] = [
  'slate',
  'blue',
  'emerald',
  'amber',
  'rose',
  'violet',
]
const NONE_COLOR = '__none__'

export function DictTypeDialog({
  open,
  mode,
  initial,
  isPending,
  onClose,
  onCreate,
  onUpdate,
}: {
  open: boolean
  mode: 'create' | 'edit'
  initial?: DictTypeItem | null
  isPending: boolean
  onClose: () => void
  onCreate: (body: {
    code: string
    name: string
    description: string
    status: 'active' | 'disabled'
  }) => void
  onUpdate: (
    id: string,
    body: {
      name: string
      description: string
      status: 'active' | 'disabled'
    }
  ) => void
}) {
  const { t } = useTranslation()
  const isEdit = mode === 'edit' && !!initial
  const isSystem = isEdit && !!initial?.is_system

  const [code, setCode] = useState(initial?.code ?? '')
  const [name, setName] = useState(initial?.name ?? '')
  const [description, setDescription] = useState(initial?.description ?? '')
  const [status, setStatus] = useState<'active' | 'disabled'>(
    initial?.status ?? 'active'
  )
  const [error, setError] = useState<string | null>(null)

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    setError(null)
    if (!isEdit) {
      const trimmedCode = code.trim()
      if (!trimmedCode) {
        setError(t('system.dicts.validation.codeRequired'))
        return
      }
      if (!DICT_CODE_PATTERN.test(trimmedCode)) {
        setError(t('system.dicts.validation.codeInvalid'))
        return
      }
    }
    if (!name.trim()) {
      setError(t('system.dicts.validation.nameRequired'))
      return
    }
    if (isEdit && initial) {
      onUpdate(initial.id, {
        name: name.trim(),
        description: description.trim(),
        status,
      })
    } else {
      onCreate({
        code: code.trim(),
        name: name.trim(),
        description: description.trim(),
        status,
      })
    }
  }

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className='sm:max-w-md'>
        <form onSubmit={handleSubmit}>
          <DialogHeader>
            <DialogTitle>
              {isEdit
                ? t('system.dicts.editTypeTitle')
                : t('system.dicts.createTypeTitle')}
            </DialogTitle>
          </DialogHeader>
          <div className='grid gap-4 py-4'>
            <div className='grid gap-2'>
              <Label htmlFor='dict-code'>{t('system.dicts.code')}</Label>
              <Input
                id='dict-code'
                value={code}
                onChange={(e) => setCode(e.target.value)}
                disabled={isEdit}
                maxLength={64}
                className='font-mono'
              />
            </div>
            <div className='grid gap-2'>
              <Label htmlFor='dict-name'>{t('system.dicts.name')}</Label>
              <Input
                id='dict-name'
                value={name}
                onChange={(e) => setName(e.target.value)}
                maxLength={100}
              />
            </div>
            <div className='grid gap-2'>
              <Label htmlFor='dict-desc'>
                {t('system.dicts.typeDescription')}
              </Label>
              <Input
                id='dict-desc'
                value={description}
                onChange={(e) => setDescription(e.target.value)}
                maxLength={255}
              />
            </div>
            <div className='grid gap-2'>
              <Label htmlFor='dict-status'>{t('system.common.status')}</Label>
              <Select
                value={status}
                onValueChange={(v) => setStatus(v as 'active' | 'disabled')}
                disabled={isSystem}
              >
                <SelectTrigger id='dict-status'>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value='active'>
                    {t('system.common.active')}
                  </SelectItem>
                  <SelectItem value='disabled'>
                    {t('system.common.disabled')}
                  </SelectItem>
                </SelectContent>
              </Select>
              {isSystem && (
                <p className='text-xs text-muted-foreground'>
                  {t('system.dicts.systemTypeLocked')}
                </p>
              )}
            </div>
            {error && (
              <p role='alert' className='text-xs text-destructive'>
                {error}
              </p>
            )}
          </div>
          <DialogFooter>
            <Button type='button' variant='outline' onClick={onClose}>
              {t('system.common.cancel')}
            </Button>
            <Button type='submit' disabled={isPending}>
              {isEdit ? t('system.common.save') : t('system.common.create')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

export function DictItemDialog({
  open,
  mode,
  initial,
  isPending,
  onClose,
  onCreate,
  onUpdate,
}: {
  open: boolean
  mode: 'create' | 'edit'
  initial?: DictItem | null
  isPending: boolean
  onClose: () => void
  onCreate: (body: {
    label: string
    value: string
    color: DictColor
    sort_order: number
    status: 'active' | 'disabled'
    remark: string
  }) => void
  onUpdate: (
    id: string,
    body: {
      label: string
      value: string
      color: DictColor
      sort_order: number
      status: 'active' | 'disabled'
      remark: string
    }
  ) => void
}) {
  const { t } = useTranslation()
  const isEdit = mode === 'edit' && !!initial
  const isSystem = isEdit && !!initial?.is_system

  const [label, setLabel] = useState(initial?.label ?? '')
  const [value, setValue] = useState(initial?.value ?? '')
  const [color, setColor] = useState<DictColor>(initial?.color ?? '')
  const [sortOrder, setSortOrder] = useState(String(initial?.sort_order ?? 0))
  const [status, setStatus] = useState<'active' | 'disabled'>(
    initial?.status ?? 'active'
  )
  const [remark, setRemark] = useState(initial?.remark ?? '')
  const [error, setError] = useState<string | null>(null)

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    setError(null)
    if (!label.trim()) {
      setError(t('system.dicts.validation.labelRequired'))
      return
    }
    if (!value.trim()) {
      setError(t('system.dicts.validation.valueRequired'))
      return
    }
    const trimmedSort = sortOrder.trim()
    let parsedSort = 0
    if (trimmedSort !== '') {
      if (!INTEGER_PATTERN.test(trimmedSort)) {
        setError(t('system.dicts.validation.sortOrderInvalid'))
        return
      }
      const n = Number(trimmedSort)
      if (!Number.isSafeInteger(n) || n < INT32_MIN || n > INT32_MAX) {
        setError(t('system.dicts.validation.sortOrderInvalid'))
        return
      }
      parsedSort = n
    }
    const payload = {
      label: label.trim(),
      value: value.trim(),
      color,
      sort_order: parsedSort,
      status,
      remark: remark.trim(),
    }
    if (isEdit && initial) {
      onUpdate(initial.id, payload)
    } else {
      onCreate(payload)
    }
  }

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className='sm:max-w-md'>
        <form onSubmit={handleSubmit}>
          <DialogHeader>
            <DialogTitle>
              {isEdit
                ? t('system.dicts.editItemTitle')
                : t('system.dicts.createItemTitle')}
            </DialogTitle>
          </DialogHeader>
          <div className='grid gap-4 py-4'>
            <div className='grid grid-cols-2 gap-3'>
              <div className='grid gap-2'>
                <Label htmlFor='item-label'>{t('system.dicts.label')}</Label>
                <Input
                  id='item-label'
                  value={label}
                  onChange={(e) => setLabel(e.target.value)}
                  maxLength={100}
                />
              </div>
              <div className='grid gap-2'>
                <Label htmlFor='item-value'>{t('system.dicts.value')}</Label>
                <Input
                  id='item-value'
                  value={value}
                  onChange={(e) => setValue(e.target.value)}
                  disabled={isSystem}
                  maxLength={64}
                  className='font-mono'
                />
              </div>
            </div>

            <div className='grid grid-cols-3 gap-3'>
              <div className='grid gap-2'>
                <Label htmlFor='item-color'>{t('system.dicts.color')}</Label>
                <Select
                  value={color || NONE_COLOR}
                  onValueChange={(v) =>
                    setColor(v === NONE_COLOR ? '' : (v as DictColor))
                  }
                >
                  <SelectTrigger id='item-color'>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value={NONE_COLOR}>
                      {t('system.dicts.noColor')}
                    </SelectItem>
                    {COLOR_OPTIONS.map((c) => (
                      <SelectItem key={c} value={c}>
                        {t(`system.dicts.colors.${c}`)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <div className='grid gap-2'>
                <Label htmlFor='item-sort'>{t('system.dicts.sortOrder')}</Label>
                <Input
                  id='item-sort'
                  type='text'
                  inputMode='numeric'
                  value={sortOrder}
                  onChange={(e) => setSortOrder(e.target.value)}
                />
              </div>
              <div className='grid gap-2'>
                <Label htmlFor='item-status'>{t('system.common.status')}</Label>
                <Select
                  value={status}
                  onValueChange={(v) => setStatus(v as 'active' | 'disabled')}
                  disabled={isSystem}
                >
                  <SelectTrigger id='item-status'>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value='active'>
                      {t('system.common.active')}
                    </SelectItem>
                    <SelectItem value='disabled'>
                      {t('system.common.disabled')}
                    </SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>

            {isSystem && (
              <p className='text-xs text-muted-foreground'>
                {t('system.dicts.systemItemLocked')}
              </p>
            )}

            <div className='grid gap-2'>
              <Label htmlFor='item-remark'>{t('system.dicts.remark')}</Label>
              <Input
                id='item-remark'
                value={remark}
                onChange={(e) => setRemark(e.target.value)}
                maxLength={255}
              />
            </div>

            {error && (
              <p role='alert' className='text-xs text-destructive'>
                {error}
              </p>
            )}
          </div>
          <DialogFooter>
            <Button type='button' variant='outline' onClick={onClose}>
              {t('system.common.cancel')}
            </Button>
            <Button type='submit' disabled={isPending}>
              {isEdit ? t('system.common.save') : t('system.common.create')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
