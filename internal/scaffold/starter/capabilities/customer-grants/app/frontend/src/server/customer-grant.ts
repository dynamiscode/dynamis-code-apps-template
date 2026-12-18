import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { createElement, type ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { CustomerGrantAccepted, CustomerGrantDocument, CustomerGrantFailure, CustomerGrantIssued, CustomerGrantReview } from '../components/CustomerGrantResponse'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import { csrfCookieName, privateUIFetch, publicOrigin, sessionCookieName } from './private-ui'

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

const headers = { 'Cache-Control': 'private, no-store', 'Content-Type': 'text/html; charset=utf-8', 'Referrer-Policy': 'same-origin', 'X-Content-Type-Options': 'nosniff', 'Content-Security-Policy': "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'" }
const page = (title: string, body: ReactNode, status = 200) => new Response(`<!doctype html>${renderToStaticMarkup(createElement(CustomerGrantDocument, { title, children: body }))}`, { status, headers })
const failure = (back: string) => page('Customer access', createElement(CustomerGrantFailure, { back }), 400)

export const handleCustomerGrantForm = createServerOnlyFn(async (request: Request, workspaceId?: string, clientId?: string): Promise<Response> => {
  const cookies = getCookies()
  const staff = Boolean(workspaceId && clientId)
  const back = staff ? `/workspaces/${encodeURIComponent(workspaceId!)}/clients/${encodeURIComponent(clientId!)}` : '/customer-grants'
  if (!cookies[sessionCookieName]) return new Response(null, { status: 303, headers: { ...headers, Location: `/login?return_to=${encodeURIComponent(back)}` } })
  if (!publicOrigin || request.headers.get('origin') !== publicOrigin) return failure(back)
  let form: FormData
  try { form = await request.formData() } catch { return failure(back) }
  const text = (name: string) => { const value = form.get(name); return typeof value === 'string' ? value : '' }
  const csrf = text('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return failure(back)
  const operation = text('operation').replace(/^customer-grant-/, '')
  if (staff ? !['issue', 'revoke'].includes(operation) : !['review', 'accept'].includes(operation)) return failure(back)
  if (operation === 'revoke' && text('confirm') !== 'yes') return failure(back)
  const code = text('code').trim()
  const evidence = text('evidence').trim()
  if ((operation === 'issue' && !evidence) || (!staff && !code)) return failure(back)
  const path = staff ? `/_internal/ui/v1/workspaces/${encodeURIComponent(workspaceId!)}/clients/${encodeURIComponent(clientId!)}/customer-grant/${operation}` : `/_internal/ui/v1/customer-grants/${operation}`
  let response: Response
  try {
    response = await privateUIFetch({ path, method: 'POST', session: cookies[sessionCookieName], csrf, origin: request.headers.get('origin') ?? undefined, requestId: getRequestHeader('x-request-id'), body: JSON.stringify(staff ? (operation === 'issue' ? { evidence } : {}) : { code }) })
  } catch { return failure(back) }
  if (!response.ok) return failure(back)
  if (operation === 'revoke') return new Response(null, { status: 303, headers: { ...headers, Location: back } })
  if (operation === 'issue') {
    const result: { code: string; expiresAt: string } = await response.json()
    return page('Customer invitation', createElement(CustomerGrantIssued, { code: result.code, back }))
  }
  if (operation === 'accept') return page('Customer access', createElement(CustomerGrantAccepted))
  const result: { workspaceName: string; clientName: string; email: string } = await response.json()
  return page('Review customer access', createElement(CustomerGrantReview, { ...result, csrf, code }))
})
