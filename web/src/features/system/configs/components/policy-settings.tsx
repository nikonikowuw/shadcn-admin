import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Loader2, Plus, Save, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { PUBLIC_CONFIGS_QUERY_KEY } from '@/hooks/use-public-configs'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { usePermission } from '@/components/permission-guard'
import {
  type ConfigValueType,
  type SysConfigItem,
  sysconfigApi,
} from '../../sysconfig-api'

interface PolicySettingsProps {
  configs: SysConfigItem[]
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

function parseDomains(raw: string | undefined): string[] {
  if (!raw) return []
  try {
    const parsed: unknown = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []
    return parsed
      .map((item) => (typeof item === 'string' ? normalizeDomain(item) : null))
      .filter((item): item is string => !!item)
  } catch {
    return []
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
) {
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

  if (items.length === 0) return
  await sysconfigApi.batchUpsertConfigs(items)
}

function usePolicySaveMutation(
  configMap: Map<string, SysConfigItem>,
  onSaved: () => Promise<void>,
  onCommitted?: () => void
) {
  const { t } = useTranslation()
  return useMutation({
    mutationFn: (patches: ConfigPatch[]) => applyPatches(configMap, patches),
    onSuccess: async () => {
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

export function PolicySettings({ configs }: PolicySettingsProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const canUpdate = usePermission('config:update')
  const configMap = buildConfigMap(configs)

  const invalidate = async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: ['system-configs'] }),
      queryClient.invalidateQueries({ queryKey: PUBLIC_CONFIGS_QUERY_KEY }),
    ])
  }

  return (
    <div className='flex flex-col gap-4'>
      <SecurityPolicyCard
        configMap={configMap}
        canUpdate={canUpdate}
        onSaved={invalidate}
        title={t('system.policies.security.title')}
        description={t('system.policies.security.description')}
      />
      <StorageTaskPolicyCard
        configMap={configMap}
        canUpdate={canUpdate}
        onSaved={invalidate}
      />
      <RetentionPolicyCard
        configMap={configMap}
        canUpdate={canUpdate}
        onSaved={invalidate}
      />
    </div>
  )
}

interface CardSharedProps {
  configMap: Map<string, SysConfigItem>
  canUpdate: boolean
  onSaved: () => Promise<void>
}

function SecurityPolicyCard({
  configMap,
  canUpdate,
  onSaved,
  title,
  description,
}: CardSharedProps & { title: string; description: string }) {
  const { t } = useTranslation()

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
    domains: parseDomains(
      readStr(configMap, 'security.allowed_email_domains', '[]')
    ),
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

  const saveMutation = usePolicySaveMutation(configMap, onSaved, reset)

  function addDomain() {
    const normalized = normalizeDomain(domainInput)
    if (!normalized) {
      toast.error(t('system.policies.validation.domainInvalid'))
      return
    }
    if (!domains.includes(normalized)) {
      update({ domains: [...domains, normalized].sort() })
    }
    setDomainInput('')
  }

  function handleSave() {
    const parsedMinLen = parseStrictInt(minLen)
    if (parsedMinLen === null || parsedMinLen < 8 || parsedMinLen > 72) {
      toast.error(t('system.configs.validation.passwordMinLengthRange'))
      return
    }
    const parsedAttempts = parseStrictInt(maxAttempts)
    if (parsedAttempts === null || parsedAttempts < 3 || parsedAttempts > 20) {
      toast.error(t('system.policies.validation.loginMaxAttemptsRange'))
      return
    }
    const parsedBase = parseStrictInt(lockBase)
    if (parsedBase === null || parsedBase < 10 || parsedBase > 600) {
      toast.error(t('system.policies.validation.loginLockBaseRange'))
      return
    }
    const parsedMax = parseStrictInt(lockMax)
    if (parsedMax === null || parsedMax < 10 || parsedMax > 86400) {
      toast.error(t('system.policies.validation.loginLockMaxRange'))
      return
    }
    if (parsedMax < parsedBase) {
      toast.error(t('system.policies.validation.loginLockOrder'))
      return
    }
    const parsedRefresh = parseStrictInt(refreshHours)
    if (parsedRefresh === null || parsedRefresh < 1 || parsedRefresh > 720) {
      toast.error(t('system.policies.validation.refreshTTLRange'))
      return
    }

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
      <CardHeader className='flex flex-row items-start justify-between gap-4'>
        <div>
          <CardTitle>{title}</CardTitle>
          <CardDescription className='mt-1'>{description}</CardDescription>
        </div>
        {canUpdate && (
          <Button
            size='sm'
            disabled={saveMutation.isPending}
            onClick={handleSave}
          >
            {saveMutation.isPending ? (
              <Loader2 className='mr-2 h-4 w-4 animate-spin' />
            ) : (
              <Save className='mr-2 h-4 w-4' />
            )}
            {t('system.policies.save')}
          </Button>
        )}
      </CardHeader>
      <CardContent className='space-y-6'>
        <div className='grid gap-4 sm:grid-cols-2 lg:grid-cols-3'>
          <div className='space-y-2'>
            <Label htmlFor='policy-pw-min'>
              {t('system.policies.security.passwordMinLength')}
            </Label>
            <Input
              id='policy-pw-min'
              type='number'
              min={8}
              max={72}
              value={minLen}
              disabled={!canUpdate}
              onChange={(e) => update({ minLen: e.target.value })}
            />
          </div>
          <div className='space-y-2'>
            <Label htmlFor='policy-login-attempts'>
              {t('system.policies.security.loginMaxAttempts')}
            </Label>
            <Input
              id='policy-login-attempts'
              type='number'
              min={3}
              max={20}
              value={maxAttempts}
              disabled={!canUpdate}
              onChange={(e) => update({ maxAttempts: e.target.value })}
            />
          </div>
          <div className='space-y-2'>
            <Label htmlFor='policy-refresh-ttl'>
              {t('system.policies.security.refreshTTLHours')}
            </Label>
            <Input
              id='policy-refresh-ttl'
              type='number'
              min={1}
              max={720}
              value={refreshHours}
              disabled={!canUpdate}
              onChange={(e) => update({ refreshHours: e.target.value })}
            />
          </div>
          <div className='space-y-2'>
            <Label htmlFor='policy-lock-base'>
              {t('system.policies.security.loginLockBaseSeconds')}
            </Label>
            <Input
              id='policy-lock-base'
              type='number'
              min={10}
              max={600}
              value={lockBase}
              disabled={!canUpdate}
              onChange={(e) => update({ lockBase: e.target.value })}
            />
          </div>
          <div className='space-y-2'>
            <Label htmlFor='policy-lock-max'>
              {t('system.policies.security.loginLockMaxSeconds')}
            </Label>
            <Input
              id='policy-lock-max'
              type='number'
              min={10}
              max={86400}
              value={lockMax}
              disabled={!canUpdate}
              onChange={(e) => update({ lockMax: e.target.value })}
            />
          </div>
        </div>

        <div className='space-y-3'>
          <Label>{t('system.policies.security.complexityTitle')}</Label>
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
                onChange: (checked: boolean) => update({ reqSymbol: checked }),
              },
            ].map((item) => (
              <div
                key={item.id}
                className='flex items-center justify-between rounded-md border px-3 py-2.5'
              >
                <Label htmlFor={item.id} className='cursor-pointer font-normal'>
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

        <div className='space-y-2.5'>
          <div>
            <Label htmlFor='policy-domain-input'>
              {t('system.policies.security.allowedEmailDomains')}
            </Label>
            <p className='text-xs text-muted-foreground'>
              {t('system.policies.security.allowedEmailDomainsDesc')}
            </p>
          </div>
          <div className='flex gap-2'>
            <Input
              id='policy-domain-input'
              value={domainInput}
              disabled={!canUpdate}
              placeholder={t(
                'system.policies.security.allowedEmailDomainsPlaceholder'
              )}
              onChange={(e) => setDomainInput(e.target.value)}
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
              <Plus className='mr-1 h-4 w-4' />
              {t('system.policies.security.addDomain')}
            </Button>
          </div>
          <div className='flex flex-wrap gap-2'>
            {domains.length === 0 ? (
              <span className='text-xs text-muted-foreground'>
                {t('system.policies.security.allDomainsAllowed')}
              </span>
            ) : (
              domains.map((domain) => (
                <Badge key={domain} variant='secondary' className='gap-1 pr-1'>
                  <span>@{domain}</span>
                  {canUpdate && (
                    <button
                      type='button'
                      aria-label={`Remove ${domain}`}
                      onClick={() =>
                        update({
                          domains: domains.filter((d) => d !== domain),
                        })
                      }
                      className='rounded-full p-0.5 hover:bg-muted-foreground/20'
                    >
                      <X className='h-3 w-3' />
                    </button>
                  )}
                </Badge>
              ))
            )}
          </div>
        </div>
      </CardContent>
    </Card>
  )
}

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

  const saveMutation = usePolicySaveMutation(configMap, onSaved, reset)

  function handleSave() {
    // Preserve the exact stored byte count when the user did not edit that field.
    const uploadBytes =
      maxUploadMiB.trim() === initialUploadMiB
        ? (parseStrictInt(rawUploadBytes) ?? mibTextToBytes(maxUploadMiB))
        : mibTextToBytes(maxUploadMiB)
    const avatarBytes =
      maxAvatarMiB.trim() === initialAvatarMiB
        ? (parseStrictInt(rawAvatarBytes) ?? mibTextToBytes(maxAvatarMiB))
        : mibTextToBytes(maxAvatarMiB)
    if (uploadBytes === null || uploadBytes < 1024 || uploadBytes > 1 << 30) {
      toast.error(t('system.policies.validation.uploadSizeRange'))
      return
    }
    if (avatarBytes === null || avatarBytes < 1024 || avatarBytes > 1 << 30) {
      toast.error(t('system.policies.validation.avatarSizeRange'))
      return
    }
    if (avatarBytes > uploadBytes) {
      toast.error(t('system.policies.validation.avatarExceedsUpload'))
      return
    }
    const parsedExport = parseStrictInt(exportTTLHours)
    if (parsedExport === null || parsedExport < 1 || parsedExport > 720) {
      toast.error(t('system.policies.validation.ttlHoursRange'))
      return
    }
    const parsedArtifact = parseStrictInt(artifactTTLHours)
    if (parsedArtifact === null || parsedArtifact < 1 || parsedArtifact > 720) {
      toast.error(t('system.policies.validation.ttlHoursRange'))
      return
    }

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
      <CardHeader className='flex flex-row items-start justify-between gap-4'>
        <div>
          <CardTitle>{t('system.policies.storage.title')}</CardTitle>
          <CardDescription className='mt-1'>
            {t('system.policies.storage.description')}
          </CardDescription>
        </div>
        {canUpdate && (
          <Button
            size='sm'
            disabled={saveMutation.isPending}
            onClick={handleSave}
          >
            {saveMutation.isPending ? (
              <Loader2 className='mr-2 h-4 w-4 animate-spin' />
            ) : (
              <Save className='mr-2 h-4 w-4' />
            )}
            {t('system.policies.save')}
          </Button>
        )}
      </CardHeader>
      <CardContent className='grid gap-4 sm:grid-cols-2 lg:grid-cols-4'>
        <div className='space-y-2'>
          <Label htmlFor='policy-max-upload'>
            {t('system.policies.storage.maxUploadMiB')}
          </Label>
          <Input
            id='policy-max-upload'
            type='number'
            step='any'
            min={MIN_MIB_INPUT}
            max={1024}
            value={maxUploadMiB}
            disabled={!canUpdate}
            onChange={(e) => update({ maxUploadMiB: e.target.value })}
          />
        </div>
        <div className='space-y-2'>
          <Label htmlFor='policy-max-avatar'>
            {t('system.policies.storage.maxAvatarMiB')}
          </Label>
          <Input
            id='policy-max-avatar'
            type='number'
            step='any'
            min={MIN_MIB_INPUT}
            max={1024}
            value={maxAvatarMiB}
            disabled={!canUpdate}
            onChange={(e) => update({ maxAvatarMiB: e.target.value })}
          />
        </div>
        <div className='space-y-2'>
          <Label htmlFor='policy-export-ttl'>
            {t('system.policies.storage.exportTTLHours')}
          </Label>
          <Input
            id='policy-export-ttl'
            type='number'
            min={1}
            max={720}
            value={exportTTLHours}
            disabled={!canUpdate}
            onChange={(e) => update({ exportTTLHours: e.target.value })}
          />
        </div>
        <div className='space-y-2'>
          <Label htmlFor='policy-artifact-ttl'>
            {t('system.policies.storage.artifactTTLHours')}
          </Label>
          <Input
            id='policy-artifact-ttl'
            type='number'
            min={1}
            max={720}
            value={artifactTTLHours}
            disabled={!canUpdate}
            onChange={(e) => update({ artifactTTLHours: e.target.value })}
          />
        </div>
      </CardContent>
    </Card>
  )
}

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

  const saveMutation = usePolicySaveMutation(configMap, onSaved, reset)

  function handleSave() {
    const parsedAudit = parseStrictInt(auditDays)
    if (parsedAudit === null || parsedAudit < 30 || parsedAudit > 3650) {
      toast.error(t('system.policies.validation.auditDaysRange'))
      return
    }
    const parsedNotif = parseStrictInt(notifDays)
    if (parsedNotif === null || parsedNotif < 7 || parsedNotif > 365) {
      toast.error(t('system.policies.validation.notificationDaysRange'))
      return
    }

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
      <CardHeader className='flex flex-row items-start justify-between gap-4'>
        <div>
          <CardTitle>{t('system.policies.retention.title')}</CardTitle>
          <CardDescription className='mt-1'>
            {t('system.policies.retention.description')}
          </CardDescription>
        </div>
        {canUpdate && (
          <Button
            size='sm'
            disabled={saveMutation.isPending}
            onClick={handleSave}
          >
            {saveMutation.isPending ? (
              <Loader2 className='mr-2 h-4 w-4 animate-spin' />
            ) : (
              <Save className='mr-2 h-4 w-4' />
            )}
            {t('system.policies.save')}
          </Button>
        )}
      </CardHeader>
      <CardContent className='grid gap-4 sm:grid-cols-2'>
        <div className='space-y-2'>
          <Label htmlFor='policy-audit-days'>
            {t('system.policies.retention.auditLogDays')}
          </Label>
          <Input
            id='policy-audit-days'
            type='number'
            min={30}
            max={3650}
            value={auditDays}
            disabled={!canUpdate}
            onChange={(e) => update({ auditDays: e.target.value })}
          />
        </div>
        <div className='space-y-2'>
          <Label htmlFor='policy-notif-days'>
            {t('system.policies.retention.notificationDays')}
          </Label>
          <Input
            id='policy-notif-days'
            type='number'
            min={7}
            max={365}
            value={notifDays}
            disabled={!canUpdate}
            onChange={(e) => update({ notifDays: e.target.value })}
          />
        </div>
      </CardContent>
    </Card>
  )
}
