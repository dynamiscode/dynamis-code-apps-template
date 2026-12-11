import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { PresetInvitationContext, PresetInvitationRequest, PresetInvitationReviewResult, PresetInvitationSendRequest, PresetInvitationSendResult, PresetInvitationValidationProblem } from './private-ui-types'
import { loadPrivateGet, privateMutation, privateUIFetch, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type PresetProblem = PresetInvitationValidationProblem

export type PresetInvitationLoadResult =
  | { status: 'ok'; context: PresetInvitationContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

const basePath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${encodeURIComponent(workspaceId)}/settings/managed-workspaces/preset-invitations`

export const loadPresetInvitation = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<PresetInvitationLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const result = await loadPrivateGet<PresetInvitationContext>(
      () =>
        privateUIFetch({
          path: basePath(data.workspaceId),
          method: 'GET',
          session: cookies[sessionCookieName],
          requestId: getRequestHeader('x-request-id'),
        }),
      {
        onUnauthorized: () => clearSessionCookies(),
        deniedStatuses: [403],
        errorMessage: 'Unable to load the preset invitation editor',
      },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', context: result.data, csrf: cookies[csrfCookieName] ?? null }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type PresetInvitationView =
  | { status: 'ok'; context: PresetInvitationContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Key carries workspaceId only; no session/CSRF/token values.
export function presetInvitationOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['preset-invitation', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadPresetInvitation({ data: { workspaceId: query.workspaceId } }),
    select: (result): PresetInvitationView =>
      result.status === 'ok' ? { status: 'ok', context: result.context, csrf: result.csrf } : result,
  })
}

export type PresetReviewOutcome =
  | { status: number; result: PresetInvitationReviewResult | null; problem: PresetProblem | null }

export const reviewPresetInvitation = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; body: PresetInvitationRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<PresetReviewOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const outcome = await privateMutation<PresetInvitationReviewResult>(
      () =>
        privateUIFetch({
          path: `${basePath(data.workspaceId)}/review`,
          method: 'POST',
          session: getCookies()[sessionCookieName],
          csrf: data.csrf,
          origin: getRequestHeader('origin'),
          requestId: getRequestHeader('x-request-id'),
          body: JSON.stringify(data.body),
        }),
      { onUnauthorized: () => clearSessionCookies() },
    )
    return { ...outcome, problem: outcome.problem as PresetProblem | null }
  })

export type PresetSendOutcome =
  | { status: number; result: PresetInvitationSendResult | null; problem: PresetProblem | null }

export const sendPresetInvitation = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; body: PresetInvitationSendRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<PresetSendOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const outcome = await privateMutation<PresetInvitationSendResult>(
      () =>
        privateUIFetch({
          path: `${basePath(data.workspaceId)}/send`,
          method: 'POST',
          session: getCookies()[sessionCookieName],
          csrf: data.csrf,
          origin: getRequestHeader('origin'),
          requestId: getRequestHeader('x-request-id'),
          body: JSON.stringify(data.body),
        }),
      { onUnauthorized: () => clearSessionCookies() },
    )
    return { ...outcome, problem: outcome.problem as PresetProblem | null }
  })
