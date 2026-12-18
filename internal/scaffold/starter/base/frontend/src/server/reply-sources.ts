import { createServerFn } from '@tanstack/react-start'
import { z } from 'zod'
import { fetchAuthed, clearSessionOn401 } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

const sourceSchema = z.object({
  id: z.string(), kind: z.string(), question: z.string(), answer: z.string(),
  entryId: z.string().optional(), priceId: z.string().optional(), revision: z.number(),
  status: z.enum(['Draft', 'Approved', 'Stale', 'Archived']), content: z.string(), entryRevision: z.number().optional(), priceRevision: z.number().optional(),
})
const entriesSchema = z.array(z.object({ id: z.string(), name: z.string(), archived: z.boolean(), prices: z.array(z.object({ id: z.string(), variant: z.string() })) }))
const catalogSchema = z.object({ entries: entriesSchema })
export type ReplySource = z.infer<typeof sourceSchema>

export const loadReplySources = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }) => {
    const response = await fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/reply-sources`, method: 'GET' })
    if (clearSessionOn401(response, clearSessionCookies)) return { status: 'signed-out' as const }
    if (response.status === 403 || response.status === 404) return { status: 'denied' as const }
    if (!response.ok) throw new Error('Unable to load reply sources')
    const sources = z.array(sourceSchema).parse(await response.json())
    const catalog = await fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${data.workspaceId}/catalog/context`, method: 'GET' })
    if (clearSessionOn401(catalog, clearSessionCookies)) return { status: 'signed-out' as const }
    if (!catalog.ok && catalog.status !== 403 && catalog.status !== 404) throw new Error('Unable to load catalog facts')
    const entries = catalog.ok ? catalogSchema.parse(await catalog.json()).entries.filter((entry) => !entry.archived) : []
    return { status: 'ok' as const, sources, entries, csrf: context.csrfCookie ?? '' }
  })
