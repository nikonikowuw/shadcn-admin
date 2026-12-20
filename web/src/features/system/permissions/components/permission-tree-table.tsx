import { Fragment } from 'react'
import {
  ChevronDown,
  ChevronRight,
  MoreHorizontal,
  Pencil,
  Plus,
  Trash2,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { MENU_ICON_MAP } from '@/lib/menu-icons'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { TableCell, TableRow } from '@/components/ui/table'
import type { PermissionNode } from '../../api'

export function PermissionTreeRows({
  nodes,
  depth = 0,
  expanded,
  canCreate,
  canUpdate,
  canDelete,
  hasRowActions,
  onToggleExpand,
  onAddChild,
  onEdit,
  onDelete,
}: {
  nodes: PermissionNode[]
  depth?: number
  expanded: Record<string, boolean>
  canCreate: boolean
  canUpdate: boolean
  canDelete: boolean
  hasRowActions: boolean
  onToggleExpand: (id: string) => void
  onAddChild: (parent: PermissionNode) => void
  onEdit: (node: PermissionNode) => void
  onDelete: (node: PermissionNode) => void
}) {
  const { t } = useTranslation()

  return (
    <>
      {nodes.map((node) => {
        const hasChildren = node.children.length > 0
        const isExpanded = expanded[node.id] ?? true
        const showDelete = canDelete && !node.is_system
        const hasNodeActions = canCreate || canUpdate || showDelete
        const NodeIcon = node.icon ? MENU_ICON_MAP[node.icon] : undefined
        const deleteHintId = `perm-delete-hint-${node.id}`

        return (
          <Fragment key={node.id}>
            <TableRow>
              <TableCell>
                <div
                  className='flex items-center gap-1.5'
                  style={{ paddingInlineStart: `${depth * 20}px` }}
                >
                  {hasChildren ? (
                    <button
                      type='button'
                      aria-expanded={isExpanded}
                      aria-label={
                        isExpanded
                          ? t('system.permissions.collapseNode', {
                              name: node.name,
                            })
                          : t('system.permissions.expandNode', {
                              name: node.name,
                            })
                      }
                      onClick={() => onToggleExpand(node.id)}
                      className='inline-flex size-6 shrink-0 items-center justify-center rounded text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none'
                    >
                      {isExpanded ? (
                        <ChevronDown aria-hidden='true' className='h-4 w-4' />
                      ) : (
                        <ChevronRight aria-hidden='true' className='h-4 w-4' />
                      )}
                    </button>
                  ) : (
                    <span
                      aria-hidden='true'
                      className='inline-block size-6 shrink-0'
                    />
                  )}
                  {NodeIcon && (
                    <NodeIcon
                      aria-hidden='true'
                      className='h-4 w-4 shrink-0 text-muted-foreground'
                    />
                  )}
                  <span className='font-medium'>{node.name}</span>
                  {node.is_system && (
                    <Badge variant='outline' className='text-xs'>
                      {t('system.permissions.systemBadge')}
                    </Badge>
                  )}
                </div>
              </TableCell>
              <TableCell>
                <code className='rounded bg-muted px-1.5 py-0.5 font-mono text-xs text-foreground'>
                  {node.code}
                </code>
              </TableCell>
              <TableCell>
                <Badge
                  variant='outline'
                  className={
                    node.type === 'menu'
                      ? 'border-emerald-200 bg-emerald-50 text-emerald-700 dark:border-emerald-800 dark:bg-emerald-950 dark:text-emerald-300'
                      : node.type === 'button'
                        ? 'border-sky-200 bg-sky-50 text-sky-700 dark:border-sky-800 dark:bg-sky-950 dark:text-sky-300'
                        : 'border-violet-200 bg-violet-50 text-violet-700 dark:border-violet-800 dark:bg-violet-950 dark:text-violet-300'
                  }
                >
                  {t(`system.permissions.types.${node.type}`, {
                    defaultValue: node.type,
                  })}
                </Badge>
              </TableCell>
              <TableCell
                className='max-w-[220px] truncate font-mono text-xs text-muted-foreground'
                title={node.path || undefined}
              >
                {node.path || '—'}
              </TableCell>
              <TableCell className='tabular-nums'>{node.sort_order}</TableCell>
              <TableCell>
                <Badge
                  variant={node.status === 'active' ? 'default' : 'secondary'}
                >
                  {t(`system.common.${node.status}`, {
                    defaultValue: node.status,
                  })}
                </Badge>
              </TableCell>
              {hasRowActions && (
                <TableCell className='text-end'>
                  {hasNodeActions && (
                    <DropdownMenu modal={false}>
                      <DropdownMenuTrigger asChild>
                        <Button variant='ghost' className='h-8 w-8 p-0'>
                          <MoreHorizontal
                            aria-hidden='true'
                            className='h-4 w-4'
                          />
                          <span className='sr-only'>
                            {t('system.permissions.actionsFor', {
                              name: node.name,
                            })}
                          </span>
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align='end' className='w-[190px]'>
                        {canCreate && (
                          <DropdownMenuItem onClick={() => onAddChild(node)}>
                            <Plus aria-hidden='true' className='h-4 w-4' />
                            {t('system.permissions.addChild')}
                          </DropdownMenuItem>
                        )}
                        {canUpdate && (
                          <DropdownMenuItem onClick={() => onEdit(node)}>
                            <Pencil aria-hidden='true' className='h-4 w-4' />
                            {t('system.common.edit')}
                          </DropdownMenuItem>
                        )}
                        {showDelete && (
                          <>
                            {(canCreate || canUpdate) && (
                              <DropdownMenuSeparator />
                            )}
                            <DropdownMenuItem
                              variant='destructive'
                              disabled={hasChildren}
                              aria-describedby={
                                hasChildren ? deleteHintId : undefined
                              }
                              onClick={() => onDelete(node)}
                            >
                              <Trash2 aria-hidden='true' className='h-4 w-4' />
                              {t('system.common.delete')}
                            </DropdownMenuItem>
                            {hasChildren && (
                              <p
                                id={deleteHintId}
                                className='px-2 py-1 text-xs text-muted-foreground'
                              >
                                {t('system.permissions.deleteHasChildrenHint')}
                              </p>
                            )}
                          </>
                        )}
                      </DropdownMenuContent>
                    </DropdownMenu>
                  )}
                </TableCell>
              )}
            </TableRow>
            {hasChildren && isExpanded && (
              <PermissionTreeRows
                nodes={node.children}
                depth={depth + 1}
                expanded={expanded}
                canCreate={canCreate}
                canUpdate={canUpdate}
                canDelete={canDelete}
                hasRowActions={hasRowActions}
                onToggleExpand={onToggleExpand}
                onAddChild={onAddChild}
                onEdit={onEdit}
                onDelete={onDelete}
              />
            )}
          </Fragment>
        )
      })}
    </>
  )
}
