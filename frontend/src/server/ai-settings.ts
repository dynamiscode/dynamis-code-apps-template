import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import type {
  DisableWorkspaceAISettingsRequest,
  EnableWorkspaceAISettingsRequest,
  PostSelectView,
  Problem,
  SaveWorkspaceAISettingsRequest,
  WorkspaceAISettings,
} from './private-ui-types'
import { loadAuthedGet, mutateAuthed } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type WorkspaceAISettingsLoadResult = PostSelectView<{ settings: WorkspaceAISettings; csrf: string | null }>

const settingsPath = (workspaceId: number) => `/_internal/ui/v1/workspaces/${workspaceId}/settings/ai`

export const loadWorkspaceAISettings = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceAISettingsLoadResult> => {
    const result = await loadAuthedGet<WorkspaceAISettings>(
      context,
      {
        path: settingsPath(data.workspaceId),
        deniedStatuses: [403],
        errorMessage: 'Unable to load workspace AI settings',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', settings: result.data, csrf: context.csrfCookie }
  })

export type WorkspaceAISettingsView = PostSelectView<{ settings: WorkspaceAISettings; csrf: string | null }>

export function workspaceAISettingsOptions(query: { workspaceId: number }) {
  return queryOptions({
    staleTime: 0,
    queryKey: ['workspace-ai-settings', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadWorkspaceAISettings({ data: { workspaceId: query.workspaceId } }),
    select: (result): WorkspaceAISettingsView =>
      result.status === 'ok'
        ? { status: 'ok', settings: result.settings, csrf: result.csrf }
        : result,
  })
}

export type WorkspaceAIMutationResult = { status: number; settings: WorkspaceAISettings | null; problem: Problem | null }

export const saveWorkspaceAISettings = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: SaveWorkspaceAISettingsRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceAIMutationResult> => {
    const { workspaceId, csrf, ...body } = data
    const outcome = await mutateAuthed<WorkspaceAISettings>(
      context,
      { path: settingsPath(workspaceId), method: 'PATCH', csrf, body },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return { status: outcome.status, settings: outcome.result, problem: outcome.problem }
  })

export const enableWorkspaceAISettings = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: EnableWorkspaceAISettingsRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceAIMutationResult> => {
    const { workspaceId, csrf, revision } = data
    const outcome = await mutateAuthed<WorkspaceAISettings>(
      context,
      { path: `${settingsPath(workspaceId)}/enable`, method: 'POST', csrf, body: { revision } },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return { status: outcome.status, settings: outcome.result, problem: outcome.problem }
  })

export const disableWorkspaceAISettings = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: DisableWorkspaceAISettingsRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceAIMutationResult> => {
    const { workspaceId, csrf, revision, confirmed } = data
    const outcome = await mutateAuthed<WorkspaceAISettings>(
      context,
      { path: `${settingsPath(workspaceId)}/disable`, method: 'POST', csrf, body: { revision, confirmed } },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return { status: outcome.status, settings: outcome.result, problem: outcome.problem }
  })
