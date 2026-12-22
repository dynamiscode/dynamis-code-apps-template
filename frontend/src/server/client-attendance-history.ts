import { z } from 'zod'
import { privateUIFetch } from './private-ui'

const historySchema = z.object({ history: z.array(z.object({
  reservationId: z.string(), bookingId: z.string(), startsAt: z.string(), timeZone: z.string(), attendance: z.string(),
  events: z.array(z.object({ id: z.string(), status: z.string(), reason: z.string(), actorUserId: z.string().optional(), createdAt: z.string() })),
})) })

export type ClientAttendanceHistory = z.infer<typeof historySchema>['history']

export async function readClientAttendanceHistory(workspaceId: number, clientId: string, session: string | undefined, requestId: string | undefined) {
  const response = await privateUIFetch({ path: `/_internal/ui/v1/workspaces/${workspaceId}/clients/${encodeURIComponent(clientId)}/attendance-history`, method: 'GET', session, requestId })
  if (response.status === 403 || response.status === 404) return null
  if (!response.ok) throw new Error('Unable to load attendance history')
  return historySchema.parse(await response.json()).history
}
