import { createFileRoute } from '@tanstack/react-router'
import { SystemDictItemsPage } from '@/features/system/dicts/dict-items-page'

export const Route = createFileRoute('/_authenticated/system/dicts/$typeId')({
  component: DictItemsRoute,
})

function DictItemsRoute() {
  const { typeId } = Route.useParams()
  return <SystemDictItemsPage typeId={typeId} />
}
