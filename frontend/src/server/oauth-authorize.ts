import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { OAuthAuthorizeContext, OAuthAuthorizeDecisionRequest, OAuthAuthorizeDecisionResult, Problem } from './private-ui-types'
import { privateMutation, privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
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
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/oauth/authorize${query.size > 0 ? `?${query.toString()}` : ''}`,
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 404) return { status: 'unavailable' }
    if (response.status === 400) return { status: 'invalid' }
    if (response.status === 403) return { status: 'forbidden' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load authorization request')
    }
    return {
      status: 'ok',
      context: (await response.json()) as OAuthAuthorizeContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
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
        privateUIFetch({
          path: '/_internal/ui/v1/oauth/authorize',
          method: 'POST',
          session: getCookies()[sessionCookieName],
          csrf,
          origin: getRequestHeader('origin'),
          requestId: getRequestHeader('x-request-id'),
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
