import { Fragment } from 'react'
import { ChevronDown, ChevronRight, Pencil, Plus, Trash2 } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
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
                  <span className='font-medium'>{node.name}</span>
                </div>
              </TableCell>
              <TableCell className='font-mono text-xs'>{node.code}</TableCell>
              <TableCell>
                <Badge variant='outline'>{node.type}</Badge>
              </TableCell>
              <TableCell className='font-mono text-xs text-muted-foreground'>
                {node.path || '-'}
              </TableCell>
              <TableCell>{node.sort_order}</TableCell>
              <TableCell>
                <Badge
                  variant={node.status === 'active' ? 'default' : 'secondary'}
                >
                  {node.status}
                </Badge>
              </TableCell>
              <TableCell className='text-right'>
                <div className='flex justify-end gap-1'>
                  <PermissionGuard code='permission:create'>
                    <Button
                      variant='ghost'
                      size='sm'
                      onClick={() => onAddChild(node)}
                      title='Add Child'
                    >
                      <Plus className='h-4 w-4' />
                    </Button>
                  </PermissionGuard>
                  <PermissionGuard code='permission:update'>
                    <Button
                      variant='ghost'
                      size='sm'
                      onClick={() => onEdit(node)}
                      title='Edit'
                    >
                      <Pencil className='h-4 w-4' />
                    </Button>
                  </PermissionGuard>
                  <PermissionGuard code='permission:delete'>
                    <Button
                      variant='ghost'
                      size='sm'
                      onClick={() => onDelete(node)}
                      title='Delete'
                    >
                      <Trash2 className='h-4 w-4 text-destructive' />
                    </Button>
                  </PermissionGuard>
                </div>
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
