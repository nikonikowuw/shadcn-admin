import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Check, Copy, KeyRound, Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { formatDateTime } from '@/lib/datetime'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { ContentSection } from '../components/content-section'
import { type APIKeyItem, apiKeysApi } from './api'

const AVAILABLE_SCOPES = [
  { code: 'item:read', labelKey: 'settings.apiKeys.scopes.itemRead' },
  { code: 'user:read', labelKey: 'settings.apiKeys.scopes.userRead' },
  { code: 'role:read', labelKey: 'settings.apiKeys.scopes.roleRead' },
  { code: 'audit_log:read', labelKey: 'settings.apiKeys.scopes.auditlogRead' },
] as const

export function SettingsAPIKeys() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()

  const [open, setOpen] = useState(false)
  const [name, setName] = useState('')
  const [scopes, setScopes] = useState<string[]>(['item:read'])
  const [expiresInDays, setExpiresInDays] = useState<string>('90')
  const [createdRawKey, setCreatedRawKey] = useState<string | null>(null)
  const [copied, setCopied] = useState(false)
  const [revokeTarget, setRevokeTarget] = useState<APIKeyItem | null>(null)

  const { data: keys = [], isLoading } = useQuery({
    queryKey: ['api-keys'],
    queryFn: apiKeysApi.list,
  })

  const createMutation = useMutation({
    mutationFn: apiKeysApi.create,
    onSuccess: (res) => {
      setCopied(false)
      setCreatedRawKey(res.raw_key)
      setName('')
      setScopes(['item:read'])
      setExpiresInDays('90')
      setOpen(false)
      void queryClient.invalidateQueries({ queryKey: ['api-keys'] })
      toast.success(t('settings.apiKeys.createSuccess'))
    },
  })

  const revokeMutation = useMutation({
    mutationFn: apiKeysApi.revoke,
    onSuccess: () => {
      setRevokeTarget(null)
      void queryClient.invalidateQueries({ queryKey: ['api-keys'] })
      toast.success(t('settings.apiKeys.revokeSuccess'))
    },
  })

  const toggleScope = (code: string, checked: boolean) => {
    setScopes((prev) =>
      checked ? [...prev, code] : prev.filter((item) => item !== code)
    )
  }

  const handleCreate = (e: React.FormEvent) => {
    e.preventDefault()
    if (!name.trim() || scopes.length === 0) return
    const days = expiresInDays.trim() ? Number(expiresInDays) : undefined
    createMutation.mutate({
      name: name.trim(),
      scopes,
      expires_in_days: days && days > 0 ? days : undefined,
    })
  }

  const copyRawKey = async () => {
    if (!createdRawKey) return
    await navigator.clipboard.writeText(createdRawKey)
    setCopied(true)
    toast.success(t('settings.apiKeys.copied'))
    setTimeout(() => setCopied(false), 2000)
  }

  const closeGeneratedDialog = () => {
    setCreatedRawKey(null)
    setCopied(false)
  }

  return (
    <ContentSection
      title={t('settings.apiKeys.title')}
      desc={t('settings.apiKeys.description')}
      fullWidth
    >
      <div className='space-y-4'>
        <Dialog
          open={createdRawKey !== null}
          onOpenChange={(nextOpen) => {
            if (!nextOpen) closeGeneratedDialog()
          }}
        >
          <DialogContent
            className='sm:max-w-lg'
            onInteractOutside={(e) => e.preventDefault()}
          >
            <DialogHeader>
              <DialogTitle className='flex items-center gap-2'>
                <KeyRound className='h-4 w-4 text-primary' />
                {t('settings.apiKeys.newKeyTitle')}
              </DialogTitle>
              <DialogDescription>
                {t('settings.apiKeys.newKeyWarning')}
              </DialogDescription>
            </DialogHeader>
            <div className='flex items-center gap-2 rounded-md border bg-muted/50 p-3'>
              <code className='min-w-0 flex-1 font-mono text-xs break-all select-all'>
                {createdRawKey}
              </code>
              <Button
                type='button'
                size='sm'
                variant='outline'
                className='shrink-0'
                onClick={copyRawKey}
              >
                {copied ? (
                  <Check className='mr-1 h-3.5 w-3.5 text-emerald-500' />
                ) : (
                  <Copy className='mr-1 h-3.5 w-3.5' />
                )}
                {t('settings.apiKeys.copy')}
              </Button>
            </div>
            <DialogFooter>
              <Button type='button' onClick={closeGeneratedDialog}>
                {t('settings.apiKeys.done')}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>

        <div className='flex justify-end'>
          <Dialog open={open} onOpenChange={setOpen}>
            <DialogTrigger asChild>
              <Button size='sm'>
                <Plus className='mr-1.5 h-4 w-4' />
                {t('settings.apiKeys.createButton')}
              </Button>
            </DialogTrigger>
            <DialogContent>
              <form onSubmit={handleCreate}>
                <DialogHeader>
                  <DialogTitle>{t('settings.apiKeys.createTitle')}</DialogTitle>
                  <DialogDescription>
                    {t('settings.apiKeys.createDescription')}
                  </DialogDescription>
                </DialogHeader>
                <div className='grid gap-4 py-4'>
                  <div className='grid gap-2'>
                    <Label htmlFor='api-key-name'>
                      {t('settings.apiKeys.nameLabel')}
                    </Label>
                    <Input
                      id='api-key-name'
                      value={name}
                      onChange={(e) => setName(e.target.value)}
                      placeholder={t('settings.apiKeys.namePlaceholder')}
                      required
                    />
                  </div>
                  <div className='grid gap-2'>
                    <Label>{t('settings.apiKeys.scopesLabel')}</Label>
                    <div className='grid gap-2 rounded-md border p-3'>
                      {AVAILABLE_SCOPES.map((s) => (
                        <label
                          key={s.code}
                          className='flex items-center gap-2 text-sm'
                        >
                          <Checkbox
                            checked={scopes.includes(s.code)}
                            onCheckedChange={(checked) =>
                              toggleScope(s.code, Boolean(checked))
                            }
                          />
                          <span>{t(s.labelKey)}</span>
                          <code className='ml-auto text-xs text-muted-foreground'>
                            {s.code}
                          </code>
                        </label>
                      ))}
                    </div>
                  </div>
                  <div className='grid gap-2'>
                    <Label htmlFor='api-key-expires'>
                      {t('settings.apiKeys.expiresLabel')}
                    </Label>
                    <Input
                      id='api-key-expires'
                      type='number'
                      min={1}
                      max={3650}
                      value={expiresInDays}
                      onChange={(e) => setExpiresInDays(e.target.value)}
                    />
                  </div>
                </div>
                <DialogFooter>
                  <Button
                    type='submit'
                    disabled={
                      createMutation.isPending ||
                      !name.trim() ||
                      scopes.length === 0
                    }
                  >
                    {t('settings.apiKeys.submitCreate')}
                  </Button>
                </DialogFooter>
              </form>
            </DialogContent>
          </Dialog>
        </div>

        <div className='rounded-md border'>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('settings.apiKeys.colName')}</TableHead>
                <TableHead>{t('settings.apiKeys.colPrefix')}</TableHead>
                <TableHead>{t('settings.apiKeys.colScopes')}</TableHead>
                <TableHead>{t('settings.apiKeys.colExpires')}</TableHead>
                <TableHead className='text-right'>
                  {t('settings.apiKeys.colActions')}
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {isLoading ? (
                <TableRow>
                  <TableCell colSpan={5} className='text-center text-sm'>
                    {t('settings.apiKeys.loading')}
                  </TableCell>
                </TableRow>
              ) : keys.length === 0 ? (
                <TableRow>
                  <TableCell
                    colSpan={5}
                    className='text-center text-sm text-muted-foreground'
                  >
                    {t('settings.apiKeys.empty')}
                  </TableCell>
                </TableRow>
              ) : (
                keys.map((key) => (
                  <TableRow key={key.id}>
                    <TableCell className='font-medium'>{key.name}</TableCell>
                    <TableCell>
                      <code className='text-xs'>
                        {key.key_suffix
                          ? `${key.key_prefix}...${key.key_suffix}`
                          : `${key.key_prefix}...`}
                      </code>
                    </TableCell>
                    <TableCell>
                      <div className='flex flex-wrap gap-1'>
                        {key.scopes.map((scope) => (
                          <Badge key={scope} variant='secondary'>
                            {scope}
                          </Badge>
                        ))}
                      </div>
                    </TableCell>
                    <TableCell className='text-xs text-muted-foreground'>
                      {key.expires_at
                        ? formatDateTime(key.expires_at)
                        : t('settings.apiKeys.neverExpires')}
                    </TableCell>
                    <TableCell className='text-right'>
                      <Button
                        size='icon'
                        variant='ghost'
                        onClick={() => setRevokeTarget(key)}
                        disabled={revokeMutation.isPending}
                        aria-label={t('settings.apiKeys.revoke')}
                      >
                        <Trash2 className='h-4 w-4 text-destructive' />
                      </Button>
                    </TableCell>
                  </TableRow>
                ))
              )}
            </TableBody>
          </Table>
        </div>

        <ConfirmDialog
          open={revokeTarget !== null}
          onOpenChange={(nextOpen) => {
            if (!nextOpen) setRevokeTarget(null)
          }}
          title={t('settings.apiKeys.revokeTitle')}
          desc={t('settings.apiKeys.revokeConfirm', {
            name: revokeTarget?.name ?? '',
          })}
          cancelBtnText={t('settings.apiKeys.cancel')}
          confirmText={t('settings.apiKeys.confirmRevoke')}
          destructive
          isLoading={revokeMutation.isPending}
          handleConfirm={() => {
            if (revokeTarget) {
              revokeMutation.mutate(revokeTarget.id)
            }
          }}
        />
      </div>
    </ContentSection>
  )
}
