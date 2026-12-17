import { useState, type FormEvent } from 'react'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Pencil, Plus, Search as SearchIcon, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { isApiError } from '@/lib/api-client'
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
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Textarea } from '@/components/ui/textarea'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { LanguageSwitch } from '@/components/language-switch'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { Search } from '@/components/search'
import { ThemeSwitch } from '@/components/theme-switch'
import { itemsApi, type Item, type ItemStatus } from './api'

const PAGE_SIZE = 10

function statusBadgeVariant(status: ItemStatus): 'secondary' | 'default' | 'outline' {
  switch (status) {
    case 'active':
      return 'default'
    case 'archived':
      return 'outline'
    default:
      return 'secondary'
  }
}

export function Items() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [keywordInput, setKeywordInput] = useState('')
  const [keyword, setKeyword] = useState('')
  const [statusFilter, setStatusFilter] = useState<ItemStatus | 'all'>('all')
  const [page, setPage] = useState(1)

  const [editorOpen, setEditorOpen] = useState(false)
  const [editingItem, setEditingItem] = useState<Item | null>(null)
  const [formTitle, setFormTitle] = useState('')
  const [formDescription, setFormDescription] = useState('')
  const [formStatus, setFormStatus] = useState<ItemStatus>('draft')

  const itemsQuery = useQuery({
    queryKey: ['items', { keyword, statusFilter, page }],
    queryFn: () =>
      itemsApi.list({
        keyword: keyword || undefined,
        status: statusFilter === 'all' ? '' : statusFilter,
        sort_by: 'created_at',
        sort_dir: 'desc',
        page,
        page_size: PAGE_SIZE,
      }),
    placeholderData: keepPreviousData,
  })

  const saveMutation = useMutation({
    mutationFn: async () => {
      if (editingItem) {
        return itemsApi.update(editingItem.id, {
          title: formTitle.trim(),
          description: formDescription.trim(),
          status: formStatus,
        })
      }
      return itemsApi.create({
        title: formTitle.trim(),
        description: formDescription.trim(),
        status: formStatus,
      })
    },
    onSuccess: () => {
      toast.success(editingItem ? 'Item updated' : 'Item created')
      setEditorOpen(false)
      void queryClient.invalidateQueries({ queryKey: ['items'] })
    },
    onError: (err) => {
      toast.error(isApiError(err) ? err.message : 'Failed to save item')
    },
  })

  const deleteMutation = useMutation({
    mutationFn: (id: string) => itemsApi.remove(id),
    onSuccess: () => {
      toast.success('Item deleted')
      void queryClient.invalidateQueries({ queryKey: ['items'] })
    },
    onError: (err) => {
      toast.error(isApiError(err) ? err.message : 'Failed to delete item')
    },
  })

  function openCreate() {
    setEditingItem(null)
    setFormTitle('')
    setFormDescription('')
    setFormStatus('draft')
    setEditorOpen(true)
  }

  function openEdit(item: Item) {
    setEditingItem(item)
    setFormTitle(item.title)
    setFormDescription(item.description)
    setFormStatus(item.status)
    setEditorOpen(true)
  }

  function handleSearch(e: FormEvent) {
    e.preventDefault()
    setKeyword(keywordInput.trim())
    setPage(1)
  }

  const items = itemsQuery.data?.items ?? []
  const total = itemsQuery.data?.total ?? 0
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))

  return (
    <>
      <Header fixed>
        <Search />
        <div className='ms-auto flex items-center space-x-2'>
          <LanguageSwitch />
          <ThemeSwitch />
          <ProfileDropdown />
        </div>
      </Header>

      <Main className='flex flex-1 flex-col gap-4 sm:gap-6'>
        <div className='flex flex-wrap items-end justify-between gap-2'>
          <div>
            <h2 className='text-2xl font-bold tracking-tight'>{t('items.title')}</h2>
            <p className='text-muted-foreground'>{t('items.subtitle')}</p>
          </div>
          <div className='flex gap-2'>
            <Button onClick={openCreate} className='space-x-1'>
              <span>{t('common.create')}</span>
              <Plus size={18} />
            </Button>
          </div>
        </div>

        <div className='flex flex-1 flex-col gap-4'>
          <form onSubmit={handleSearch} className='flex flex-wrap items-center gap-2'>
            <div className='relative w-full sm:w-64'>
              <SearchIcon className='text-muted-foreground pointer-events-none absolute top-2.5 left-2.5 h-4 w-4' />
              <Input
                className='h-8 pl-8'
                placeholder='Filter items...'
                value={keywordInput}
                onChange={(e) => setKeywordInput(e.target.value)}
              />
            </div>
            <Select
              value={statusFilter}
              onValueChange={(v) => {
                setStatusFilter(v as ItemStatus | 'all')
                setPage(1)
              }}
            >
              <SelectTrigger className='h-8 w-36'>
                <SelectValue placeholder='Status' />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value='all'>All Statuses</SelectItem>
                <SelectItem value='draft'>Draft</SelectItem>
                <SelectItem value='active'>Active</SelectItem>
                <SelectItem value='archived'>Archived</SelectItem>
              </SelectContent>
            </Select>
            <Button type='submit' variant='outline' size='sm' className='h-8'>
              Search
            </Button>
          </form>

          <div className='overflow-hidden rounded-md border'>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className='w-[45%]'>Title</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead>Created</TableHead>
                  <TableHead className='text-right'>Actions</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {itemsQuery.isLoading ? (
                  <TableRow>
                    <TableCell colSpan={4} className='h-24 text-center'>
                      Loading...
                    </TableCell>
                  </TableRow>
                ) : items.length === 0 ? (
                  <TableRow>
                    <TableCell colSpan={4} className='h-24 text-center'>
                      No results.
                    </TableCell>
                  </TableRow>
                ) : (
                  items.map((item) => (
                    <TableRow key={item.id}>
                      <TableCell>
                        <div className='font-medium'>{item.title}</div>
                        {item.description ? (
                          <div className='text-muted-foreground line-clamp-1 text-xs'>
                            {item.description}
                          </div>
                        ) : null}
                      </TableCell>
                      <TableCell>
                        <Badge variant={statusBadgeVariant(item.status)}>
                          {item.status}
                        </Badge>
                      </TableCell>
                      <TableCell className='text-muted-foreground text-sm'>
                        {new Date(item.created_at).toLocaleString()}
                      </TableCell>
                      <TableCell className='text-right'>
                        <div className='inline-flex items-center gap-1'>
                          <Button
                            variant='ghost'
                            size='icon'
                            className='h-8 w-8'
                            onClick={() => openEdit(item)}
                            aria-label='Edit'
                          >
                            <Pencil className='h-4 w-4' />
                          </Button>
                          <Button
                            variant='ghost'
                            size='icon'
                            className='h-8 w-8'
                            onClick={() => deleteMutation.mutate(item.id)}
                            aria-label='Delete'
                          >
                            <Trash2 className='text-destructive h-4 w-4' />
                          </Button>
                        </div>
                      </TableCell>
                    </TableRow>
                  ))
                )}
              </TableBody>
            </Table>
          </div>
        </div>

        {totalPages > 1 ? (
          <div className='mt-4 flex items-center justify-between text-sm'>
            <span className='text-muted-foreground'>
              Page {page} of {totalPages} ({total} total)
            </span>
            <div className='flex gap-2'>
              <Button
                variant='outline'
                size='sm'
                disabled={page <= 1}
                onClick={() => setPage((p) => p - 1)}
              >
                Previous
              </Button>
              <Button
                variant='outline'
                size='sm'
                disabled={page >= totalPages}
                onClick={() => setPage((p) => p + 1)}
              >
                Next
              </Button>
            </div>
          </div>
        ) : null}
      </Main>

      <Dialog open={editorOpen} onOpenChange={setEditorOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{editingItem ? 'Edit Item' : 'New Item'}</DialogTitle>
            <DialogDescription>
              {editingItem
                ? 'Update item details below.'
                : 'Create a new item in the workspace.'}
            </DialogDescription>
          </DialogHeader>
          <form
            onSubmit={(e) => {
              e.preventDefault()
              saveMutation.mutate()
            }}
            className='space-y-4'
          >
            <div className='space-y-2'>
              <Label htmlFor='item-title'>Title</Label>
              <Input
                id='item-title'
                required
                value={formTitle}
                onChange={(e) => setFormTitle(e.target.value)}
              />
            </div>
            <div className='space-y-2'>
              <Label htmlFor='item-desc'>Description</Label>
              <Textarea
                id='item-desc'
                rows={3}
                value={formDescription}
                onChange={(e) => setFormDescription(e.target.value)}
              />
            </div>
            <div className='space-y-2'>
              <Label>Status</Label>
              <Select
                value={formStatus}
                onValueChange={(v) => setFormStatus(v as ItemStatus)}
              >
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value='draft'>Draft</SelectItem>
                  <SelectItem value='active'>Active</SelectItem>
                  <SelectItem value='archived'>Archived</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <DialogFooter>
              <Button
                type='button'
                variant='outline'
                onClick={() => setEditorOpen(false)}
              >
                Cancel
              </Button>
              <Button type='submit' disabled={saveMutation.isPending}>
                {saveMutation.isPending ? 'Saving...' : 'Save'}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  )
}
