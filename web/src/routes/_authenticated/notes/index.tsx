import { z } from 'zod'
import { createFileRoute } from '@tanstack/react-router'
import { Notes } from '@/features/notes'

export const Route = createFileRoute('/_authenticated/notes/')({
  validateSearch: z.object({ tab: z.enum(['notes', 'settings']).optional() }),
  component: function NotesPage() {
    const { tab } = Route.useSearch()
    return <Notes tab={tab} />
  },
})
