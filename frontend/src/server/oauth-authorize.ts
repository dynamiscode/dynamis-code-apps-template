import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { OAuthAuthorizeContext, OAuthAuthorizeDecisionRequest, OAuthAuthorizeDecisionResult, Problem } from './private-ui-types'
import { fetchAuthed, loadPrivateGet, privateMutation, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type OAuthAuthorizeSearch = {
  response_type?: string
  client_id?: string
  redirect_uri?: string
  code_challenge?: string
  code_challenge_method?: string
  resource?: string
  scope?: string
  state?: string
}

export type LoadOAuthAuthorizeResult =
  | { status: 'ok'; context: OAuthAuthorizeContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'unavailable' }
  | { status: 'invalid' }
  | { status: 'forbidden' }

// The authorize parameters travel only as this read's query. Go validates
// them (client, redirect URI, PKCE, resource, scopes) and returns the
// validated context; the decision op re-validates before approving.
export const loadOAuthAuthorize = createServerFn({ method: 'GET' })
  .validator((input: OAuthAuthorizeSearch) => input)
  .handler(async ({ data }): Promise<LoadOAuthAuthorizeResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const query = new URLSearchParams()
    for (const [key, value] of Object.entries(data)) {
      if (value !== undefined) query.set(key, value)
    }
    const cookies = getCookies()
    const result = await loadPrivateGet<
      OAuthAuthorizeContext,
      false,
      { status: 'unavailable' } | { status: 'invalid' } | { status: 'forbidden' }
    >(
      () =>
        fetchAuthed(
          { session: cookies[sessionCookieName], origin: undefined, requestId: getRequestHeader('x-request-id') },
          { path: `/_internal/ui/v1/oauth/authorize${query.size > 0 ? `?${query.toString()}` : ''}`, method: 'GET' },
        ),
      {
        onUnauthorized: () => clearSessionCookies(),
        mapStatus: (status) =>
          status === 404
            ? { status: 'unavailable' }
            : status === 400
              ? { status: 'invalid' }
              : status === 403
                ? { status: 'forbidden' }
                : null,
        errorMessage: 'Unable to load authorization request',
      },
    )
    // denied is unreachable: 403 maps to forbidden above, other non-OK throws.
    if (result.status === 'denied') throw new Error('Unable to load authorization request')
    if (result.status !== 'ok') return result
    return { status: 'ok', context: result.data, csrf: cookies[csrfCookieName] ?? null }
  })

// QUERY-07/14: shared key+fn for loader prefetch and component useQuery.
// Pure peek: Go oauthAuthorizeContext only validates the request
// (ValidateOAuthAuthorizeRequest) and lists eligible workspaces; the
// decision POST is the sole writer. The only BFF side effect is the
// idempotent session-cookie clear on 401. The validated search params are
// the resource identity (and already travel in the URL and the returned
// context.params payload), so the key carries them: a constant key could
// flash the previous request's consent context across a param change.
export function oauthAuthorizeOptions(search: OAuthAuthorizeSearch) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['oauth-authorize-check', search] as const,
    queryFn: () => loadOAuthAuthorize({ data: search }),
  })
}

export type DecideOAuthAuthorizeResult = { status: number; redirectUrl: string | null; problem: Problem | null }

// Go rebuilds and returns the validated client redirect (authorization code
// on approve, access_denied on deny). The browser only navigates to the URL
// Go returned; it never builds a target from the request parameters.
export const decideOAuthAuthorize = createServerFn({ method: 'POST' })
  .validator((input: OAuthAuthorizeDecisionRequest & { csrf: string }) => input)
  .handler(async ({ data }): Promise<DecideOAuthAuthorizeResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const { csrf, ...body } = data
    const outcome = await privateMutation<OAuthAuthorizeDecisionResult>(
      () =>
        fetchAuthed(
          { session: getCookies()[sessionCookieName], origin: getRequestHeader('origin'), requestId: getRequestHeader('x-request-id') },
          {
          path: '/_internal/ui/v1/oauth/authorize',
          method: 'POST',
          csrf,
          body: JSON.stringify(body),
        }),
      { onUnauthorized: () => clearSessionCookies() },
    )
    return {
      status: outcome.status,
      redirectUrl: outcome.result ? outcome.result.redirectUrl : null,
      problem: outcome.problem,
    }
  })
