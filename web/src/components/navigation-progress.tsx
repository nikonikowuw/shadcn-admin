import { useRouterState } from '@tanstack/react-router'

export function NavigationProgress() {
  const isPending = useRouterState({ select: (s) => s.status === 'pending' })
  if (!isPending) return null

  return (
    <div
      aria-hidden='true'
      className='pointer-events-none fixed inset-x-0 top-0 z-50 h-0.5 animate-pulse bg-muted-foreground'
    />
  )
}
