import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import type {
  EngagementStageConfigurationResult,
  EngagementStageItem,
  EngagementStageLabelResult,
  EngagementStageResult,
  EngagementStageValidationProblem,
  EngagementStagesContext,
  MutationOutcome,
  PostSelectView,
  ReorderEngagementStagesResult,
} from './private-ui-types'
import { loadAuthedGet, mutateAuthed } from './private-ui'
import type { PrivateUIContext } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type EngagementStagesLoadResult = PostSelectView<{ context: EngagementStagesContext; csrf: string | null }>

const stagesPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/engagement-stages`

export const loadEngagementStages = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<EngagementStagesLoadResult> => {
    const result = await loadAuthedGet<EngagementStagesContext>(
      context,
      {
        path: stagesPath(data.workspaceId),
        deniedStatuses: [403, 404],
        errorMessage: 'Unable to load engagement stages',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    return {
      status: 'ok',
      context: result.data,
      csrf: context.csrfCookie,
    }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied stay bare discriminants: no EngagementStagesContext
// exists for them, so none is fabricated.
export type EngagementStagesView = PostSelectView<{
  context: EngagementStagesContext
  csrf: string | null
  stages: EngagementStageItem[]
}>

// QUERY-07/14/17: shared key+fn for loader prefetch and component suspense
// read. Server identity is workspaceId only: verified loader input is
// { workspaceId } with no validateSearch/filters/page, so no further
// identity exists to add. Key holds no session/CSRF/token values.
export function engagementStagesOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['engagement-stages', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadEngagementStages({ data: { workspaceId: query.workspaceId } }),
    select: (result): EngagementStagesView =>
      result.status === 'ok'
        ? { status: 'ok', context: result.context, csrf: result.csrf, stages: result.context.stages }
        : result,
  })
}

export type EngagementStageProblem = EngagementStageValidationProblem

export type EngagementStageOutcome<T> = MutationOutcome<T, EngagementStageProblem>

async function stagePost<T>(
  context: PrivateUIContext,
  path: string,
  csrf: string,
  body: Record<string, unknown>,
): Promise<EngagementStageOutcome<T>> {
  const outcome = await mutateAuthed<T>(
    context,
    { path, csrf, body },
    { onUnauthorized: () => clearSessionCookies() },
  )
  return {
    status: outcome.status,
    result: outcome.result,
    problem: outcome.problem as EngagementStageProblem | null,
  }
}

export const createEngagementStage = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; name: string; kind: string; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<EngagementStageOutcome<EngagementStageResult>> =>
    stagePost(context, stagesPath(data.workspaceId), data.csrf, { name: data.name, kind: data.kind }),
  )

export const createEngagementStageConfiguration = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; stages: { name: string; kind: string }[]; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<EngagementStageOutcome<EngagementStageConfigurationResult>> =>
    stagePost(context, `${stagesPath(data.workspaceId)}/batch`, data.csrf, { stages: data.stages }),
  )

export const renameEngagementStage = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; stageId: string; name: string; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<EngagementStageOutcome<EngagementStageResult>> =>
    stagePost(context, `${stagesPath(data.workspaceId)}/${encodeURIComponent(data.stageId)}/rename`, data.csrf, { name: data.name }),
  )

export const setEngagementStageLabel = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; label: string; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<EngagementStageOutcome<EngagementStageLabelResult>> =>
    stagePost(context, `${stagesPath(data.workspaceId)}/label`, data.csrf, { label: data.label }),
  )

export const reorderEngagementStages = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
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
  .handler(async ({ data, context }): Promise<EngagementStageOutcome<ReorderEngagementStagesResult>> =>
    stagePost(context, `${stagesPath(data.workspaceId)}/reorder`, data.csrf, {
      stageId: data.stageId,
      kind: data.kind,
      beforeId: data.beforeId,
      snapshot: data.snapshot,
      confirmMove: data.confirmMove,
      count: data.count,
    }),
  )

export const archiveEngagementStage = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; stageId: string; confirm: boolean; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<EngagementStageOutcome<EngagementStageResult>> =>
    stagePost(context, `${stagesPath(data.workspaceId)}/${encodeURIComponent(data.stageId)}/archive`, data.csrf, {
      confirm: data.confirm,
    }),
  )

const escapeHTML = (value: string) => value.replace(/[&<>"']/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[character] ?? character)
