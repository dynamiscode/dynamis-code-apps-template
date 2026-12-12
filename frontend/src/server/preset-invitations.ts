import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import type { MutationOutcome, PostSelectView, PresetInvitationContext, PresetInvitationRequest, PresetInvitationReviewResult, PresetInvitationSendRequest, PresetInvitationSendResult, PresetInvitationValidationProblem } from './private-ui-types'
import { loadAuthedGet, mutateAuthed } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type PresetProblem = PresetInvitationValidationProblem

export type PresetInvitationLoadResult = PostSelectView<{ context: PresetInvitationContext; csrf: string | null }>

const basePath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${encodeURIComponent(workspaceId)}/settings/managed-workspaces/preset-invitations`

export const loadPresetInvitation = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<PresetInvitationLoadResult> => {
    const result = await loadAuthedGet<PresetInvitationContext>(
      context,
      {
        path: basePath(data.workspaceId),
        deniedStatuses: [403],
        errorMessage: 'Unable to load the preset invitation editor',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', context: result.data, csrf: context.csrfCookie }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type PresetInvitationView = PostSelectView<{ context: PresetInvitationContext; csrf: string | null }>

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

export type PresetReviewOutcome = MutationOutcome<PresetInvitationReviewResult, PresetProblem>

export const reviewPresetInvitation = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; body: PresetInvitationRequest; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<PresetReviewOutcome> => {
    const outcome = await mutateAuthed<PresetInvitationReviewResult>(
      context,
      { path: `${basePath(data.workspaceId)}/review`, csrf: data.csrf, body: data.body },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return { ...outcome, problem: outcome.problem as PresetProblem | null }
  })

export type PresetSendOutcome = MutationOutcome<PresetInvitationSendResult, PresetProblem>

export const sendPresetInvitation = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; body: PresetInvitationSendRequest; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<PresetSendOutcome> => {
    const outcome = await mutateAuthed<PresetInvitationSendResult>(
      context,
      { path: `${basePath(data.workspaceId)}/send`, csrf: data.csrf, body: data.body },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return { ...outcome, problem: outcome.problem as PresetProblem | null }
  })
