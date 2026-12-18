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

interface ConfigDialogProps {
  open: boolean
  mode: 'create' | 'edit'
  initial?: SysConfigItem | null
  existingGroups?: string[]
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
  existingGroups = [],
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
    if (isSensitiveConfigKey(nextKey) && isPublic) {
      setIsPublic(false)
    }
  }

  const handleTypeChange = (next: ConfigValueType) => {
    setValueType(next)
    setError(null)
    if (next === 'boolean' && value !== 'true' && value !== 'false') {
      setValue('false')
    } else if (next === 'json' && !value.trim()) {
      setValue('{}')
    }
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
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className='sm:max-w-lg'>
        <form onSubmit={handleSubmit}>
          <DialogHeader>
            <DialogTitle>
              {isEdit
                ? t('system.configs.editTitle')
                : t('system.configs.createTitle')}
            </DialogTitle>
          </DialogHeader>

          <div className='grid gap-4 py-4'>
            <div className='grid gap-2'>
              <Label htmlFor='cfg-key'>{t('system.configs.key')}</Label>
              <Input
                id='cfg-key'
                value={key}
                onChange={(e) => handleKeyChange(e.target.value)}
                placeholder={t('system.configs.keyPlaceholder')}
                disabled={isEdit}
                maxLength={100}
                className='font-mono'
              />
            </div>

            <div className='grid grid-cols-2 gap-3'>
              <div className='grid gap-2'>
                <Label htmlFor='cfg-type'>{t('system.configs.type')}</Label>
                <Select
                  value={valueType}
                  onValueChange={(v) => handleTypeChange(v as ConfigValueType)}
                  disabled={isSystem}
                >
                  <SelectTrigger id='cfg-type'>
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
              <div className='grid gap-2'>
                <Label htmlFor='cfg-group'>{t('system.configs.group')}</Label>
                <Input
                  id='cfg-group'
                  list='cfg-group-options'
                  value={groupName}
                  onChange={(e) => setGroupName(e.target.value)}
                  placeholder={t('system.configs.groupPlaceholder')}
                  maxLength={64}
                />
                {existingGroups.length > 0 && (
                  <datalist id='cfg-group-options'>
                    {existingGroups.map((g) => (
                      <option key={g} value={g} />
                    ))}
                  </datalist>
                )}
              </div>
            </div>

            {isSystem && (
              <p className='text-xs text-muted-foreground'>
                {t('system.configs.systemTypeLocked')}
              </p>
            )}

            <div className='grid gap-2'>
              <Label htmlFor='cfg-value'>{t('system.configs.value')}</Label>
              {valueType === 'boolean' ? (
                <div className='flex items-center gap-3 rounded-md border px-3 py-2'>
                  <Switch
                    id='cfg-value'
                    checked={value === 'true'}
                    onCheckedChange={(checked) =>
                      setValue(checked ? 'true' : 'false')
                    }
                  />
                  <span className='text-sm'>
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
                    onChange={(e) => setValue(e.target.value)}
                    rows={4}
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
                  onChange={(e) => setValue(e.target.value)}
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
                maxLength={255}
              />
            </div>

            <div className='space-y-1.5'>
              <label className='flex items-center justify-between gap-3 rounded-md border px-3 py-2 text-sm'>
                <span>{t('system.configs.isPublicLabel')}</span>
                <Switch
                  checked={isSensitive ? false : isPublic}
                  disabled={isSensitive}
                  onCheckedChange={setIsPublic}
                />
              </label>
              {isSensitive && (
                <p className='text-xs text-amber-600 dark:text-amber-400'>
                  {t('system.configs.sensitivePublicBlocked')}
                </p>
              )}
            </div>

            {error && <p className='text-xs text-destructive'>{error}</p>}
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
