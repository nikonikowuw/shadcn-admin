import { useState } from 'react'
import { Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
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
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import type { DictColor, DictItem, DictTypeItem } from '../../sysconfig-api'
import {
  DICT_COLOR_BADGE_CLASSES,
  DICT_COLOR_DOT_CLASSES,
  DICT_COLOR_OPTIONS,
} from '../table-utils'

const DICT_CODE_PATTERN = /^[a-zA-Z0-9][a-zA-Z0-9._:-]{1,63}$/
const INTEGER_PATTERN = /^-?\d+$/
const INT32_MIN = -2147483648
const INT32_MAX = 2147483647
const NONE_COLOR = '__none__'

type DictTypeCreateBody = {
  code: string
  name: string
  description: string
  status: 'active' | 'disabled'
}

type DictTypeUpdateBody = {
  name: string
  description: string
  status: 'active' | 'disabled'
}

type DictTypeDialogProps = {
  open: boolean
  isPending: boolean
  onClose: () => void
} & (
  | {
      mode: 'create'
      initial?: undefined
      onCreate: (body: DictTypeCreateBody) => void
    }
  | {
      mode: 'edit'
      initial: DictTypeItem
      onUpdate: (id: string, body: DictTypeUpdateBody) => void
    }
)

type DictTypeField = 'code' | 'name'

export function DictTypeDialog(props: DictTypeDialogProps) {
  const { open, isPending, onClose } = props
  const { t } = useTranslation()
  const isEdit = props.mode === 'edit'
  const initial = isEdit ? props.initial : undefined
  const isSystem = isEdit && !!initial?.is_system

  const [code, setCode] = useState(initial?.code ?? '')
  const [name, setName] = useState(initial?.name ?? '')
  const [description, setDescription] = useState(initial?.description ?? '')
  const [status, setStatus] = useState<'active' | 'disabled'>(
    initial?.status ?? 'active'
  )
  const [errors, setErrors] = useState<Partial<Record<DictTypeField, string>>>(
    {}
  )

  const clearFieldError = (field: DictTypeField) => {
    setErrors((prev) => {
      if (!prev[field]) return prev
      const next = { ...prev }
      delete next[field]
      return next
    })
  }

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    if (isPending) return

    const nextErrors: Partial<Record<DictTypeField, string>> = {}
    const trimmedCode = code.trim()
    const trimmedName = name.trim()

    if (!isEdit) {
      if (!trimmedCode) {
        nextErrors.code = t('system.dicts.validation.codeRequired')
      } else if (!DICT_CODE_PATTERN.test(trimmedCode)) {
        nextErrors.code = t('system.dicts.validation.codeInvalid')
      }
    }
    if (!trimmedName) {
      nextErrors.name = t('system.dicts.validation.nameRequired')
    }

    if (Object.keys(nextErrors).length > 0) {
      setErrors(nextErrors)
      return
    }

    setErrors({})
    if (props.mode === 'edit') {
      props.onUpdate(props.initial.id, {
        name: trimmedName,
        description: description.trim(),
        status,
      })
    } else {
      props.onCreate({
        code: trimmedCode,
        name: trimmedName,
        description: description.trim(),
        status,
      })
    }
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next && !isPending) onClose()
      }}
    >
      <DialogContent className='sm:max-w-md'>
        <form onSubmit={handleSubmit}>
          <DialogHeader>
            <DialogTitle>
              {isEdit
                ? t('system.dicts.editTypeTitle')
                : t('system.dicts.createTypeTitle')}
            </DialogTitle>
            <DialogDescription>
              {isEdit
                ? t('system.dicts.editTypeDescription')
                : t('system.dicts.createTypeDescription')}
            </DialogDescription>
          </DialogHeader>
          <div className='grid gap-4 py-4'>
            <div className='grid gap-2'>
              <Label htmlFor='dict-code'>{t('system.dicts.code')}</Label>
              <Input
                id='dict-code'
                value={code}
                onChange={(e) => {
                  setCode(e.target.value)
                  clearFieldError('code')
                }}
                disabled={isEdit}
                maxLength={64}
                aria-invalid={errors.code ? true : undefined}
                aria-describedby={errors.code ? 'dict-code-error' : undefined}
                className='font-mono'
              />
              {errors.code && (
                <p
                  id='dict-code-error'
                  role='alert'
                  className='text-xs text-destructive'
                >
                  {errors.code}
                </p>
              )}
            </div>
            <div className='grid gap-2'>
              <Label htmlFor='dict-name'>{t('system.dicts.name')}</Label>
              <Input
                id='dict-name'
                value={name}
                onChange={(e) => {
                  setName(e.target.value)
                  clearFieldError('name')
                }}
                maxLength={100}
                aria-invalid={errors.name ? true : undefined}
                aria-describedby={errors.name ? 'dict-name-error' : undefined}
              />
              {errors.name && (
                <p
                  id='dict-name-error'
                  role='alert'
                  className='text-xs text-destructive'
                >
                  {errors.name}
                </p>
              )}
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
          </div>
          <DialogFooter>
            <Button
              type='button'
              variant='outline'
              disabled={isPending}
              onClick={onClose}
            >
              {t('system.common.cancel')}
            </Button>
            <Button type='submit' disabled={isPending}>
              {isPending && (
                <Loader2
                  aria-hidden='true'
                  className='me-1.5 h-4 w-4 animate-spin'
                />
              )}
              {isEdit ? t('system.common.save') : t('system.common.create')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

type DictItemPayload = {
  label: string
  value: string
  color: DictColor
  sort_order: number
  status: 'active' | 'disabled'
  remark: string
}

type DictItemDialogProps = {
  open: boolean
  isPending: boolean
  onClose: () => void
} & (
  | {
      mode: 'create'
      initial?: undefined
      onCreate: (body: DictItemPayload) => void
    }
  | {
      mode: 'edit'
      initial: DictItem
      onUpdate: (id: string, body: DictItemPayload) => void
    }
)

type DictItemField = 'label' | 'value' | 'sortOrder'

export function DictItemDialog(props: DictItemDialogProps) {
  const { open, isPending, onClose } = props
  const { t } = useTranslation()
  const isEdit = props.mode === 'edit'
  const initial = isEdit ? props.initial : undefined
  const isSystem = isEdit && !!initial?.is_system

  const [label, setLabel] = useState(initial?.label ?? '')
  const [value, setValue] = useState(initial?.value ?? '')
  const [color, setColor] = useState<DictColor>(initial?.color ?? '')
  const [sortOrder, setSortOrder] = useState(String(initial?.sort_order ?? 0))
  const [status, setStatus] = useState<'active' | 'disabled'>(
    initial?.status ?? 'active'
  )
  const [remark, setRemark] = useState(initial?.remark ?? '')
  const [errors, setErrors] = useState<Partial<Record<DictItemField, string>>>(
    {}
  )

  const clearFieldError = (field: DictItemField) => {
    setErrors((prev) => {
      if (!prev[field]) return prev
      const next = { ...prev }
      delete next[field]
      return next
    })
  }

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    if (isPending) return

    const nextErrors: Partial<Record<DictItemField, string>> = {}
    const trimmedLabel = label.trim()
    const trimmedValue = value.trim()

    if (!trimmedLabel) {
      nextErrors.label = t('system.dicts.validation.labelRequired')
    }
    if (!trimmedValue) {
      nextErrors.value = t('system.dicts.validation.valueRequired')
    }

    const trimmedSort = sortOrder.trim()
    let parsedSort = 0
    if (trimmedSort !== '') {
      if (!INTEGER_PATTERN.test(trimmedSort)) {
        nextErrors.sortOrder = t('system.dicts.validation.sortOrderInvalid')
      } else {
        const n = Number(trimmedSort)
        if (!Number.isSafeInteger(n) || n < INT32_MIN || n > INT32_MAX) {
          nextErrors.sortOrder = t('system.dicts.validation.sortOrderInvalid')
        } else {
          // Normalize "-0" to 0 so payloads stay canonical.
          parsedSort = n === 0 ? 0 : n
        }
      }
    }

    if (Object.keys(nextErrors).length > 0) {
      setErrors(nextErrors)
      return
    }

    setErrors({})
    const payload: DictItemPayload = {
      label: trimmedLabel,
      value: trimmedValue,
      color,
      sort_order: parsedSort,
      status,
      remark: remark.trim(),
    }
    if (props.mode === 'edit') {
      props.onUpdate(props.initial.id, payload)
    } else {
      props.onCreate(payload)
    }
  }

  return (
    <Sheet
      open={open}
      onOpenChange={(next) => {
        if (!next && !isPending) onClose()
      }}
    >
      <SheetContent className='flex flex-col gap-0 sm:max-w-lg'>
        <SheetHeader className='border-b text-start'>
          <SheetTitle>
            {isEdit
              ? t('system.dicts.editItemTitle')
              : t('system.dicts.createItemTitle')}
          </SheetTitle>
          <SheetDescription>
            {isEdit
              ? t('system.dicts.editItemDescription')
              : t('system.dicts.createItemDescription')}
          </SheetDescription>
        </SheetHeader>
        <form
          id='dict-item-form'
          onSubmit={handleSubmit}
          className='flex-1 space-y-4 overflow-y-auto px-4 py-4'
        >
          <div className='grid gap-2'>
            <Label htmlFor='item-label'>{t('system.dicts.label')}</Label>
            <Input
              id='item-label'
              value={label}
              onChange={(e) => {
                setLabel(e.target.value)
                clearFieldError('label')
              }}
              maxLength={100}
              aria-invalid={errors.label ? true : undefined}
              aria-describedby={errors.label ? 'item-label-error' : undefined}
            />
            {errors.label && (
              <p
                id='item-label-error'
                role='alert'
                className='text-xs text-destructive'
              >
                {errors.label}
              </p>
            )}
          </div>

          <div className='grid gap-2'>
            <Label htmlFor='item-value'>{t('system.dicts.value')}</Label>
            <Input
              id='item-value'
              value={value}
              onChange={(e) => {
                setValue(e.target.value)
                clearFieldError('value')
              }}
              disabled={isSystem}
              maxLength={64}
              aria-invalid={errors.value ? true : undefined}
              aria-describedby={errors.value ? 'item-value-error' : undefined}
              className='font-mono'
            />
            {errors.value && (
              <p
                id='item-value-error'
                role='alert'
                className='text-xs text-destructive'
              >
                {errors.value}
              </p>
            )}
          </div>

          <div className='grid gap-2'>
            <Label htmlFor='item-color'>{t('system.dicts.color')}</Label>
            <Select
              value={color || NONE_COLOR}
              onValueChange={(v) =>
                setColor(v === NONE_COLOR ? '' : (v as DictColor))
              }
            >
              <SelectTrigger id='item-color' className='w-full'>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value={NONE_COLOR}>
                  {t('system.dicts.noColor')}
                </SelectItem>
                {DICT_COLOR_OPTIONS.map((c) => (
                  <SelectItem key={c} value={c}>
                    <span className='flex items-center gap-2'>
                      <span
                        aria-hidden='true'
                        className={cn(
                          'h-2.5 w-2.5 shrink-0 rounded-full',
                          DICT_COLOR_DOT_CLASSES[c]
                        )}
                      />
                      <span>{t(`system.dicts.colors.${c}`)}</span>
                    </span>
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <div
              aria-hidden='true'
              className='flex min-h-9 items-center rounded-md border border-dashed bg-muted/20 px-3'
            >
              {color ? (
                <Badge
                  variant='outline'
                  className={cn(
                    'gap-1.5 whitespace-nowrap',
                    DICT_COLOR_BADGE_CLASSES[color]
                  )}
                >
                  <span
                    className={cn(
                      'h-1.5 w-1.5 shrink-0 rounded-full',
                      DICT_COLOR_DOT_CLASSES[color]
                    )}
                  />
                  {label.trim() || t('system.dicts.label')}
                </Badge>
              ) : (
                <span className='text-sm font-medium text-foreground'>
                  {label.trim() || t('system.dicts.label')}
                </span>
              )}
            </div>
          </div>

          <div className='grid gap-2'>
            <Label htmlFor='item-sort'>{t('system.dicts.sortOrder')}</Label>
            <Input
              id='item-sort'
              type='text'
              inputMode='numeric'
              value={sortOrder}
              onChange={(e) => {
                setSortOrder(e.target.value)
                clearFieldError('sortOrder')
              }}
              aria-invalid={errors.sortOrder ? true : undefined}
              aria-describedby={
                errors.sortOrder ? 'item-sort-error' : undefined
              }
              className='tabular-nums'
            />
            {errors.sortOrder && (
              <p
                id='item-sort-error'
                role='alert'
                className='text-xs text-destructive'
              >
                {errors.sortOrder}
              </p>
            )}
          </div>

          <div className='grid gap-2'>
            <Label htmlFor='item-status'>{t('system.common.status')}</Label>
            <Select
              value={status}
              onValueChange={(v) => setStatus(v as 'active' | 'disabled')}
              disabled={isSystem}
            >
              <SelectTrigger id='item-status' className='w-full'>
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
        </form>
        <SheetFooter className='flex-row justify-end gap-2 border-t'>
          <Button
            type='button'
            variant='outline'
            disabled={isPending}
            onClick={onClose}
          >
            {t('system.common.cancel')}
          </Button>
          <Button type='submit' form='dict-item-form' disabled={isPending}>
            {isPending && (
              <Loader2
                aria-hidden='true'
                className='me-1.5 h-4 w-4 animate-spin'
              />
            )}
            {isEdit ? t('system.common.save') : t('system.common.create')}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}
