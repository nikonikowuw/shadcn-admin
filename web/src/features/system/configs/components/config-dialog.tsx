import { useState } from 'react'
import { Eye, EyeOff, Loader2, ShieldAlert } from 'lucide-react'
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

type FieldKey = 'key' | 'value'
type FieldErrors = Partial<Record<FieldKey, string>>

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
  const [showSecretValue, setShowSecretValue] = useState(false)
  const [touched, setTouched] = useState<Partial<Record<FieldKey, boolean>>>({})
  const [errors, setErrors] = useState<FieldErrors>({})

  const effectiveKey = (isEdit ? (initial?.key ?? '') : key).trim()
  const isSensitive = isSensitiveConfigKey(effectiveKey)

  const validateKey = (rawKey: string): string | undefined => {
    if (isEdit) return undefined
    const trimmed = rawKey.trim()
    if (!trimmed) return t('system.configs.validation.keyRequired')
    if (!KEY_PATTERN.test(trimmed)) {
      return t('system.configs.validation.keyInvalid')
    }
    return undefined
  }

  const validateValue = (
    rawVal: string,
    type: ConfigValueType,
    targetKey: string
  ): string | undefined => {
    if (type === 'number') {
      const trimmedVal = rawVal.trim()
      const parsedNum = Number(trimmedVal)
      if (
        !trimmedVal ||
        !STRICT_NUMBER_PATTERN.test(trimmedVal) ||
        !Number.isFinite(parsedNum)
      ) {
        return t('system.configs.validation.numberInvalid')
      }
      if (
        targetKey.toLowerCase() === 'security.password_min_length' &&
        (!Number.isInteger(parsedNum) || parsedNum < 8 || parsedNum > 72)
      ) {
        return t('system.configs.validation.passwordMinLengthRange')
      }
    } else if (type === 'json') {
      try {
        JSON.parse(rawVal.trim())
      } catch {
        return t('system.configs.validation.jsonInvalid')
      }
    }
    return undefined
  }

  const handleKeyChange = (nextKey: string) => {
    setKey(nextKey)
    if (isSensitiveConfigKey(nextKey) && isPublic) {
      setIsPublic(false)
    }
    if (touched.key) {
      setErrors((prev) => ({ ...prev, key: validateKey(nextKey) }))
    }
    if (touched.value) {
      setErrors((prev) => ({
        ...prev,
        value: validateValue(value, valueType, nextKey.trim()),
      }))
    }
  }

  const handleKeyBlur = () => {
    if (!key.trim()) return
    setTouched((prev) => ({ ...prev, key: true }))
    setErrors((prev) => ({ ...prev, key: validateKey(key) }))
  }

  const handleTypeChange = (next: ConfigValueType) => {
    const prev = valueType
    setValueType(next)
    let nextValue = value
    if (next === 'boolean' && value !== 'true' && value !== 'false') {
      nextValue = 'false'
      setValue(nextValue)
    } else if (next === 'json' && !value.trim()) {
      nextValue = '{}'
      setValue(nextValue)
    } else if (prev === 'boolean' && next !== 'boolean') {
      nextValue = ''
      setValue(nextValue)
    } else if (prev === 'json' && next !== 'json' && value.trim() === '{}') {
      nextValue = ''
      setValue(nextValue)
    }
    setErrors((prevErr) => ({
      ...prevErr,
      value: touched.value
        ? validateValue(nextValue, next, effectiveKey)
        : undefined,
    }))
  }

  const handleValueChange = (nextValue: string) => {
    setValue(nextValue)
    if (touched.value) {
      setErrors((prev) => ({
        ...prev,
        value: validateValue(nextValue, valueType, effectiveKey),
      }))
    }
  }

  const handleValueBlur = () => {
    if (!value.trim()) return
    setTouched((prev) => ({ ...prev, value: true }))
    setErrors((prev) => ({
      ...prev,
      value: validateValue(value, valueType, effectiveKey),
    }))
  }

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()

    const keyError = validateKey(key)
    const valueError = validateValue(value, valueType, effectiveKey)
    setTouched({ key: true, value: true })
    setErrors({ key: keyError, value: valueError })
    if (keyError || valueError) return

    let normalizedValue = value
    if (valueType === 'boolean') {
      normalizedValue = value === 'true' ? 'true' : 'false'
    } else if (valueType === 'number' || valueType === 'json') {
      normalizedValue = value.trim()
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
      onCreate({ key: key.trim(), ...common })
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
          noValidate
          onSubmit={handleSubmit}
          className='flex-1 space-y-4 overflow-y-auto px-4 py-4'
        >
          <div className='grid gap-2'>
            <Label htmlFor='cfg-key'>{t('system.configs.key')}</Label>
            <Input
              id='cfg-key'
              value={key}
              onChange={(e) => handleKeyChange(e.target.value)}
              onBlur={handleKeyBlur}
              placeholder={t('system.configs.keyPlaceholder')}
              disabled={isEdit}
              maxLength={100}
              autoFocus={!isEdit}
              aria-invalid={Boolean(errors.key)}
              aria-describedby={errors.key ? 'cfg-key-error' : undefined}
              className='font-mono'
            />
            {errors.key && (
              <p
                id='cfg-key-error'
                role='alert'
                className='text-xs text-destructive'
              >
                {errors.key}
              </p>
            )}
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
                  onBlur={handleValueBlur}
                  rows={5}
                  maxLength={MAX_VALUE_LENGTH}
                  aria-invalid={Boolean(errors.value)}
                  aria-describedby={
                    errors.value ? 'cfg-value-error' : 'cfg-value-hint'
                  }
                  className='font-mono text-xs'
                />
                <p
                  id='cfg-value-hint'
                  className='text-xs text-muted-foreground'
                >
                  {t('system.configs.jsonHint')}
                </p>
              </>
            ) : (
              <div className='relative'>
                <Input
                  id='cfg-value'
                  type={
                    isSensitive && valueType === 'string' && !showSecretValue
                      ? 'password'
                      : 'text'
                  }
                  autoComplete={isSensitive ? 'new-password' : undefined}
                  inputMode={valueType === 'number' ? 'decimal' : undefined}
                  maxLength={MAX_VALUE_LENGTH}
                  value={value}
                  aria-invalid={Boolean(errors.value)}
                  aria-describedby={
                    errors.value ? 'cfg-value-error' : undefined
                  }
                  className={
                    isSensitive && valueType === 'string' ? 'pe-10' : undefined
                  }
                  onChange={(e) => handleValueChange(e.target.value)}
                  onBlur={handleValueBlur}
                />
                {isSensitive && valueType === 'string' && (
                  <Button
                    type='button'
                    variant='ghost'
                    size='icon'
                    aria-label={
                      showSecretValue
                        ? t('system.configs.hideValue')
                        : t('system.configs.showValue')
                    }
                    className='absolute end-1 top-1/2 h-7 w-7 -translate-y-1/2'
                    onClick={() => setShowSecretValue((prev) => !prev)}
                  >
                    {showSecretValue ? (
                      <EyeOff className='h-4 w-4' aria-hidden='true' />
                    ) : (
                      <Eye className='h-4 w-4' aria-hidden='true' />
                    )}
                  </Button>
                )}
              </div>
            )}
            {errors.value && (
              <p
                id='cfg-value-error'
                role='alert'
                className='text-xs text-destructive'
              >
                {errors.value}
              </p>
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
                <ShieldAlert
                  className='h-3.5 w-3.5 shrink-0'
                  aria-hidden='true'
                />
                <span>{t('system.configs.sensitivePublicBlocked')}</span>
              </p>
            )}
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
          <Button
            type='submit'
            form='sysconfig-form'
            disabled={isPending}
            onMouseDown={(e) => e.preventDefault()}
          >
            {isPending && (
              <Loader2
                className='me-1.5 h-4 w-4 animate-spin'
                aria-hidden='true'
              />
            )}
            {isEdit ? t('system.common.save') : t('system.common.create')}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}
