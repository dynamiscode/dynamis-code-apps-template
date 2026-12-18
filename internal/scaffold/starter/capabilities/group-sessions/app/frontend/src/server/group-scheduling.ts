import { createServerFn } from '@tanstack/react-start'
import { z } from 'zod'
import { loadAuthedGet } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

const rosterSchema = z.object({ reservations: z.array(z.object({ clientId: z.string(), clientName: z.string(), status: z.string() })) })

export type GroupRosterResult =
  | { status: 'ok'; reservations: z.infer<typeof rosterSchema>['reservations'] }
  | { status: 'signed-out' | 'denied' | 'unavailable' }

export const loadGroupRoster = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; bookingId: string }) => input)
  .handler(async ({ data, context }): Promise<GroupRosterResult> => {
    const result = await loadAuthedGet<unknown, false, { status: 'unavailable' }>(context, {
      path: `/_internal/ui/v1/workspaces/${data.workspaceId}/scheduling/group-sessions/${encodeURIComponent(data.bookingId)}/roster`,
      deniedStatuses: [403],
      mapStatus: (status) => status === 404 ? { status: 'unavailable' } : null,
      errorMessage: 'Unable to load reservations',
    }, { onUnauthorized: () => clearSessionCookies() })
    if (result.status !== 'ok') return result
    const parsed = rosterSchema.safeParse(result.data)
    return parsed.success ? { status: 'ok' as const, reservations: parsed.data.reservations } : { status: 'unavailable' as const }
  })

