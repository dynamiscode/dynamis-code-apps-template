import { queryOptions } from '@tanstack/react-query'
import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { IntakeValidationProblem, Problem, PublicIntakeStatus, PublicIntakeSubmitRequest } from './private-ui-types'
import { loadTokenPeek, privateUIFetch, publicOrigin, readProblem } from './private-ui'
import { consumePublicLimit } from './public-limit'

// The intake token is a credential-like identifier: it travels only in the
// JSON body between this server and Go, never in a URL query, log line, or
// page data. The route reads it from its own path params in the component.
// Both functions are POST so client-side navigation also keeps the token in
// the body, and checking never disables the link.
export const loadPublicIntake = createServerFn({ method: 'POST' })
  .validator((input: { token: string }) => input)
  .handler(async ({ data }): Promise<PublicIntakeStatus & { requestKey: string }> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const limit = await consumePublicLimit({ route: 'intake-page', target: data.token.length <= 256 ? data.token : 'invalid' })
    if (!limit.allowed) return { available: false, requestKey: crypto.randomUUID() }
    const status = await loadTokenPeek<PublicIntakeStatus>({
      path: '/_internal/ui/v1/intake/check',
      token: data.token,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      errorMessage: 'Unable to load the form',
    })
    return { ...status, requestKey: crypto.randomUUID() }
  })

// QUERY-07/14: shared key+fn for loader prefetch and component useQuery.
// Pure peek (Go PublicForm is SELECT-only; never consumes/rotates), so
// hydration refetch is safe. Key excludes the token: the route renders
// exactly one token (its path param, already in SSR/client params),
// staleTime 0 forces a refetch per navigation, and a raw/hash key would
// serialize credential-derived bytes into the dehydrated payload for no
// identity benefit.
export function publicIntakeOptions(token: string) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['public-intake-check'] as const,
    queryFn: () => loadPublicIntake({ data: { token } }),
  })
}

export type IntakeFieldErrors = {
  name?: string
  phone?: string
  email?: string
  notes?: string
  consent?: string
}

export type SubmitPublicIntakeOutcome =
  | { outcome: 'submitted' }
  | { outcome: 'unavailable' }
  | { outcome: 'invalid'; detail: string; fields: IntakeFieldErrors }
  | { outcome: 'capacity'; detail: string }
  | { outcome: 'error'; detail: string | undefined }

export const submitPublicIntake = createServerFn({ method: 'POST' })
  .validator((input: PublicIntakeSubmitRequest) => input)
  .handler(async ({ data }): Promise<SubmitPublicIntakeOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const limit = await consumePublicLimit({ route: 'intake-submit', target: data.token.length <= 256 ? data.token : 'invalid' })
    if (!limit.allowed) return { outcome: 'error', detail: 'Too many requests. Please try again later.' }
    // Direct privateUIFetch (not fetchAuthed): unauthenticated submit carries no session/CSRF pair.
    const response = await privateUIFetch({
      path: '/_internal/ui/v1/intake/submit',
      method: 'POST',
      unauthenticated: true,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify({
        token: data.token,
        name: data.name,
        phone: data.phone ?? '',
        email: data.email ?? '',
        notes: data.notes ?? '',
        consent: data.consent,
        website: data.website ?? '',
        entryId: data.entryId,
        priceId: data.priceId,
        entryRevision: data.entryRevision,
        priceRevision: data.priceRevision,
        requestKey: data.requestKey,
      }),
    })
    if (response.ok) {
      return { outcome: 'submitted' }
    }
    if (response.status === 422) {
      const problem = (await response.json().catch(() => undefined)) as IntakeValidationProblem | undefined
      return {
        outcome: 'invalid',
        detail: problem?.detail ?? 'Check your name, contact details, notes and consent, then try again.',
        fields: (problem?.fields ?? {}) as IntakeFieldErrors,
      }
    }
    const problem = (await response.json().catch(() => undefined)) as Problem | undefined
    switch (problem?.code) {
      case 'intake-unavailable':
        return { outcome: 'unavailable' }
      case 'intake-capacity':
        return { outcome: 'capacity', detail: problem.detail }
      case 'intake-invalid':
        return {
          outcome: 'invalid',
          detail: problem.detail,
          fields: {},
        }
      default:
        return { outcome: 'error', detail: problem?.detail }
    }
  })

const escapeHTML = (value: string) => value.replace(/[&<>"']/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[character] ?? character)

// Ordinary POST (not a serverFn) so the public intake form works with
// JavaScript disabled. The token stays in the JSON body to Go, never in a
// query string. Validation failures re-render the form with drafts and
// per-field errors preserved.
export const handlePublicIntakeNative = createServerOnlyFn(async (request: Request, token: string): Promise<Response> => {
  const headers = { 'Cache-Control': 'private, no-store', 'Referrer-Policy': 'no-referrer' }
  const page = (body: string, status: number) => new Response(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Contact us</title></head><body><main>${body}</main></body></html>`, { status, headers: { ...headers, 'Content-Type': 'text/html; charset=utf-8' } })
  const requestOrigin = request.headers.get('origin')
  if (!publicOrigin || (requestOrigin !== null && requestOrigin !== publicOrigin)) return new Response('Forbidden', { status: 403, headers })
  const limit = await consumePublicLimit({ route: 'intake-submit', target: token.length <= 256 ? token : 'invalid' })
  if (!limit.allowed) return page(`<h1>Contact us</h1><p role="alert">Too many requests. Please try again later.</p>`, limit.failClosed ? 503 : 429)
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid form', { status: 400, headers }) }
  const text = (key: string) => { const value = form.get(key); return typeof value === 'string' ? value : '' }
  const origin = requestOrigin ?? publicOrigin
  const requestId = request.headers.get('x-request-id') ?? undefined
  // Direct privateUIFetch (not fetchAuthed): unauthenticated peek carries no session/CSRF pair.
  const check = await privateUIFetch({ path: '/_internal/ui/v1/intake/check', method: 'POST', unauthenticated: true, origin, requestId, body: JSON.stringify({ token }) }).catch(() => undefined)
  const status = (check?.ok ? await check.json().catch(() => null) : null) as PublicIntakeStatus | null
  const values = { name: text('name'), phone: text('phone'), email: text('email'), notes: text('notes'), website: text('website'), consent: text('consent') === 'on' }
  const entryId = Number(text('entryId')), priceId = Number(text('priceId')), entryRevision = Number(text('entryRevision')), priceRevision = Number(text('priceRevision')), requestKey = text('requestKey')
  const selected = status?.offerings?.find((offering) => offering.entryId === entryId && offering.priceId === priceId)
  const hasSelection = text('entryId') !== '' || text('priceId') !== ''
  // Direct privateUIFetch (not fetchAuthed): unauthenticated submit carries no session/CSRF pair.
  const response = status?.available && (!hasSelection || selected) ? await privateUIFetch({
    path: '/_internal/ui/v1/intake/submit', method: 'POST', unauthenticated: true, origin, requestId,
    body: JSON.stringify({ token, name: values.name, phone: values.phone, email: values.email, notes: values.notes, consent: values.consent, website: values.website, ...(hasSelection ? { entryId, priceId, entryRevision, priceRevision, requestKey } : {}) }),
  }).catch(() => undefined) : undefined
  if (response?.ok) return page(`<h1>Thank you. Your message has been received.</h1>`, 200)
  let fields: IntakeFieldErrors = {}
  let detail = 'Unable to send your message. Please try again.'
  let unavailableForm = false
  if (response?.status === 422) {
    const problem = (await response.json().catch(() => undefined)) as IntakeValidationProblem | undefined
    detail = problem?.detail ?? 'Check your name, contact details, notes and consent, then try again.'
    fields = (problem?.fields ?? {}) as IntakeFieldErrors
  } else if (response) {
    const problem = (await response.json().catch(() => undefined)) as Problem | undefined
    if (problem?.code === 'intake-unavailable') unavailableForm = true
    else if (problem?.code === 'intake-capacity' || problem?.code === 'intake-invalid') detail = problem.detail
    else if (problem?.detail) detail = problem.detail
  }
  if (unavailableForm || !status?.available || (hasSelection && !selected)) detail = 'This offering or form is no longer available. Copy your draft and contact the organization.'
  const fieldError = (name: keyof IntakeFieldErrors) => fields[name] ? `<span>${escapeHTML(fields[name] ?? '')}</span>` : ''
  const input = (name: string, label: string, value: string, extra = '') => `<p><label>${label} <input name="${name}" value="${escapeHTML(value)}" ${extra}></label>${fieldError(name as keyof IntakeFieldErrors)}</p>`
  const action = `/intake/${encodeURIComponent(token)}`
  const selectedDescription = selected ? `<p>${escapeHTML(selected.name)} — ${escapeHTML(selected.variant)}: ${escapeHTML(selected.mode === 'manual' ? 'Price on request' : `${selected.amount ?? 'Unavailable'} ${selected.currency}`)} ${escapeHTML(selected.eligibility)}</p><p>This request is not a purchase.</p>` : hasSelection ? `<p>Selected offering: ${escapeHTML(text('offeringName'))}</p>` : ''
  const hiddenSelection = hasSelection ? `<input type="hidden" name="entryId" value="${escapeHTML(text('entryId'))}"><input type="hidden" name="priceId" value="${escapeHTML(text('priceId'))}"><input type="hidden" name="entryRevision" value="${escapeHTML(text('entryRevision'))}"><input type="hidden" name="priceRevision" value="${escapeHTML(text('priceRevision'))}"><input type="hidden" name="requestKey" value="${escapeHTML(requestKey)}"><input type="hidden" name="offeringName" value="${escapeHTML(text('offeringName'))}">` : ''
  const canSend = status?.available && (!hasSelection || selected) && !unavailableForm
  const body = `<h1>Contact us</h1>${selectedDescription}<p role="alert">${escapeHTML(detail)}</p><form method="post" action="${escapeHTML(action)}">${hiddenSelection}<input type="text" name="website" tabindex="-1" aria-hidden="true" autocomplete="off" hidden>${input('name', 'Name', values.name, 'required maxlength="200"')}<p>Enter a phone number or email address.</p>${input('phone', 'Phone', values.phone, 'type="tel" maxlength="50"')}${fieldError('phone')}${input('email', 'Email', values.email, 'type="email" maxlength="254"')}${fieldError('email')}<p><label>Notes (optional) <textarea name="notes" maxlength="2000">${escapeHTML(values.notes)}</textarea></label>${fieldError('notes')}</p><p><label><input type="checkbox" name="consent"${values.consent ? ' checked' : ''} required> ${escapeHTML(status?.consentText ?? '')}</label>${fieldError('consent')}</p>${canSend ? '<p><button type="submit">Send</button></p>' : ''}</form>`
  return page(body, response?.status === 422 ? 422 : 200)
})
