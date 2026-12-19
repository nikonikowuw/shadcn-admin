import { useState } from 'react'
import { Loader2, ShieldAlert } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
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
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import {
  type ConfigValueType,
  STRICT_NUMBER_PATTERN,
  type SysConfigItem,
  isSensitiveConfigKey,
} from '../../sysconfig-api'

const KEY_PATTERN = /^[a-zA-Z0-9][a-zA-Z0-9._-]{1,99}$/
const MAX_VALUE_LENGTH = 4096
const SWITCH_SIZE_CLASS =
  'h-6 w-11 border-0 p-0.5 [&_[data-slot=switch-thumb]]:size-5 [&_[data-slot=switch-thumb][data-state=checked]]:translate-x-5 rtl:[&_[data-slot=switch-thumb][data-state=checked]]:-translate-x-5'

interface ConfigDialogProps {
  open: boolean
  mode: 'create' | 'edit'
  initial?: SysConfigItem | null
  isPending: boolean
  onClose: () => void
  onCreate: (body: {
    key: string
    value: string
    value_type: ConfigValueType
    group_name: string
    description: string
    is_public: boolean
  }) => void
  onUpdate: (
    id: string,
    body: {
      value: string
      value_type: ConfigValueType
      group_name: string
      description: string
      is_public: boolean
    }
  ) => void
}

export function ConfigDialog({
  open,
  mode,
  initial,
  isPending,
  onClose,
  onCreate,
  onUpdate,
}: ConfigDialogProps) {
  const { t } = useTranslation()
  const isEdit = mode === 'edit' && !!initial
  const isSystem = isEdit && !!initial?.is_system

  const [key, setKey] = useState(initial?.key ?? '')
  const [valueType, setValueType] = useState<ConfigValueType>(
    initial?.value_type ?? 'string'
  )
  const [value, setValue] = useState(initial?.value ?? '')
  const [groupName, setGroupName] = useState(initial?.group_name ?? 'general')
  const [description, setDescription] = useState(initial?.description ?? '')
  const [isPublic, setIsPublic] = useState(initial?.is_public ?? false)
  const [error, setError] = useState<string | null>(null)

  const isSensitive = isSensitiveConfigKey(isEdit ? (initial?.key ?? '') : key)

  const handleKeyChange = (nextKey: string) => {
    setKey(nextKey)
    setError(null)
    if (isSensitiveConfigKey(nextKey) && isPublic) {
      setIsPublic(false)
    }
  }

  const handleTypeChange = (next: ConfigValueType) => {
    const prev = valueType
    setValueType(next)
    setError(null)
    if (next === 'boolean' && value !== 'true' && value !== 'false') {
      setValue('false')
    } else if (next === 'json' && !value.trim()) {
      setValue('{}')
    } else if (prev === 'boolean' && next !== 'boolean') {
      setValue('')
    } else if (prev === 'json' && next !== 'json' && value.trim() === '{}') {
      setValue('')
    }
  }

  const handleValueChange = (nextValue: string) => {
    setValue(nextValue)
    if (error) setError(null)
  }

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    setError(null)

    const trimmedKey = key.trim()
    if (!isEdit) {
      if (!trimmedKey) {
        setError(t('system.configs.validation.keyRequired'))
        return
      }
      if (!KEY_PATTERN.test(trimmedKey)) {
        setError(t('system.configs.validation.keyInvalid'))
        return
      }
    }

    let normalizedValue = value
    if (valueType === 'boolean') {
      normalizedValue = value === 'true' ? 'true' : 'false'
    } else if (valueType === 'number') {
      const trimmedVal = value.trim()
      const parsedNum = Number(trimmedVal)
      if (
        !trimmedVal ||
        !STRICT_NUMBER_PATTERN.test(trimmedVal) ||
        !Number.isFinite(parsedNum)
      ) {
        setError(t('system.configs.validation.numberInvalid'))
        return
      }
      const effectiveKey = isEdit ? (initial?.key ?? '') : trimmedKey
      if (
        effectiveKey.toLowerCase() === 'security.password_min_length' &&
        (!Number.isInteger(parsedNum) || parsedNum < 8 || parsedNum > 72)
      ) {
        setError(t('system.configs.validation.passwordMinLengthRange'))
        return
      }
      normalizedValue = trimmedVal
    } else if (valueType === 'json') {
      try {
        JSON.parse(value.trim())
        normalizedValue = value.trim()
      } catch {
        setError(t('system.configs.validation.jsonInvalid'))
        return
      }
    }

    const common = {
      value: normalizedValue,
      value_type: valueType,
      group_name: groupName.trim().toLowerCase() || 'general',
      description: description.trim(),
      is_public: isSensitive ? false : isPublic,
    }

    if (isEdit && initial) {
      onUpdate(initial.id, common)
    } else {
      onCreate({ key: trimmedKey, ...common })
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
              ? t('system.configs.editTitle')
              : t('system.configs.createTitle')}
          </SheetTitle>
          <SheetDescription>
            {isEdit
              ? t('system.configs.editDescription')
              : t('system.configs.createDescription')}
          </SheetDescription>
        </SheetHeader>

        <form
          id='sysconfig-form'
          onSubmit={handleSubmit}
          className='flex-1 space-y-4 overflow-y-auto px-4 py-4'
        >
          <div className='grid gap-2'>
            <Label htmlFor='cfg-key'>{t('system.configs.key')}</Label>
            <Input
              id='cfg-key'
              value={key}
              onChange={(e) => handleKeyChange(e.target.value)}
              placeholder={t('system.configs.keyPlaceholder')}
              disabled={isEdit}
              maxLength={100}
              autoFocus={!isEdit}
              className='font-mono'
            />
          </div>

          <div className='grid gap-2'>
            <Label htmlFor='cfg-type'>{t('system.configs.type')}</Label>
            <Select
              value={valueType}
              onValueChange={(v) => handleTypeChange(v as ConfigValueType)}
              disabled={isSystem}
            >
              <SelectTrigger id='cfg-type' className='w-full'>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value='string'>
                  {t('system.configs.types.string')}
                </SelectItem>
                <SelectItem value='number'>
                  {t('system.configs.types.number')}
                </SelectItem>
                <SelectItem value='boolean'>
                  {t('system.configs.types.boolean')}
                </SelectItem>
                <SelectItem value='json'>
                  {t('system.configs.types.json')}
                </SelectItem>
              </SelectContent>
            </Select>
          </div>

          {isSystem && (
            <p className='-mt-2 text-xs text-muted-foreground'>
              {t('system.configs.systemTypeLocked')}
            </p>
          )}

          <div className='grid gap-2'>
            <Label htmlFor='cfg-group'>{t('system.configs.group')}</Label>
            <Input
              id='cfg-group'
              value={groupName}
              onChange={(e) => setGroupName(e.target.value)}
              placeholder={t('system.configs.groupPlaceholder')}
              maxLength={64}
            />
          </div>

          <div className='grid gap-2'>
            <Label htmlFor='cfg-value'>{t('system.configs.value')}</Label>
            {valueType === 'boolean' ? (
              <div className='flex items-center gap-3 pt-0.5'>
                <Switch
                  id='cfg-value'
                  className={SWITCH_SIZE_CLASS}
                  checked={value === 'true'}
                  onCheckedChange={(checked) =>
                    handleValueChange(checked ? 'true' : 'false')
                  }
                />
                <span className='text-sm text-muted-foreground'>
                  {value === 'true'
                    ? t('system.configs.boolTrue')
                    : t('system.configs.boolFalse')}
                </span>
              </div>
            ) : valueType === 'json' ? (
              <>
                <Textarea
                  id='cfg-value'
                  value={value}
                  onChange={(e) => handleValueChange(e.target.value)}
                  rows={5}
                  maxLength={MAX_VALUE_LENGTH}
                  className='font-mono text-xs'
                />
                <p className='text-xs text-muted-foreground'>
                  {t('system.configs.jsonHint')}
                </p>
              </>
            ) : (
              <Input
                id='cfg-value'
                type='text'
                inputMode={valueType === 'number' ? 'decimal' : undefined}
                maxLength={MAX_VALUE_LENGTH}
                value={value}
                onChange={(e) => handleValueChange(e.target.value)}
              />
            )}
          </div>

          <div className='grid gap-2'>
            <Label htmlFor='cfg-desc'>
              {t('system.configs.configDescription')}
            </Label>
            <Input
              id='cfg-desc'
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder={t('system.configs.descriptionPlaceholder')}
              maxLength={255}
            />
          </div>

          <div className='grid gap-2'>
            <Label
              htmlFor='cfg-public'
              className={isSensitive ? 'text-muted-foreground' : undefined}
            >
              {t('system.configs.isPublicLabel')}
            </Label>
            <div className='flex items-center gap-3 pt-0.5'>
              <Switch
                id='cfg-public'
                className={SWITCH_SIZE_CLASS}
                checked={isSensitive ? false : isPublic}
                disabled={isSensitive}
                onCheckedChange={setIsPublic}
              />
              <span className='text-sm text-muted-foreground'>
                {isSensitive || !isPublic
                  ? t('system.configs.internal')
                  : t('system.configs.public')}
              </span>
            </div>
            {isSensitive && (
              <p className='flex items-center gap-1.5 text-xs text-amber-600 dark:text-amber-400'>
                <ShieldAlert className='h-3.5 w-3.5 shrink-0' />
                <span>{t('system.configs.sensitivePublicBlocked')}</span>
              </p>
            )}
          </div>

          {error && (
            <p
              role='alert'
              className='rounded-md border border-destructive/30 bg-destructive/5 px-3 py-2 text-xs text-destructive'
            >
              {error}
            </p>
          )}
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
          <Button type='submit' form='sysconfig-form' disabled={isPending}>
            {isPending && <Loader2 className='me-1.5 h-4 w-4 animate-spin' />}
            {isEdit ? t('system.common.save') : t('system.common.create')}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}
