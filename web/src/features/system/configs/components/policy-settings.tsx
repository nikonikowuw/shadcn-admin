import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { AlertTriangle, Loader2, Plus, Save, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { PUBLIC_CONFIGS_QUERY_KEY } from '@/hooks/use-public-configs'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'
import { usePermission } from '@/components/use-permission'
import {
  type ConfigValueType,
  type SysConfigItem,
  sysconfigApi,
} from '../../sysconfig-api'

interface PolicySettingsProps {
  configs: SysConfigItem[]
  configsLoading?: boolean
  configsError?: boolean
  onRetryConfigs?: () => void
}

interface ConfigPatch {
  key: string
  value: string
  valueType: ConfigValueType
  groupName: string
  description: string
  isPublic: boolean
}

const BYTES_PER_MIB = 1024 * 1024
const MIN_MIB_INPUT = 0.000977
const DOMAIN_LABEL_RE = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/

function normalizeDomain(raw: string): string | null {
  const d = raw.trim().toLowerCase().replace(/^@/, '')
  if (!d || d.length > 253 || /[*@/?#:\s]/.test(d)) return null
  const labels = d.split('.')
  if (labels.length < 2) return null
  if (!labels.every((l) => DOMAIN_LABEL_RE.test(l))) return null
  return d
}

function parseDomainsResult(raw: string | undefined): {
  domains: string[]
  corrupt: boolean
} {
  if (!raw || !raw.trim()) return { domains: [], corrupt: false }
  try {
    const parsed: unknown = JSON.parse(raw)
    if (!Array.isArray(parsed)) return { domains: [], corrupt: true }
    const domains: string[] = []
    let corrupt = false
    for (const item of parsed) {
      if (typeof item !== 'string') {
        corrupt = true
        continue
      }
      const norm = normalizeDomain(item)
      if (!norm) {
        corrupt = true
        continue
      }
      domains.push(norm)
    }
    return { domains, corrupt }
  } catch {
    return { domains: [], corrupt: true }
  }
}

function bytesToMiBText(bytesText: string, fallbackBytes: number): string {
  const n = Number(bytesText)
  const val = Number.isFinite(n) && n >= 1024 ? n : fallbackBytes
  const mib = val / BYTES_PER_MIB
  // Keep 6 decimal places so values down to 1 KiB (0.000977 MiB) round-trip without collapsing to 0.00.
  return Number.isInteger(mib) ? String(mib) : Number(mib.toFixed(6)).toString()
}

function mibTextToBytes(raw: string): number | null {
  const n = Number(raw.trim())
  if (!Number.isFinite(n) || n <= 0) return null
  return Math.round(n * BYTES_PER_MIB)
}

function parseStrictInt(raw: string): number | null {
  const trimmed = raw.trim()
  if (!/^\d+$/.test(trimmed)) return null
  const n = Number.parseInt(trimmed, 10)
  return Number.isSafeInteger(n) ? n : null
}

function buildConfigMap(configs: SysConfigItem[]): Map<string, SysConfigItem> {
  const map = new Map<string, SysConfigItem>()
  for (const item of configs) {
    map.set(item.key.toLowerCase(), item)
  }
  return map
}

function readStr(
  map: Map<string, SysConfigItem>,
  key: string,
  fallback: string
): string {
  return map.get(key.toLowerCase())?.value ?? fallback
}

function readBool(
  map: Map<string, SysConfigItem>,
  key: string,
  fallback = false
): boolean {
  const v = map.get(key.toLowerCase())?.value.trim().toLowerCase()
  if (v === 'true') return true
  if (v === 'false') return false
  return fallback
}

async function applyPatches(
  configMap: Map<string, SysConfigItem>,
  patches: ConfigPatch[]
): Promise<{ saved: boolean }> {
  const items = patches
    .filter((patch) => {
      const existing = configMap.get(patch.key.toLowerCase())
      return !existing || existing.value !== patch.value
    })
    .map((patch) => {
      const existing = configMap.get(patch.key.toLowerCase())
      if (existing) {
        return {
          key: existing.key,
          value: patch.value,
          value_type: existing.value_type,
          group_name: existing.group_name,
          description: existing.description,
          is_public: existing.is_public,
        }
      }
      return {
        key: patch.key,
        value: patch.value,
        value_type: patch.valueType,
        group_name: patch.groupName,
        description: patch.description,
        is_public: patch.isPublic,
      }
    })

  if (items.length === 0) return { saved: false }
  await sysconfigApi.batchUpsertConfigs(items)
  return { saved: true }
}

function usePolicySaveMutation(
  configMap: Map<string, SysConfigItem>,
  onSaved: () => Promise<void>,
  onCommitted?: () => void
) {
  const { t } = useTranslation()
  return useMutation({
    mutationFn: (patches: ConfigPatch[]) => applyPatches(configMap, patches),
    onSuccess: async ({ saved }) => {
      if (!saved) {
        onCommitted?.()
        toast.info(t('system.policies.noChanges'))
        return
      }
      // Wait for refreshed configs before clearing local edits so inputs never flash stale values.
      await onSaved()
      onCommitted?.()
      toast.success(t('system.policies.saved'))
    },
    // Resync from server after failure so UI never drifts from persisted state.
    onError: () => {
      void onSaved()
    },
  })
}

// Track only edited fields so background refetches update untouched fields without dropping local edits
// and saving never writes unseeded defaults for untouched keys.
function useDraftState<T>(baseline: T) {
  const [draft, setDraft] = useState<Partial<T>>({})
  const current: T = { ...baseline, ...draft }
  const update = (patch: Partial<T>) => {
    setDraft((prev) => ({ ...prev, ...patch }))
  }
  const reset = () => setDraft({})
  return { current, draft, update, reset }
}

function FieldError({ id, message }: { id: string; message?: string }) {
  if (!message) return null
  return (
    <p id={id} role='alert' className='text-xs text-destructive'>
      {message}
    </p>
  )
}

export function PolicySettings({
  configs,
  configsLoading = false,
  configsError = false,
  onRetryConfigs,
}: PolicySettingsProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const canUpdate = usePermission('config:update')
  const configMap = buildConfigMap(configs)
  const configsBlocked = configsLoading || configsError

  const invalidate = async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: ['system-configs'] }),
      queryClient.invalidateQueries({ queryKey: PUBLIC_CONFIGS_QUERY_KEY }),
    ])
  }

  return (
    <div className='flex flex-col gap-4'>
      {configsError ? (
        <div
          role='alert'
          className='flex flex-wrap items-center justify-between gap-2 rounded-md border border-destructive/30 bg-destructive/5 px-4 py-3 text-sm text-destructive'
        >
          <span>{t('system.policies.loadError')}</span>
          {onRetryConfigs && (
            <Button size='sm' variant='outline' onClick={onRetryConfigs}>
              {t('system.configs.retry')}
            </Button>
          )}
        </div>
      ) : configsLoading ? (
        <div
          aria-busy='true'
          aria-label={t('system.policies.loadingNotice')}
          className='flex items-center justify-between gap-4 rounded-md border bg-muted/30 px-4 py-3'
        >
          <div className='space-y-2'>
            <Skeleton className='h-4 w-48' />
            <Skeleton className='h-3 w-72 max-w-full' />
          </div>
          <Skeleton className='h-9 w-28 shrink-0' />
        </div>
      ) : null}

      <SecurityPolicyCard
        configMap={configMap}
        canUpdate={canUpdate && !configsBlocked}
        onSaved={invalidate}
        title={t('system.policies.security.title')}
        description={t('system.policies.security.description')}
      />
      <StorageTaskPolicyCard
        configMap={configMap}
        canUpdate={canUpdate && !configsBlocked}
        onSaved={invalidate}
      />
      <RetentionPolicyCard
        configMap={configMap}
        canUpdate={canUpdate && !configsBlocked}
        onSaved={invalidate}
      />
    </div>
  )
}

function SettingRow({
  htmlFor,
  label,
  description,
  unit,
  error,
  children,
}: {
  htmlFor: string
  label: string
  description: string
  unit?: string
  error?: { id: string; message?: string }
  children: React.ReactNode
}) {
  return (
    <div className='flex flex-col gap-3 py-4 first:pt-0 last:pb-0 sm:flex-row sm:items-start sm:justify-between sm:gap-6'>
      <div className='min-w-0 flex-1 space-y-1'>
        <Label htmlFor={htmlFor} className='text-sm font-medium'>
          {label}
        </Label>
        <p className='text-sm leading-relaxed text-muted-foreground'>
          {description}
        </p>
      </div>
      <div className='flex shrink-0 flex-col gap-1.5 sm:w-52'>
        <div className='flex items-center gap-2'>
          {children}
          {unit ? (
            <span className='shrink-0 text-sm text-muted-foreground'>
              {unit}
            </span>
          ) : null}
        </div>
        {error ? <FieldError id={error.id} message={error.message} /> : null}
      </div>
    </div>
  )
}

interface CardSharedProps {
  configMap: Map<string, SysConfigItem>
  canUpdate: boolean
  onSaved: () => Promise<void>
}

type SecurityField =
  | 'minLen'
  | 'maxAttempts'
  | 'lockBase'
  | 'lockMax'
  | 'refreshHours'
type SecurityErrors = Partial<Record<SecurityField, string>>

function SecurityPolicyCard({
  configMap,
  canUpdate,
  onSaved,
  title,
  description,
}: CardSharedProps & { title: string; description: string }) {
  const { t } = useTranslation()

  const parsedDomainsResult = parseDomainsResult(
    readStr(configMap, 'security.allowed_email_domains', '[]')
  )
  const baseline = {
    minLen: readStr(configMap, 'security.password_min_length', '8'),
    reqUpper: readBool(configMap, 'security.password_require_uppercase', false),
    reqLower: readBool(configMap, 'security.password_require_lowercase', false),
    reqDigit: readBool(configMap, 'security.password_require_digit', false),
    reqSymbol: readBool(configMap, 'security.password_require_symbol', false),
    maxAttempts: readStr(configMap, 'security.login_max_attempts', '5'),
    lockBase: readStr(configMap, 'security.login_lock_base_seconds', '30'),
    lockMax: readStr(configMap, 'security.login_lock_max_seconds', '900'),
    refreshHours: readStr(configMap, 'auth.refresh_token_ttl_hours', '168'),
    domains: parsedDomainsResult.domains,
  }
  const { current, draft, update, reset } = useDraftState(baseline)
  const {
    minLen,
    reqUpper,
    reqLower,
    reqDigit,
    reqSymbol,
    maxAttempts,
    lockBase,
    lockMax,
    refreshHours,
    domains,
  } = current
  const [domainInput, setDomainInput] = useState('')
  const [domainError, setDomainError] = useState<string | null>(null)
  const [touched, setTouched] = useState<
    Partial<Record<SecurityField, boolean>>
  >({})
  const [errors, setErrors] = useState<SecurityErrors>({})

  const validateAll = (vals: typeof baseline): SecurityErrors => {
    const next: SecurityErrors = {}
    const parsedMinLen = parseStrictInt(vals.minLen)
    if (parsedMinLen === null || parsedMinLen < 8 || parsedMinLen > 72) {
      next.minLen = t('system.configs.validation.passwordMinLengthRange')
    }
    const parsedAttempts = parseStrictInt(vals.maxAttempts)
    if (parsedAttempts === null || parsedAttempts < 3 || parsedAttempts > 20) {
      next.maxAttempts = t('system.policies.validation.loginMaxAttemptsRange')
    }
    const parsedBase = parseStrictInt(vals.lockBase)
    if (parsedBase === null || parsedBase < 10 || parsedBase > 600) {
      next.lockBase = t('system.policies.validation.loginLockBaseRange')
    }
    const parsedMax = parseStrictInt(vals.lockMax)
    if (parsedMax === null || parsedMax < 10 || parsedMax > 86400) {
      next.lockMax = t('system.policies.validation.loginLockMaxRange')
    } else if (parsedBase !== null && parsedMax < parsedBase) {
      next.lockMax = t('system.policies.validation.loginLockOrder')
    }
    const parsedRefresh = parseStrictInt(vals.refreshHours)
    if (parsedRefresh === null || parsedRefresh < 1 || parsedRefresh > 720) {
      next.refreshHours = t('system.policies.validation.refreshTTLRange')
    }
    return next
  }

  const updateField = (field: SecurityField, value: string) => {
    const nextVals = { ...current, [field]: value }
    update({ [field]: value })
    if (
      touched[field] ||
      ((field === 'lockBase' || field === 'lockMax') &&
        (touched.lockBase || touched.lockMax))
    ) {
      const nextErrs = validateAll(nextVals)
      setErrors((prev) => ({
        ...prev,
        [field]: touched[field] ? nextErrs[field] : prev[field],
        ...(field === 'lockBase' || field === 'lockMax'
          ? { lockMax: touched.lockMax ? nextErrs.lockMax : prev.lockMax }
          : {}),
      }))
    }
  }

  const handleBlur = (field: SecurityField) => {
    if (!current[field].trim()) return
    setTouched((prev) => ({ ...prev, [field]: true }))
    const nextErrs = validateAll(current)
    setErrors((prev) => ({
      ...prev,
      [field]: nextErrs[field],
      ...(field === 'lockBase' && touched.lockMax
        ? { lockMax: nextErrs.lockMax }
        : {}),
    }))
  }

  const saveMutation = usePolicySaveMutation(configMap, onSaved, () => {
    reset()
    setTouched({})
    setErrors({})
  })

  function addDomain() {
    const normalized = normalizeDomain(domainInput)
    if (!normalized) {
      setDomainError(t('system.policies.validation.domainInvalid'))
      return
    }
    if (domains.includes(normalized)) {
      setDomainError(t('system.policies.security.domainDuplicate'))
      return
    }
    setDomainError(null)
    update({ domains: [...domains, normalized].sort() })
    setDomainInput('')
  }

  function handleSave(e: React.FormEvent) {
    e.preventDefault()
    const nextErrs = validateAll(current)
    setTouched({
      minLen: true,
      maxAttempts: true,
      lockBase: true,
      lockMax: true,
      refreshHours: true,
    })
    setErrors(nextErrs)
    if (Object.values(nextErrs).some(Boolean)) return

    const parsedMinLen = parseStrictInt(minLen)!
    const parsedAttempts = parseStrictInt(maxAttempts)!
    const parsedBase = parseStrictInt(lockBase)!
    const parsedMax = parseStrictInt(lockMax)!
    const parsedRefresh = parseStrictInt(refreshHours)!

    const candidates: Array<[keyof typeof baseline, ConfigPatch]> = [
      [
        'minLen',
        {
          key: 'security.password_min_length',
          value: String(parsedMinLen),
          valueType: 'number',
          groupName: 'security',
          description: 'Minimum password length policy',
          isPublic: true,
        },
      ],
      [
        'reqUpper',
        {
          key: 'security.password_require_uppercase',
          value: String(reqUpper),
          valueType: 'boolean',
          groupName: 'security',
          description: 'Require at least one uppercase letter in passwords',
          isPublic: true,
        },
      ],
      [
        'reqLower',
        {
          key: 'security.password_require_lowercase',
          value: String(reqLower),
          valueType: 'boolean',
          groupName: 'security',
          description: 'Require at least one lowercase letter in passwords',
          isPublic: true,
        },
      ],
      [
        'reqDigit',
        {
          key: 'security.password_require_digit',
          value: String(reqDigit),
          valueType: 'boolean',
          groupName: 'security',
          description: 'Require at least one digit in passwords',
          isPublic: true,
        },
      ],
      [
        'reqSymbol',
        {
          key: 'security.password_require_symbol',
          value: String(reqSymbol),
          valueType: 'boolean',
          groupName: 'security',
          description: 'Require at least one symbol character in passwords',
          isPublic: true,
        },
      ],
      [
        'maxAttempts',
        {
          key: 'security.login_max_attempts',
          value: String(parsedAttempts),
          valueType: 'number',
          groupName: 'security',
          description: 'Consecutive failed login attempts before lockout',
          isPublic: false,
        },
      ],
      [
        'lockBase',
        {
          key: 'security.login_lock_base_seconds',
          value: String(parsedBase),
          valueType: 'number',
          groupName: 'security',
          description:
            'Initial login lockout duration in seconds (exponential backoff)',
          isPublic: false,
        },
      ],
      [
        'lockMax',
        {
          key: 'security.login_lock_max_seconds',
          value: String(parsedMax),
          valueType: 'number',
          groupName: 'security',
          description: 'Maximum login lockout duration in seconds',
          isPublic: false,
        },
      ],
      [
        'domains',
        {
          key: 'security.allowed_email_domains',
          value: JSON.stringify(domains),
          valueType: 'json',
          groupName: 'security',
          description:
            'Allowed email domains for registration (empty allows all)',
          isPublic: false,
        },
      ],
      [
        'refreshHours',
        {
          key: 'auth.refresh_token_ttl_hours',
          value: String(parsedRefresh),
          valueType: 'number',
          groupName: 'security',
          description: 'Refresh token session lifetime in hours',
          isPublic: false,
        },
      ],
    ]
    saveMutation.mutate(
      candidates
        .filter(([field]) => Object.prototype.hasOwnProperty.call(draft, field))
        .map(([, patch]) => patch)
    )
  }

  return (
    <Card>
      <form noValidate onSubmit={handleSave} className='flex flex-col gap-6'>
        <CardHeader>
          <CardTitle>{title}</CardTitle>
          <CardDescription>{description}</CardDescription>
          {canUpdate && (
            <CardAction>
              <Button
                type='submit'
                size='sm'
                disabled={saveMutation.isPending}
                onMouseDown={(e) => e.preventDefault()}
              >
                {saveMutation.isPending ? (
                  <Loader2
                    className='me-2 h-4 w-4 animate-spin'
                    aria-hidden='true'
                  />
                ) : (
                  <Save className='me-2 h-4 w-4' aria-hidden='true' />
                )}
                {t('system.policies.save')}
              </Button>
            </CardAction>
          )}
        </CardHeader>
        <CardContent className='space-y-6'>
          <div className='divide-y'>
            <SettingRow
              htmlFor='policy-pw-min'
              label={t('system.policies.security.passwordMinLength')}
              description={t('system.policies.security.passwordMinLengthDesc')}
              unit={t('system.policies.units.chars')}
              error={{ id: 'policy-pw-min-error', message: errors.minLen }}
            >
              <Input
                id='policy-pw-min'
                type='number'
                min={8}
                max={72}
                value={minLen}
                disabled={!canUpdate}
                aria-invalid={Boolean(errors.minLen)}
                aria-describedby={
                  errors.minLen ? 'policy-pw-min-error' : undefined
                }
                onChange={(e) => updateField('minLen', e.target.value)}
                onBlur={() => handleBlur('minLen')}
                className='tabular-nums'
              />
            </SettingRow>
            <SettingRow
              htmlFor='policy-login-attempts'
              label={t('system.policies.security.loginMaxAttempts')}
              description={t('system.policies.security.loginMaxAttemptsDesc')}
              unit={t('system.policies.units.times')}
              error={{
                id: 'policy-login-attempts-error',
                message: errors.maxAttempts,
              }}
            >
              <Input
                id='policy-login-attempts'
                type='number'
                min={3}
                max={20}
                value={maxAttempts}
                disabled={!canUpdate}
                aria-invalid={Boolean(errors.maxAttempts)}
                aria-describedby={
                  errors.maxAttempts ? 'policy-login-attempts-error' : undefined
                }
                onChange={(e) => updateField('maxAttempts', e.target.value)}
                onBlur={() => handleBlur('maxAttempts')}
                className='tabular-nums'
              />
            </SettingRow>
            <SettingRow
              htmlFor='policy-refresh-ttl'
              label={t('system.policies.security.refreshTTLHours')}
              description={t('system.policies.security.refreshTTLHoursDesc')}
              unit={t('system.policies.units.hours')}
              error={{
                id: 'policy-refresh-ttl-error',
                message: errors.refreshHours,
              }}
            >
              <Input
                id='policy-refresh-ttl'
                type='number'
                min={1}
                max={720}
                value={refreshHours}
                disabled={!canUpdate}
                aria-invalid={Boolean(errors.refreshHours)}
                aria-describedby={
                  errors.refreshHours ? 'policy-refresh-ttl-error' : undefined
                }
                onChange={(e) => updateField('refreshHours', e.target.value)}
                onBlur={() => handleBlur('refreshHours')}
                className='tabular-nums'
              />
            </SettingRow>
            <SettingRow
              htmlFor='policy-lock-base'
              label={t('system.policies.security.loginLockBaseSeconds')}
              description={t(
                'system.policies.security.loginLockBaseSecondsDesc'
              )}
              unit={t('system.policies.units.seconds')}
              error={{ id: 'policy-lock-base-error', message: errors.lockBase }}
            >
              <Input
                id='policy-lock-base'
                type='number'
                min={10}
                max={600}
                value={lockBase}
                disabled={!canUpdate}
                aria-invalid={Boolean(errors.lockBase)}
                aria-describedby={
                  errors.lockBase ? 'policy-lock-base-error' : undefined
                }
                onChange={(e) => updateField('lockBase', e.target.value)}
                onBlur={() => handleBlur('lockBase')}
                className='tabular-nums'
              />
            </SettingRow>
            <SettingRow
              htmlFor='policy-lock-max'
              label={t('system.policies.security.loginLockMaxSeconds')}
              description={t(
                'system.policies.security.loginLockMaxSecondsDesc'
              )}
              unit={t('system.policies.units.seconds')}
              error={{ id: 'policy-lock-max-error', message: errors.lockMax }}
            >
              <Input
                id='policy-lock-max'
                type='number'
                min={10}
                max={86400}
                value={lockMax}
                disabled={!canUpdate}
                aria-invalid={Boolean(errors.lockMax)}
                aria-describedby={
                  errors.lockMax ? 'policy-lock-max-error' : undefined
                }
                onChange={(e) => updateField('lockMax', e.target.value)}
                onBlur={() => handleBlur('lockMax')}
                className='tabular-nums'
              />
            </SettingRow>
          </div>

          <div className='space-y-3 border-t pt-6'>
            <Label className='text-sm font-medium'>
              {t('system.policies.security.complexityTitle')}
            </Label>
            <div className='grid gap-3 sm:grid-cols-2 lg:grid-cols-4'>
              {[
                {
                  id: 'pw-upper',
                  label: t('system.policies.security.requireUppercase'),
                  checked: reqUpper,
                  onChange: (checked: boolean) => update({ reqUpper: checked }),
                },
                {
                  id: 'pw-lower',
                  label: t('system.policies.security.requireLowercase'),
                  checked: reqLower,
                  onChange: (checked: boolean) => update({ reqLower: checked }),
                },
                {
                  id: 'pw-digit',
                  label: t('system.policies.security.requireDigit'),
                  checked: reqDigit,
                  onChange: (checked: boolean) => update({ reqDigit: checked }),
                },
                {
                  id: 'pw-symbol',
                  label: t('system.policies.security.requireSymbol'),
                  checked: reqSymbol,
                  onChange: (checked: boolean) =>
                    update({ reqSymbol: checked }),
                },
              ].map((item) => (
                <div
                  key={item.id}
                  className='flex items-center justify-between gap-2 rounded-lg border bg-muted/20 px-3.5 py-2.5 transition-colors hover:bg-muted/40'
                >
                  <Label
                    htmlFor={item.id}
                    className='cursor-pointer font-normal'
                  >
                    {item.label}
                  </Label>
                  <Switch
                    id={item.id}
                    checked={item.checked}
                    disabled={!canUpdate}
                    onCheckedChange={item.onChange}
                  />
                </div>
              ))}
            </div>
          </div>

          <div className='space-y-2.5 border-t pt-6'>
            <div>
              <Label htmlFor='policy-domain-input'>
                {t('system.policies.security.allowedEmailDomains')}
              </Label>
              <p className='text-xs text-muted-foreground'>
                {t('system.policies.security.allowedEmailDomainsDesc')}
              </p>
            </div>
            {parsedDomainsResult.corrupt && (
              <Alert variant='destructive'>
                <AlertTriangle className='h-4 w-4' aria-hidden='true' />
                <AlertDescription>
                  {t('system.policies.security.domainsCorrupt')}
                </AlertDescription>
              </Alert>
            )}
            <div className='flex gap-2'>
              <Input
                id='policy-domain-input'
                value={domainInput}
                disabled={!canUpdate}
                aria-invalid={Boolean(domainError)}
                aria-describedby={
                  domainError ? 'policy-domain-error' : undefined
                }
                placeholder={t(
                  'system.policies.security.allowedEmailDomainsPlaceholder'
                )}
                onChange={(e) => {
                  setDomainInput(e.target.value)
                  if (domainError) setDomainError(null)
                }}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') {
                    e.preventDefault()
                    addDomain()
                  }
                }}
                className='max-w-xs'
              />
              <Button
                type='button'
                variant='outline'
                size='sm'
                disabled={!canUpdate || !domainInput.trim()}
                onClick={addDomain}
              >
                <Plus className='me-1 h-4 w-4' aria-hidden='true' />
                {t('system.policies.security.addDomain')}
              </Button>
            </div>
            <FieldError
              id='policy-domain-error'
              message={domainError ?? undefined}
            />
            <div className='flex flex-wrap gap-2'>
              {domains.length === 0 ? (
                <span className='text-xs text-muted-foreground'>
                  {t('system.policies.security.allDomainsAllowed')}
                </span>
              ) : (
                domains.map((domain) => (
                  <Badge
                    key={domain}
                    variant='secondary'
                    className='gap-1 py-0.5 ps-2.5 pe-0.5'
                  >
                    <span>@{domain}</span>
                    {canUpdate && (
                      <button
                        type='button'
                        aria-label={t(
                          'system.policies.security.removeDomainAria',
                          { domain }
                        )}
                        onClick={() =>
                          update({
                            domains: domains.filter((d) => d !== domain),
                          })
                        }
                        className='inline-flex size-6 items-center justify-center rounded-full hover:bg-muted-foreground/20 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none'
                      >
                        <X className='h-3 w-3' aria-hidden='true' />
                      </button>
                    )}
                  </Badge>
                ))
              )}
            </div>
          </div>
        </CardContent>
      </form>
    </Card>
  )
}

type StorageField =
  | 'maxUploadMiB'
  | 'maxAvatarMiB'
  | 'exportTTLHours'
  | 'artifactTTLHours'
type StorageErrors = Partial<Record<StorageField, string>>

function StorageTaskPolicyCard({
  configMap,
  canUpdate,
  onSaved,
}: CardSharedProps) {
  const { t } = useTranslation()

  const rawUploadBytes = readStr(
    configMap,
    'storage.max_upload_bytes',
    '20971520'
  )
  const rawAvatarBytes = readStr(
    configMap,
    'storage.max_avatar_bytes',
    '2097152'
  )
  const initialUploadMiB = bytesToMiBText(rawUploadBytes, 20971520)
  const initialAvatarMiB = bytesToMiBText(rawAvatarBytes, 2097152)

  const { current, draft, update, reset } = useDraftState({
    maxUploadMiB: initialUploadMiB,
    maxAvatarMiB: initialAvatarMiB,
    exportTTLHours: readStr(
      configMap,
      'storage.default_export_ttl_hours',
      '168'
    ),
    artifactTTLHours: readStr(configMap, 'task.artifact_ttl_hours', '24'),
  })
  const { maxUploadMiB, maxAvatarMiB, exportTTLHours, artifactTTLHours } =
    current
  const [touched, setTouched] = useState<
    Partial<Record<StorageField, boolean>>
  >({})
  const [errors, setErrors] = useState<StorageErrors>({})

  const resolveBytes = (vals: typeof current) => {
    // Preserve the exact stored byte count when the user did not edit that field.
    const uploadBytes =
      vals.maxUploadMiB.trim() === initialUploadMiB
        ? (parseStrictInt(rawUploadBytes) ?? mibTextToBytes(vals.maxUploadMiB))
        : mibTextToBytes(vals.maxUploadMiB)
    const avatarBytes =
      vals.maxAvatarMiB.trim() === initialAvatarMiB
        ? (parseStrictInt(rawAvatarBytes) ?? mibTextToBytes(vals.maxAvatarMiB))
        : mibTextToBytes(vals.maxAvatarMiB)
    return { uploadBytes, avatarBytes }
  }

  const validateAll = (vals: typeof current): StorageErrors => {
    const next: StorageErrors = {}
    const { uploadBytes, avatarBytes } = resolveBytes(vals)
    if (uploadBytes === null || uploadBytes < 1024 || uploadBytes > 1 << 30) {
      next.maxUploadMiB = t('system.policies.validation.uploadSizeRange')
    }
    if (avatarBytes === null || avatarBytes < 1024 || avatarBytes > 1 << 30) {
      next.maxAvatarMiB = t('system.policies.validation.avatarSizeRange')
    } else if (uploadBytes !== null && avatarBytes > uploadBytes) {
      next.maxAvatarMiB = t('system.policies.validation.avatarExceedsUpload')
    }
    const parsedExport = parseStrictInt(vals.exportTTLHours)
    if (parsedExport === null || parsedExport < 1 || parsedExport > 720) {
      next.exportTTLHours = t('system.policies.validation.ttlHoursRange')
    }
    const parsedArtifact = parseStrictInt(vals.artifactTTLHours)
    if (parsedArtifact === null || parsedArtifact < 1 || parsedArtifact > 720) {
      next.artifactTTLHours = t('system.policies.validation.ttlHoursRange')
    }
    return next
  }

  const updateField = (field: StorageField, value: string) => {
    const nextVals = { ...current, [field]: value }
    update({ [field]: value })
    if (
      touched[field] ||
      ((field === 'maxUploadMiB' || field === 'maxAvatarMiB') &&
        (touched.maxUploadMiB || touched.maxAvatarMiB))
    ) {
      const nextErrs = validateAll(nextVals)
      setErrors((prev) => ({
        ...prev,
        [field]: touched[field] ? nextErrs[field] : prev[field],
        ...(field === 'maxUploadMiB' || field === 'maxAvatarMiB'
          ? {
              maxAvatarMiB: touched.maxAvatarMiB
                ? nextErrs.maxAvatarMiB
                : prev.maxAvatarMiB,
            }
          : {}),
      }))
    }
  }

  const handleBlur = (field: StorageField) => {
    if (!current[field].trim()) return
    setTouched((prev) => ({ ...prev, [field]: true }))
    const nextErrs = validateAll(current)
    setErrors((prev) => ({
      ...prev,
      [field]: nextErrs[field],
      ...(field === 'maxUploadMiB' && touched.maxAvatarMiB
        ? { maxAvatarMiB: nextErrs.maxAvatarMiB }
        : {}),
    }))
  }

  const saveMutation = usePolicySaveMutation(configMap, onSaved, () => {
    reset()
    setTouched({})
    setErrors({})
  })

  function handleSave(e: React.FormEvent) {
    e.preventDefault()
    const nextErrs = validateAll(current)
    setTouched({
      maxUploadMiB: true,
      maxAvatarMiB: true,
      exportTTLHours: true,
      artifactTTLHours: true,
    })
    setErrors(nextErrs)
    if (Object.values(nextErrs).some(Boolean)) return

    const { uploadBytes, avatarBytes } = resolveBytes(current)
    const parsedExport = parseStrictInt(exportTTLHours)!
    const parsedArtifact = parseStrictInt(artifactTTLHours)!

    const candidates: Array<[keyof typeof current, ConfigPatch]> = [
      [
        'maxUploadMiB',
        {
          key: 'storage.max_upload_bytes',
          value: String(uploadBytes),
          valueType: 'number',
          groupName: 'storage',
          description: 'Maximum allowed upload size in bytes',
          isPublic: false,
        },
      ],
      [
        'maxAvatarMiB',
        {
          key: 'storage.max_avatar_bytes',
          value: String(avatarBytes),
          valueType: 'number',
          groupName: 'storage',
          description: 'Maximum allowed avatar image size in bytes',
          isPublic: false,
        },
      ],
      [
        'exportTTLHours',
        {
          key: 'storage.default_export_ttl_hours',
          value: String(parsedExport),
          valueType: 'number',
          groupName: 'storage',
          description: 'Default retention lifetime for exported files in hours',
          isPublic: false,
        },
      ],
      [
        'artifactTTLHours',
        {
          key: 'task.artifact_ttl_hours',
          value: String(parsedArtifact),
          valueType: 'number',
          groupName: 'task',
          description:
            'Retention lifetime for generated task artifacts in hours',
          isPublic: false,
        },
      ],
    ]
    saveMutation.mutate(
      candidates
        .filter(([field]) => Object.prototype.hasOwnProperty.call(draft, field))
        .map(([, patch]) => patch)
    )
  }

  return (
    <Card>
      <form noValidate onSubmit={handleSave} className='flex flex-col gap-6'>
        <CardHeader>
          <CardTitle>{t('system.policies.storage.title')}</CardTitle>
          <CardDescription>
            {t('system.policies.storage.description')}
          </CardDescription>
          {canUpdate && (
            <CardAction>
              <Button
                type='submit'
                size='sm'
                disabled={saveMutation.isPending}
                onMouseDown={(e) => e.preventDefault()}
              >
                {saveMutation.isPending ? (
                  <Loader2
                    className='me-2 h-4 w-4 animate-spin'
                    aria-hidden='true'
                  />
                ) : (
                  <Save className='me-2 h-4 w-4' aria-hidden='true' />
                )}
                {t('system.policies.save')}
              </Button>
            </CardAction>
          )}
        </CardHeader>
        <CardContent className='divide-y'>
          <SettingRow
            htmlFor='policy-max-upload'
            label={t('system.policies.storage.maxUploadMiB')}
            description={t('system.policies.storage.maxUploadMiBDesc')}
            unit='MiB'
            error={{
              id: 'policy-max-upload-error',
              message: errors.maxUploadMiB,
            }}
          >
            <Input
              id='policy-max-upload'
              type='number'
              step='any'
              min={MIN_MIB_INPUT}
              max={1024}
              value={maxUploadMiB}
              disabled={!canUpdate}
              aria-invalid={Boolean(errors.maxUploadMiB)}
              aria-describedby={
                errors.maxUploadMiB ? 'policy-max-upload-error' : undefined
              }
              onChange={(e) => updateField('maxUploadMiB', e.target.value)}
              onBlur={() => handleBlur('maxUploadMiB')}
              className='tabular-nums'
            />
          </SettingRow>
          <SettingRow
            htmlFor='policy-max-avatar'
            label={t('system.policies.storage.maxAvatarMiB')}
            description={t('system.policies.storage.maxAvatarMiBDesc')}
            unit='MiB'
            error={{
              id: 'policy-max-avatar-error',
              message: errors.maxAvatarMiB,
            }}
          >
            <Input
              id='policy-max-avatar'
              type='number'
              step='any'
              min={MIN_MIB_INPUT}
              max={1024}
              value={maxAvatarMiB}
              disabled={!canUpdate}
              aria-invalid={Boolean(errors.maxAvatarMiB)}
              aria-describedby={
                errors.maxAvatarMiB ? 'policy-max-avatar-error' : undefined
              }
              onChange={(e) => updateField('maxAvatarMiB', e.target.value)}
              onBlur={() => handleBlur('maxAvatarMiB')}
              className='tabular-nums'
            />
          </SettingRow>
          <SettingRow
            htmlFor='policy-export-ttl'
            label={t('system.policies.storage.exportTTLHours')}
            description={t('system.policies.storage.exportTTLHoursDesc')}
            unit={t('system.policies.units.hours')}
            error={{
              id: 'policy-export-ttl-error',
              message: errors.exportTTLHours,
            }}
          >
            <Input
              id='policy-export-ttl'
              type='number'
              min={1}
              max={720}
              value={exportTTLHours}
              disabled={!canUpdate}
              aria-invalid={Boolean(errors.exportTTLHours)}
              aria-describedby={
                errors.exportTTLHours ? 'policy-export-ttl-error' : undefined
              }
              onChange={(e) => updateField('exportTTLHours', e.target.value)}
              onBlur={() => handleBlur('exportTTLHours')}
              className='tabular-nums'
            />
          </SettingRow>
          <SettingRow
            htmlFor='policy-artifact-ttl'
            label={t('system.policies.storage.artifactTTLHours')}
            description={t('system.policies.storage.artifactTTLHoursDesc')}
            unit={t('system.policies.units.hours')}
            error={{
              id: 'policy-artifact-ttl-error',
              message: errors.artifactTTLHours,
            }}
          >
            <Input
              id='policy-artifact-ttl'
              type='number'
              min={1}
              max={720}
              value={artifactTTLHours}
              disabled={!canUpdate}
              aria-invalid={Boolean(errors.artifactTTLHours)}
              aria-describedby={
                errors.artifactTTLHours
                  ? 'policy-artifact-ttl-error'
                  : undefined
              }
              onChange={(e) => updateField('artifactTTLHours', e.target.value)}
              onBlur={() => handleBlur('artifactTTLHours')}
              className='tabular-nums'
            />
          </SettingRow>
        </CardContent>
      </form>
    </Card>
  )
}

type RetentionField = 'auditDays' | 'notifDays'
type RetentionErrors = Partial<Record<RetentionField, string>>

function RetentionPolicyCard({
  configMap,
  canUpdate,
  onSaved,
}: CardSharedProps) {
  const { t } = useTranslation()

  const { current, draft, update, reset } = useDraftState({
    auditDays: readStr(configMap, 'retention.audit_log_days', '90'),
    notifDays: readStr(configMap, 'retention.notification_days', '90'),
  })
  const { auditDays, notifDays } = current
  const [touched, setTouched] = useState<
    Partial<Record<RetentionField, boolean>>
  >({})
  const [errors, setErrors] = useState<RetentionErrors>({})

  const validateAll = (vals: typeof current): RetentionErrors => {
    const next: RetentionErrors = {}
    const parsedAudit = parseStrictInt(vals.auditDays)
    if (parsedAudit === null || parsedAudit < 30 || parsedAudit > 3650) {
      next.auditDays = t('system.policies.validation.auditDaysRange')
    }
    const parsedNotif = parseStrictInt(vals.notifDays)
    if (parsedNotif === null || parsedNotif < 7 || parsedNotif > 365) {
      next.notifDays = t('system.policies.validation.notificationDaysRange')
    }
    return next
  }

  const updateField = (field: RetentionField, value: string) => {
    const nextVals = { ...current, [field]: value }
    update({ [field]: value })
    if (touched[field]) {
      const nextErrs = validateAll(nextVals)
      setErrors((prev) => ({ ...prev, [field]: nextErrs[field] }))
    }
  }

  const handleBlur = (field: RetentionField) => {
    if (!current[field].trim()) return
    setTouched((prev) => ({ ...prev, [field]: true }))
    const nextErrs = validateAll(current)
    setErrors((prev) => ({ ...prev, [field]: nextErrs[field] }))
  }

  const saveMutation = usePolicySaveMutation(configMap, onSaved, () => {
    reset()
    setTouched({})
    setErrors({})
  })

  function handleSave(e: React.FormEvent) {
    e.preventDefault()
    const nextErrs = validateAll(current)
    setTouched({ auditDays: true, notifDays: true })
    setErrors(nextErrs)
    if (Object.values(nextErrs).some(Boolean)) return

    const parsedAudit = parseStrictInt(auditDays)!
    const parsedNotif = parseStrictInt(notifDays)!

    const candidates: Array<[keyof typeof current, ConfigPatch]> = [
      [
        'auditDays',
        {
          key: 'retention.audit_log_days',
          value: String(parsedAudit),
          valueType: 'number',
          groupName: 'retention',
          description: 'Audit log retention period in days',
          isPublic: false,
        },
      ],
      [
        'notifDays',
        {
          key: 'retention.notification_days',
          value: String(parsedNotif),
          valueType: 'number',
          groupName: 'retention',
          description: 'Personal notification retention period in days',
          isPublic: false,
        },
      ],
    ]
    saveMutation.mutate(
      candidates
        .filter(([field]) => Object.prototype.hasOwnProperty.call(draft, field))
        .map(([, patch]) => patch)
    )
  }

  return (
    <Card>
      <form noValidate onSubmit={handleSave} className='flex flex-col gap-6'>
        <CardHeader>
          <CardTitle>{t('system.policies.retention.title')}</CardTitle>
          <CardDescription>
            {t('system.policies.retention.description')}
          </CardDescription>
          {canUpdate && (
            <CardAction>
              <Button
                type='submit'
                size='sm'
                disabled={saveMutation.isPending}
                onMouseDown={(e) => e.preventDefault()}
              >
                {saveMutation.isPending ? (
                  <Loader2
                    className='me-2 h-4 w-4 animate-spin'
                    aria-hidden='true'
                  />
                ) : (
                  <Save className='me-2 h-4 w-4' aria-hidden='true' />
                )}
                {t('system.policies.save')}
              </Button>
            </CardAction>
          )}
        </CardHeader>
        <CardContent className='divide-y'>
          <SettingRow
            htmlFor='policy-audit-days'
            label={t('system.policies.retention.auditLogDays')}
            description={t('system.policies.retention.auditLogDaysDesc')}
            unit={t('system.policies.units.days')}
            error={{
              id: 'policy-audit-days-error',
              message: errors.auditDays,
            }}
          >
            <Input
              id='policy-audit-days'
              type='number'
              min={30}
              max={3650}
              value={auditDays}
              disabled={!canUpdate}
              aria-invalid={Boolean(errors.auditDays)}
              aria-describedby={
                errors.auditDays ? 'policy-audit-days-error' : undefined
              }
              onChange={(e) => updateField('auditDays', e.target.value)}
              onBlur={() => handleBlur('auditDays')}
              className='tabular-nums'
            />
          </SettingRow>
          <SettingRow
            htmlFor='policy-notif-days'
            label={t('system.policies.retention.notificationDays')}
            description={t('system.policies.retention.notificationDaysDesc')}
            unit={t('system.policies.units.days')}
            error={{
              id: 'policy-notif-days-error',
              message: errors.notifDays,
            }}
          >
            <Input
              id='policy-notif-days'
              type='number'
              min={7}
              max={365}
              value={notifDays}
              disabled={!canUpdate}
              aria-invalid={Boolean(errors.notifDays)}
              aria-describedby={
                errors.notifDays ? 'policy-notif-days-error' : undefined
              }
              onChange={(e) => updateField('notifDays', e.target.value)}
              onBlur={() => handleBlur('notifDays')}
              className='tabular-nums'
            />
          </SettingRow>
        </CardContent>
      </form>
    </Card>
  )
}
