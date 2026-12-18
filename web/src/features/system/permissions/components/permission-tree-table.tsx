import { Fragment } from 'react'
import {
  ChevronDown,
  ChevronRight,
  KeyRound,
  MoreHorizontal,
  Pencil,
  Plus,
  Settings,
  Shield,
  Trash2,
  Users,
} from 'lucide-react'

const ICON_MAP: Record<string, React.ElementType> = {
  Settings,
  Users,
  Shield,
  KeyRound,
}
import { useTranslation } from 'react-i18next'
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
import { PermissionGuard } from '@/components/permission-guard'
import type { PermissionNode } from '../../api'

export function PermissionTreeRows({
  nodes,
  depth = 0,
  expanded,
  onToggleExpand,
  onAddChild,
  onEdit,
  onDelete,
}: {
  nodes: PermissionNode[]
  depth?: number
  expanded: Record<string, boolean>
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
        return (
          <Fragment key={node.id}>
            <TableRow>
              <TableCell>
                <div
                  className='flex items-center gap-1'
                  style={{ paddingLeft: `${depth * 20}px` }}
                >
                  {hasChildren ? (
                    <button
                      type='button'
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
                  {(() => {
                    const NodeIcon = node.icon ? ICON_MAP[node.icon] : undefined
                    return NodeIcon ? (
                      <NodeIcon className='h-4 w-4 shrink-0 text-muted-foreground' />
                    ) : null
                  })()}
                  <span className='font-medium'>{node.name}</span>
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
                  {t(`system.common.${node.status}`)}
                </Badge>
              </TableCell>
              <TableCell className='text-right'>
                <DropdownMenu modal={false}>
                  <DropdownMenuTrigger asChild>
                    <Button variant='ghost' className='h-8 w-8 p-0'>
                      <MoreHorizontal className='h-4 w-4' />
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align='end' className='w-[160px]'>
                    <PermissionGuard code='permission:create'>
                      <DropdownMenuItem onClick={() => onAddChild(node)}>
                        <Plus className='mr-2 h-4 w-4' />
                        {t('system.permissions.addChild')}
                      </DropdownMenuItem>
                    </PermissionGuard>
                    <PermissionGuard code='permission:update'>
                      <DropdownMenuItem onClick={() => onEdit(node)}>
                        <Pencil className='mr-2 h-4 w-4' />
                        {t('system.common.edit')}
                      </DropdownMenuItem>
                    </PermissionGuard>
                    <PermissionGuard code='permission:delete'>
                      <DropdownMenuSeparator />
                      <DropdownMenuItem
                        className='text-destructive focus:text-destructive'
                        onClick={() => onDelete(node)}
                      >
                        <Trash2 className='mr-2 h-4 w-4' />
                        {t('system.common.delete')}
                      </DropdownMenuItem>
                    </PermissionGuard>
                  </DropdownMenuContent>
                </DropdownMenu>
              </TableCell>
            </TableRow>
            {hasChildren && isExpanded && (
              <PermissionTreeRows
                nodes={node.children}
                depth={depth + 1}
                expanded={expanded}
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
