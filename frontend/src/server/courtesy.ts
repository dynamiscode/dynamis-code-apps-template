import { z } from 'zod'
import { privateUIFetch } from './private-ui'

const eligibility = z.object({ status: z.enum(['available', 'reserved', 'used']), bookingId: z.string().optional() })

export async function readCourtesy(workspaceId: number, clientId: string, session: string | undefined, requestId: string | undefined) {
  const response = await privateUIFetch({ path: `/_internal/ui/v1/workspaces/${workspaceId}/clients/${encodeURIComponent(clientId)}/courtesy`, method: 'GET', session, requestId })
  if (response.status === 403 || response.status === 404) return null
  if (!response.ok) throw new Error('Unable to load complimentary session')
  return eligibility.parse(await response.json())
}
