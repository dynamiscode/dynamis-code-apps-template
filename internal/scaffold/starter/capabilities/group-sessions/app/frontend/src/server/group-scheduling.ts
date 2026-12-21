import { createServerFn } from '@tanstack/react-start'
import { z } from 'zod'
import { loadAuthedGet, mutateAuthed } from './private-ui'
import type { MutationOutcome } from './private-ui-types'
import type { GroupSessionMovePreview, GroupSessionMoveRequest, GroupSessionMoveResult, GroupSessionMoveReviewRequest } from './private-ui-types'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

const eventSchema = z.object({ id: z.string(), status: z.enum(['attended', 'absent']), reason: z.string(), actorUserId: z.string().optional(), createdAt: z.string() })
const reservationSchema = z.object({
  id: z.string(), clientId: z.string(), clientName: z.string(), status: z.string(),
  courtesyState: z.enum(['none', 'held', 'released', 'used']),
  attendance: z.enum(['', 'attended', 'absent']),
  attendanceEvents: z.array(eventSchema),
})
const rosterSchema = z.object({ reservations: z.array(reservationSchema), canAttend: z.boolean(), canCorrect: z.boolean() })

export type GroupRosterReservation = z.infer<typeof reservationSchema>

export type GroupRosterResult =
  | { status: 'ok'; reservations: z.infer<typeof rosterSchema>['reservations']; canAttend: boolean; canCorrect: boolean }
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
    return parsed.success ? { status: 'ok' as const, reservations: parsed.data.reservations, canAttend: parsed.data.canAttend, canCorrect: parsed.data.canCorrect } : { status: 'unavailable' as const }
  })

const movePath = (workspaceId: number, bookingId: string) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/scheduling/group-sessions/${encodeURIComponent(bookingId)}/move`

export type GroupSessionMoveOutcome<T> = MutationOutcome<T>

export const previewGroupSessionMove = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; bookingId: string; csrf: string; body: GroupSessionMoveReviewRequest }) => input)
  .handler(async ({ data, context }): Promise<GroupSessionMoveOutcome<GroupSessionMovePreview>> =>
    mutateAuthed<GroupSessionMovePreview>(context, {
      path: `${movePath(data.workspaceId, data.bookingId)}-review`,
      csrf: data.csrf,
      body: {
        resourceId: data.body.resourceId,
        start: data.body.start,
        offset: data.body.offset ?? '',
        expectedVersion: data.body.expectedVersion,
      },
    }, { onUnauthorized: () => clearSessionCookies() }),
  )

export const moveGroupSession = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; bookingId: string; csrf: string; body: GroupSessionMoveRequest }) => input)
  .handler(async ({ data, context }): Promise<GroupSessionMoveOutcome<GroupSessionMoveResult>> =>
    mutateAuthed<GroupSessionMoveResult>(context, {
      path: movePath(data.workspaceId, data.bookingId),
      csrf: data.csrf,
      body: {
        resourceId: data.body.resourceId,
        start: data.body.start,
        offset: data.body.offset ?? '',
        expectedVersion: data.body.expectedVersion,
        idempotencyKey: data.body.idempotencyKey,
      },
    }, { onUnauthorized: () => clearSessionCookies() }),
  )
