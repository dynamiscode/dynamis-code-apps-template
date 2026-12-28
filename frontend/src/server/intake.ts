import { queryOptions } from '@tanstack/react-query'
import { createServerFn } from '@tanstack/react-start'
import { getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { IntakeValidationProblem, Problem, PublicIntakeStatus, PublicIntakeSubmitRequest } from './private-ui-types'
import { loadTokenPeek, privateUIFetch } from './private-ui'
import { consumePublicLimit } from './public-limit'

// The intake token is a credential-like identifier: it travels only in the
// JSON body between this server and Go, never in a URL query, log line, or
// page data. The route reads it from its path params or URL fragment in the
// component. Both functions are POST so client-side navigation also keeps the
// token in the body, and checking never disables the link.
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
  | { outcome: 'uncertain' }
  | { outcome: 'unavailable' }
  | { outcome: 'consent-changed' }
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
        consentVersion: data.consentVersion,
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
      case 'intake-consent-changed':
        return { outcome: 'consent-changed' }
      case 'intake-capacity':
        return { outcome: 'capacity', detail: problem.detail }
      case 'intake-invalid':
        return {
          outcome: 'invalid',
          detail: problem.detail,
          fields: {},
        }
      default:
        return response.status === 429
          ? { outcome: 'error', detail: problem?.detail ?? 'Too many requests. Please try again later.' }
          : { outcome: 'uncertain' }
    }
  })
