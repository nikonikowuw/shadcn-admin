import { createFileRoute } from '@tanstack/react-router'
import { SystemDictItemsPage } from '@/features/system/dicts/dict-items-page'

export const Route = createFileRoute('/_authenticated/system/dicts/$typeId')({
  component: function DictItemsRoute() {
    const { typeId } = Route.useParams()
    // Reset local filters, sorting, pagination, and dialogs when switching dictionary types in place.
    return <SystemDictItemsPage key={typeId} typeId={typeId} />
  },
})
