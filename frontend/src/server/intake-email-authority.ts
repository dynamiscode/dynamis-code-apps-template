import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader } from '@tanstack/react-start/server'
import { queryOptions } from '@tanstack/react-query'

import type {
  IntakeEmailAuthorityContext,
  Problem,
  UpdateIntakeEmailAuthorityRequest,
} from './private-ui-types'
import { privateUIFetch, readProblem, sessionCookieName } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type IntakeEmailAuthorityLoadResult =
  | { status: 'ok'; context: IntakeEmailAuthorityContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'unavailable' }

const authorityPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/authorities/intake-email`

export const loadIntakeEmailAuthority = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<IntakeEmailAuthorityLoadResult> => {
    const response = await privateUIFetch({
      path: authorityPath(data.workspaceId),
      method: 'GET',
      session: context.session,
      requestId: context.requestId,
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403) return { status: 'denied' }
    if (response.status === 404) return { status: 'unavailable' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load intake email delivery settings')
    }
    return {
      status: 'ok',
      context: (await response.json()) as IntakeEmailAuthorityContext,
      csrf: context.csrfCookie,
    }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type IntakeEmailAuthorityView =
  | { status: 'ok'; context: IntakeEmailAuthorityContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'unavailable' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Server identity is workspaceId only: verified loader input is
// { workspaceId } with no validateSearch/filters/page, so no filter or
// page identity exists to add. Key holds no session/CSRF/token values.
export function intakeEmailAuthorityOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['intake-email-authority', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadIntakeEmailAuthority({ data: { workspaceId: query.workspaceId } }),
    select: (result): IntakeEmailAuthorityView =>
      result.status === 'ok'
        ? { status: 'ok', context: result.context, csrf: result.csrf }
        : result,
  })
}

export type IntakeEmailAuthorityOutcome =
  | { status: number; context: IntakeEmailAuthorityContext | null; problem: Problem | null }

async function authorityPost(
  path: string,
  csrf: string,
  body: UpdateIntakeEmailAuthorityRequest | Record<string, never>,
): Promise<IntakeEmailAuthorityOutcome> {
  const response = await privateUIFetch({
    path,
    method: 'POST',
    session: getCookies()[sessionCookieName],
    csrf,
    origin: getRequestHeader('origin'),
    requestId: getRequestHeader('x-request-id'),
    body: JSON.stringify(body),
  })
  if (response.status === 401) clearSessionCookies()
  if (!response.ok)
    return { status: response.status, context: null, problem: ((await readProblem(response)) ?? null) as Problem | null }
  return { status: response.status, context: (await response.json()) as IntakeEmailAuthorityContext, problem: null }
}

export const saveIntakeEmailAuthority = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; body: UpdateIntakeEmailAuthorityRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<IntakeEmailAuthorityOutcome> =>
    authorityPost(`${authorityPath(data.workspaceId)}/save`, data.csrf, data.body),
  )

export const clearIntakeEmailAuthority = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data }): Promise<IntakeEmailAuthorityOutcome> =>
    authorityPost(`${authorityPath(data.workspaceId)}/clear`, data.csrf, {}),
  )

export const retryIntakeEmailDeliveries = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data }): Promise<IntakeEmailAuthorityOutcome> =>
    authorityPost(`${authorityPath(data.workspaceId)}/retry`, data.csrf, {}),
  )
