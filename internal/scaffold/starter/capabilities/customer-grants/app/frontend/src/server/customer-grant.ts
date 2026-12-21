import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import { csrfCookieName, privateUIFetch, publicOrigin, readProblem, sessionCookieName } from './private-ui'
import type { Problem } from './private-ui-types'

export type CustomerGrant = { email: string; status: 'none' | 'pending' | 'accepted' | 'expired' | 'revoked'; canManage: boolean }

export async function readCustomerGrant(workspaceId: number, clientId: string, session: string | undefined, requestId: string | undefined): Promise<CustomerGrant | null> {
  const response = await privateUIFetch({ path: `/_internal/ui/v1/workspaces/${workspaceId}/clients/${encodeURIComponent(clientId)}/customer-grant`, method: 'GET', session, requestId })
  if (response.status === 403 || response.status === 404) return null
  if (!response.ok) throw new Error('Unable to load customer access')
  return response.json() as Promise<CustomerGrant>
}

export const loadCustomerGrantPage = createServerFn({ method: 'GET' }).handler(() => {
  setResponseHeader('Cache-Control', 'private, no-store')
  const cookies = getCookies()
  return { signedIn: Boolean(cookies[sessionCookieName]), csrf: cookies[csrfCookieName] ?? '' }
})

export type CustomerGrantOutcome = {
  status: number
  invitation: { code: string; expiresAt: string } | null
  review: { workspaceName: string; clientName: string; email: string } | null
  problem: Problem | null
}

type Guard = { session: string; csrf: string } | { status: number; invitation: null; review: null; problem: Problem | null }

function guard(csrf: string): Guard {
  const cookies = getCookies()
  const session = cookies[sessionCookieName]
  if (!session) return { status: 401, invitation: null, review: null, problem: null }
  const origin = getRequestHeader('origin')
  if (!publicOrigin || origin !== publicOrigin || !csrf || csrf !== cookies[csrfCookieName]) {
    return { status: 403, invitation: null, review: null, problem: null }
  }
  return { session, csrf }
}

async function postGrant(path: string, session: string, csrf: string, body: Record<string, unknown>): Promise<Response | undefined> {
  return privateUIFetch({
    path,
    method: 'POST',
    session,
    csrf,
    origin: getRequestHeader('origin') ?? undefined,
    requestId: getRequestHeader('x-request-id'),
    body: JSON.stringify(body),
  }).catch(() => undefined)
}

export const mutateStaffCustomerGrant = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; clientId: string; csrf: string; operation: 'issue' | 'revoke'; evidence?: string; confirm?: string }) => input)
  .handler(async ({ data }): Promise<CustomerGrantOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const checked = guard(data.csrf)
    if ('status' in checked) return checked
    const evidence = (data.evidence ?? '').trim()
    if ((data.operation === 'issue' && !evidence) || (data.operation === 'revoke' && data.confirm !== 'yes')) {
      return { status: 422, invitation: null, review: null, problem: null }
    }
    const response = await postGrant(
      `/_internal/ui/v1/workspaces/${data.workspaceId}/clients/${encodeURIComponent(data.clientId)}/customer-grant/${data.operation}`,
      checked.session,
      checked.csrf,
      data.operation === 'issue' ? { evidence } : {},
    )
    if (!response) return { status: 502, invitation: null, review: null, problem: null }
    if (!response.ok) return { status: response.status, invitation: null, review: null, problem: await readProblem(response).catch(() => null) ?? null }
    if (data.operation === 'issue') {
      const result = await response.json() as { code?: unknown; expiresAt?: unknown }
      if (typeof result.code !== 'string' || typeof result.expiresAt !== 'string') {
        return { status: 502, invitation: null, review: null, problem: null }
      }
      return { status: response.status, invitation: { code: result.code, expiresAt: result.expiresAt }, review: null, problem: null }
    }
    return { status: response.status, invitation: null, review: null, problem: null }
  })

export const reviewCustomerGrant = createServerFn({ method: 'POST' })
  .validator((input: { csrf: string; code: string }) => input)
  .handler(async ({ data }): Promise<CustomerGrantOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const checked = guard(data.csrf)
    if ('status' in checked) return checked
    const code = data.code.trim()
    if (!code) return { status: 422, invitation: null, review: null, problem: null }
    const response = await postGrant('/_internal/ui/v1/customer-grants/review', checked.session, checked.csrf, { code })
    if (!response) return { status: 502, invitation: null, review: null, problem: null }
    if (!response.ok) return { status: response.status, invitation: null, review: null, problem: await readProblem(response).catch(() => null) ?? null }
    const result = await response.json() as { workspaceName?: unknown; clientName?: unknown; email?: unknown }
    if (typeof result.workspaceName !== 'string' || typeof result.clientName !== 'string' || typeof result.email !== 'string') {
      return { status: 502, invitation: null, review: null, problem: null }
    }
    return { status: response.status, invitation: null, review: { workspaceName: result.workspaceName, clientName: result.clientName, email: result.email }, problem: null }
  })

export const acceptCustomerGrant = createServerFn({ method: 'POST' })
  .validator((input: { csrf: string; code: string }) => input)
  .handler(async ({ data }): Promise<CustomerGrantOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const checked = guard(data.csrf)
    if ('status' in checked) return checked
    const code = data.code.trim()
    if (!code) return { status: 422, invitation: null, review: null, problem: null }
    const response = await postGrant('/_internal/ui/v1/customer-grants/accept', checked.session, checked.csrf, { code })
    if (!response) return { status: 502, invitation: null, review: null, problem: null }
    if (!response.ok) return { status: response.status, invitation: null, review: null, problem: await readProblem(response).catch(() => null) ?? null }
    return { status: response.status, invitation: null, review: null, problem: null }
  })
