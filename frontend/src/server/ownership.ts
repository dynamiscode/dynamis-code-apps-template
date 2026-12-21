import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { deleteCookie, getCookies, setCookie } from '@tanstack/react-start/server'
import { MutationOutcome, OwnershipMutationResult, PostSelectView, OwnershipOIDCBeginResult, WorkspaceOwnershipContext } from './private-ui-types'
import { fetchAuthed, loadPrivateGet, privateMutation, privateUIFetch, oidcBrowserCookieName, oidcFlowCookieName, oidcNonceCookieName, oidcReturnCookieName, oidcStateCookieName, oidcVerifierCookieName, ownershipReauthCookieName, secureCookies } from './private-ui'
import type { PrivateUIContext } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type OwnershipLoadResult = PostSelectView<{ context: WorkspaceOwnershipContext; csrf: string | null }>

const basePath = (workspaceId: number) => `/_internal/ui/v1/workspaces/${workspaceId}/settings/ownership`

export const loadOwnershipContext = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<OwnershipLoadResult> => {
    // ownershipReauth cookie has no fetchAuthed/loadAuthedGet field; keep privateUIFetch direct.
    const result = await loadPrivateGet<WorkspaceOwnershipContext>(
      () =>
        privateUIFetch({
          path: basePath(data.workspaceId),
          method: 'GET',
          session: context.session,
          ownershipReauth: getCookies()[ownershipReauthCookieName],
          requestId: context.requestId,
        }),
      {
        onUnauthorized: () => clearSessionCookies(),
        deniedStatuses: [403],
        errorMessage: 'Unable to load ownership',
      },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', context: result.data, csrf: context.csrfCookie }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type WorkspaceOwnershipView = PostSelectView<{ context: WorkspaceOwnershipContext; csrf: string | null }>

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Key carries workspaceId only (loader input is { workspaceId }; search only
// seeds form/error display); no session/CSRF/token values in the key.
export function workspaceOwnershipOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['workspace-ownership', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadOwnershipContext({ data: { workspaceId: query.workspaceId } }),
    select: (result): WorkspaceOwnershipView =>
      result.status === 'ok'
        ? { status: 'ok', context: result.context, csrf: result.csrf }
        : result,
  })
}

export type OwnershipOutcome = MutationOutcome<OwnershipMutationResult>

const ownershipPost = createServerOnlyFn(async (context: PrivateUIContext, ownershipReauth: string | undefined, path: string, csrf: string, body: string | undefined): Promise<OwnershipOutcome> => {
  // ownershipReauth cookie has no mutateAuthed field; keep privateUIFetch direct.
  const outcome = await privateMutation<OwnershipMutationResult>(
    () =>
      privateUIFetch({
        path,
        method: 'POST',
        session: context.session,
        ownershipReauth,
        csrf,
        origin: context.origin,
        requestId: context.requestId,
        body,
      }),
    { onUnauthorized: () => clearSessionCookies() },
  )
  if (outcome.status >= 200 && outcome.status < 300)
    // The OIDC proof is single-use; drop it once Go has consumed it.
    deleteCookie(ownershipReauthCookieName, { path: '/', secure: secureCookies, httpOnly: true, sameSite: 'lax' })
  return outcome
})

type MutationInput = { workspaceId: number; confirm: boolean; csrf: string; password?: string }

function mutationBody(input: MutationInput, extra: Record<string, unknown>): string {
  return JSON.stringify({ confirm: input.confirm, password: input.password ?? '', ...extra })
}

export const proposeOwnership = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: MutationInput & { memberId: number }) => input)
  .handler(async ({ data, context }): Promise<OwnershipOutcome> =>
    ownershipPost(context, getCookies()[ownershipReauthCookieName], `${basePath(data.workspaceId)}/propose`, data.csrf, mutationBody(data, { memberId: data.memberId })),
  )

export const acceptOwnership = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: MutationInput) => input)
  .handler(async ({ data, context }): Promise<OwnershipOutcome> =>
    ownershipPost(context, getCookies()[ownershipReauthCookieName], `${basePath(data.workspaceId)}/accept`, data.csrf, mutationBody(data, {})),
  )

export const cancelOwnership = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: MutationInput) => input)
  .handler(async ({ data, context }): Promise<OwnershipOutcome> =>
    ownershipPost(context, getCookies()[ownershipReauthCookieName], `${basePath(data.workspaceId)}/cancel`, data.csrf, mutationBody(data, {})),
  )

export const leaveWorkspace = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: MutationInput) => input)
  .handler(async ({ data, context }): Promise<OwnershipOutcome> =>
    ownershipPost(context, getCookies()[ownershipReauthCookieName], `${basePath(data.workspaceId)}/leave`, data.csrf, mutationBody(data, {})),
  )

export type OwnershipOIDCOutcome =
  | { outcome: 'redirect'; authorizeUrl: string }
  | { outcome: 'unavailable' }

function isHttpRedirect(value: string): boolean {
  try {
    const url = new URL(value)
    return url.protocol === 'http:' || url.protocol === 'https:'
  } catch {
    return false
  }
}

// Starts Go's session-bound OIDC reauthentication for one ownership
// operation and sets the same short-lived flow cookies as login initiation,
// with oidc_flow=ownership so the callback completes the ownership purpose
// instead of establishing a session.
type OIDCInput = { workspaceId: number; operation: 'propose' | 'accept'; memberId?: number; csrf: string }

const startOwnershipOIDC = createServerOnlyFn(async (context: PrivateUIContext, data: OIDCInput): Promise<OwnershipOIDCOutcome> => {
    const response = await fetchAuthed(context, {
      path: `${basePath(data.workspaceId)}/oidc-begin`,
      method: 'POST',
      csrf: data.csrf,
      body: { operation: data.operation, memberId: data.memberId ?? 0 },
    })
    if (!response.ok) return { outcome: 'unavailable' }
    const begin = (await response.json()) as OwnershipOIDCBeginResult
    if (
      !begin.authorizeUrl || !begin.browserSession || !begin.state || !begin.pkceVerifier ||
      !begin.nonce || !begin.expiresAt || !begin.returnTo || !isHttpRedirect(begin.authorizeUrl)
    ) {
      return { outcome: 'unavailable' }
    }
    const expires = new Date(begin.expiresAt)
    const options = { path: '/', secure: secureCookies, httpOnly: true, sameSite: 'lax' as const, expires }
    deleteCookie(ownershipReauthCookieName, { path: '/', secure: secureCookies, httpOnly: true, sameSite: 'lax' })
    setCookie(oidcBrowserCookieName, begin.browserSession, options)
    setCookie(oidcFlowCookieName, 'ownership', options)
    setCookie(oidcStateCookieName, begin.state, options)
    setCookie(oidcVerifierCookieName, begin.pkceVerifier, options)
    setCookie(oidcNonceCookieName, begin.nonce, options)
    setCookie(oidcReturnCookieName, begin.returnTo, options)
    return { outcome: 'redirect', authorizeUrl: begin.authorizeUrl }
})

export const beginOwnershipOIDC = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: OIDCInput) => input)
  .handler(async ({ data, context }) => startOwnershipOIDC(context, data))
