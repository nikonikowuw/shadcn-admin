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
import { usePermission } from '@/components/permission-guard'
import type { PermissionNode } from '../../api'

export function PermissionTreeRows({
  nodes,
  depth = 0,
  expanded,
  hasRowActions,
  onToggleExpand,
  onAddChild,
  onEdit,
  onDelete,
}: {
  nodes: PermissionNode[]
  depth?: number
  expanded: Record<string, boolean>
  hasRowActions: boolean
  onToggleExpand: (id: string) => void
  onAddChild: (parent: PermissionNode) => void
  onEdit: (node: PermissionNode) => void
  onDelete: (node: PermissionNode) => void
}) {
  const { t } = useTranslation()
  const canCreate = usePermission('permission:create')
  const canUpdate = usePermission('permission:update')
  const canDelete = usePermission('permission:delete')

  return (
    <>
      {nodes.map((node) => {
        const hasChildren = node.children.length > 0
        const isExpanded = expanded[node.id] ?? true
        const showDelete = canDelete && !node.is_system
        const hasNodeActions = canCreate || canUpdate || showDelete
        const NodeIcon = node.icon ? MENU_ICON_MAP[node.icon] : undefined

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
                          ? t('system.permissions.collapse')
                          : t('system.permissions.expand')
                      }
                      onClick={() => onToggleExpand(node.id)}
                      className='rounded p-0.5 hover:bg-muted'
                    >
                      {isExpanded ? (
                        <ChevronDown className='h-4 w-4' />
                      ) : (
                        <ChevronRight className='h-4 w-4' />
                      )}
                    </button>
                  ) : (
                    <span className='inline-block w-5' />
                  )}
                  {NodeIcon && (
                    <NodeIcon className='h-4 w-4 shrink-0 text-muted-foreground' />
                  )}
                  <span className='font-medium'>{node.name}</span>
                  {node.is_system && (
                    <Badge variant='outline' className='text-xs'>
                      {t('system.permissions.systemBadge')}
                    </Badge>
                  )}
                </div>
              </TableCell>
              <TableCell className='font-mono text-xs'>{node.code}</TableCell>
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
              <TableCell className='font-mono text-xs text-muted-foreground'>
                {node.path || '-'}
              </TableCell>
              <TableCell>{node.sort_order}</TableCell>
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
                          <MoreHorizontal className='h-4 w-4' />
                          <span className='sr-only'>
                            {t('system.common.actions')}
                          </span>
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align='end' className='w-[160px]'>
                        {canCreate && (
                          <DropdownMenuItem onClick={() => onAddChild(node)}>
                            <Plus className='mr-2 h-4 w-4' />
                            {t('system.permissions.addChild')}
                          </DropdownMenuItem>
                        )}
                        {canUpdate && (
                          <DropdownMenuItem onClick={() => onEdit(node)}>
                            <Pencil className='mr-2 h-4 w-4' />
                            {t('system.common.edit')}
                          </DropdownMenuItem>
                        )}
                        {showDelete && (
                          <>
                            {(canCreate || canUpdate) && (
                              <DropdownMenuSeparator />
                            )}
                            <DropdownMenuItem
                              disabled={hasChildren}
                              className='text-destructive focus:text-destructive'
                              onClick={() => onDelete(node)}
                            >
                              <Trash2 className='mr-2 h-4 w-4' />
                              {t('system.common.delete')}
                            </DropdownMenuItem>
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
