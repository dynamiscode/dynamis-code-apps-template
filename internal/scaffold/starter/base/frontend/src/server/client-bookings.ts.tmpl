import { createServerFn } from '@tanstack/react-start'
import { sessionMiddleware } from './middleware'
import { loadAuthedGet } from './private-ui'
import { clearSessionCookies } from './session'

type Booking = { id: string; resourceId: string; entryName?: string; start: string; end: string; status: string; resourceName: string }
export type ClientBookingPage = { bookings: Booking[]; hasNext: boolean }

export const loadClientBookings = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; clientId: string; period: 'upcoming' | 'past'; page: number; limit: number }) => input)
  .handler(async ({ data, context }) => loadAuthedGet<ClientBookingPage, true>(context, {
    path: `/_internal/ui/v1/workspaces/${data.workspaceId}/scheduling/clients/${encodeURIComponent(data.clientId)}/bookings?${new URLSearchParams({ period: data.period, page: String(data.page), limit: String(data.limit) })}`,
    deniedStatuses: [403],
    mapNotFound: true,
    errorMessage: 'Unable to load bookings',
  }, { onUnauthorized: () => clearSessionCookies() }))
