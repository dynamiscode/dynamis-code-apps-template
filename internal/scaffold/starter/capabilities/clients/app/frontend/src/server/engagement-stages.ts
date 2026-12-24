import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  EngagementStageConfigurationResult,
  EngagementStageLabelResult,
  EngagementStageResult,
  EngagementStageValidationProblem,
  EngagementStagesContext,
  ReorderEngagementStagesResult,
} from './private-ui-types'
import { privateUIFetch, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type EngagementStagesLoadResult =
  | { status: 'ok'; context: EngagementStagesContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

const stagesPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/engagement-stages`

export const loadEngagementStages = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<EngagementStagesLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: stagesPath(data.workspaceId),
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403 || response.status === 404) return { status: 'denied' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load engagement stages')
    }
    return {
      status: 'ok',
      context: (await response.json()) as EngagementStagesContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type EngagementStageProblem = EngagementStageValidationProblem

export type EngagementStageOutcome<T> =
  | { status: number; result: T | null; problem: EngagementStageProblem | null }

async function stagePost<T>(
  path: string,
  csrf: string,
  body: Record<string, unknown>,
): Promise<EngagementStageOutcome<T>> {
  setResponseHeader('Cache-Control', 'private, no-store')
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
    return {
      status: response.status,
      result: null,
      problem: ((await readProblem(response)) ?? null) as EngagementStageProblem | null,
    }
  return { status: response.status, result: (await response.json()) as T, problem: null }
}

export const createEngagementStage = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; name: string; kind: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<EngagementStageOutcome<EngagementStageResult>> =>
    stagePost(stagesPath(data.workspaceId), data.csrf, { name: data.name, kind: data.kind }),
  )

export const createEngagementStageConfiguration = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; stages: { name: string; kind: string }[]; csrf: string }) => input)
  .handler(async ({ data }): Promise<EngagementStageOutcome<EngagementStageConfigurationResult>> =>
    stagePost(`${stagesPath(data.workspaceId)}/batch`, data.csrf, { stages: data.stages }),
  )

export const renameEngagementStage = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; stageId: string; name: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<EngagementStageOutcome<EngagementStageResult>> =>
    stagePost(`${stagesPath(data.workspaceId)}/${encodeURIComponent(data.stageId)}/rename`, data.csrf, { name: data.name }),
  )

export const setEngagementStageLabel = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; label: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<EngagementStageOutcome<EngagementStageLabelResult>> =>
    stagePost(`${stagesPath(data.workspaceId)}/label`, data.csrf, { label: data.label }),
  )

export const reorderEngagementStages = createServerFn({ method: 'POST' })
  .validator(
    (input: {
      workspaceId: number
      stageId: string
      kind: string
      beforeId: string
      snapshot: string
      confirmMove: boolean
      count: number
      csrf: string
    }) => input,
  )
  .handler(async ({ data }): Promise<EngagementStageOutcome<ReorderEngagementStagesResult>> =>
    stagePost(`${stagesPath(data.workspaceId)}/reorder`, data.csrf, {
      stageId: data.stageId,
      kind: data.kind,
      beforeId: data.beforeId,
      snapshot: data.snapshot,
      confirmMove: data.confirmMove,
      count: data.count,
    }),
  )

export const archiveEngagementStage = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; stageId: string; confirm: boolean; csrf: string }) => input)
  .handler(async ({ data }): Promise<EngagementStageOutcome<EngagementStageResult>> =>
    stagePost(`${stagesPath(data.workspaceId)}/${encodeURIComponent(data.stageId)}/archive`, data.csrf, {
      confirm: data.confirm,
    }),
  )

const escapeHTML = (value: string) => value.replace(/[&<>"']/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[character] ?? character)
