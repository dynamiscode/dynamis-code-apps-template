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
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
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
    const response = await privateUIFetch({
      path: applyPath(data.workspaceId, data.targetId),
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403) {
      const problem = await readProblem(response)
      return { status: problem?.code === 'target-invalid' ? 'invalid-target' : 'denied' }
    }
    if (response.status === 400) return { status: 'invalid-target' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load the preset editor')
    }
    return {
      status: 'ok',
      context: (await response.json()) as PresetApplyContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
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
    const response = await privateUIFetch({
      path: `${applyPath(data.workspaceId, data.targetId)}/preview`,
      method: 'POST',
      session: getCookies()[sessionCookieName],
      csrf: data.csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify({ controls: data.controls }),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) return { status: response.status, review: null, problem: (await readProblem(response)) ?? null }
    return { status: response.status, review: (await response.json()) as PresetPreviewResult, problem: null }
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
    const response = await privateUIFetch({
      path: `${applyPath(data.workspaceId, data.targetId)}/apply`,
      method: 'POST',
      session: getCookies()[sessionCookieName],
      csrf: data.csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify({ controls: data.controls, reviewToken: data.reviewToken }),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) return { status: response.status, result: null, problem: (await readProblem(response)) ?? null }
    return { status: response.status, result: (await response.json()) as PresetApplyResult, problem: null }
  })
