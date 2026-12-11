import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  ManagementPresetControls,
  PresetApplyContext,
  PresetApplyResult,
  PresetPreviewResult,
  Problem,
} from './private-ui-types'
import { loadAuthedGet, mutateAuthed, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type PresetApplyLoadResult =
  | { status: 'ok'; context: PresetApplyContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'invalid-target' }

const applyPath = (workspaceId: number, targetId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/managed-workspaces/presets/apply/${targetId}`

export const loadPresetApply = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number; targetId: number }) => input)
  .handler(async ({ data }): Promise<PresetApplyLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const context = {
      session: cookies[sessionCookieName],
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
    }
    const result = await loadAuthedGet<PresetApplyContext, false, { status: 'invalid-target' } | { status: 'denied' }>(
      context,
      {
        path: applyPath(data.workspaceId, data.targetId),
        mapStatus: (status, problem, parseError) => {
          if (status === 403 && parseError) throw parseError
          return status === 403
            ? { status: problem?.code === 'target-invalid' ? 'invalid-target' : 'denied' }
            : status === 400
              ? { status: 'invalid-target' }
              : null
        },
        errorMessage: 'Unable to load the preset editor',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', context: result.data, csrf: cookies[csrfCookieName] ?? null }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type PresetApplyView =
  | { status: 'ok'; context: PresetApplyContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'invalid-target' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Key carries workspaceId + targetId only; no session/CSRF/token values.
export function presetApplyOptions(query: { workspaceId: number; targetId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['preset-apply', { workspaceId: query.workspaceId, targetId: query.targetId }] as const,
    queryFn: () => loadPresetApply({ data: { workspaceId: query.workspaceId, targetId: query.targetId } }),
    select: (result): PresetApplyView =>
      result.status === 'ok' ? { status: 'ok', context: result.context, csrf: result.csrf } : result,
  })
}

export type PresetPreviewOutcome =
  | { status: number; review: PresetPreviewResult | null; problem: Problem | null }

export const previewPresetApply = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; targetId: number; controls: ManagementPresetControls; csrf: string }) => input)
  .handler(async ({ data }): Promise<PresetPreviewOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const context = {
      session: getCookies()[sessionCookieName],
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
    }
    const outcome = await mutateAuthed<PresetPreviewResult>(
      context,
      { path: `${applyPath(data.workspaceId, data.targetId)}/preview`, csrf: data.csrf, body: { controls: data.controls } },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return { status: outcome.status, review: outcome.result, problem: outcome.problem }
  })

export type PresetApplyOutcome =
  | { status: number; result: PresetApplyResult | null; problem: Problem | null }

export const applyPreset = createServerFn({ method: 'POST' })
  .validator(
    (input: { workspaceId: number; targetId: number; controls: ManagementPresetControls; reviewToken: string; csrf: string }) =>
      input,
  )
  .handler(async ({ data }): Promise<PresetApplyOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const context = {
      session: getCookies()[sessionCookieName],
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
    }
    return mutateAuthed<PresetApplyResult>(
      context,
      {
        path: `${applyPath(data.workspaceId, data.targetId)}/apply`,
        csrf: data.csrf,
        body: { controls: data.controls, reviewToken: data.reviewToken },
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
  })
