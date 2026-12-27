import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import type {
  DisableWorkspaceAISettingsRequest,
  EnableWorkspaceAISettingsRequest,
  PostSelectView,
  Problem,
  SaveWorkspaceAISettingsRequest,
  UpdateWorkspaceAISkillsRequest,
  UpdateWorkspaceAIExceptionsRequest,
  WorkspaceAIExceptions,
  WorkspaceAISettings,
  WorkspaceAISkills,
} from './private-ui-types'
import { loadAuthedGet, mutateAuthed } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type WorkspaceAISettingsLoadResult = PostSelectView<{ settings: WorkspaceAISettings; csrf: string | null }>

const settingsPath = (workspaceId: number) => `/_internal/ui/v1/workspaces/${workspaceId}/settings/ai`
const skillsPath = (workspaceId: number) => `${settingsPath(workspaceId)}/skills`
const exceptionsPath = (workspaceId: number) => `${settingsPath(workspaceId)}/exceptions`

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


export type WorkspaceAISkillsLoadResult = PostSelectView<{ skills: WorkspaceAISkills; csrf: string | null }>

export const loadWorkspaceAISkills = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceAISkillsLoadResult> => {
    const result = await loadAuthedGet<WorkspaceAISkills>(
      context,
      {
        path: skillsPath(data.workspaceId),
        deniedStatuses: [403],
        errorMessage: 'Unable to load workspace AI skills',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', skills: result.data, csrf: context.csrfCookie }
  })

export type WorkspaceAISkillsView = PostSelectView<{ skills: WorkspaceAISkills; csrf: string | null }>

export function workspaceAISkillsOptions(query: { workspaceId: number }) {
  return queryOptions({
    staleTime: 0,
    queryKey: ['workspace-ai-skills', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadWorkspaceAISkills({ data: { workspaceId: query.workspaceId } }),
    select: (result): WorkspaceAISkillsView =>
      result.status === 'ok'
        ? { status: 'ok', skills: result.skills, csrf: result.csrf }
        : result,
  })
}

export type WorkspaceAISkillsMutationResult = { status: number; skills: WorkspaceAISkills | null; problem: Problem | null }

export const updateWorkspaceAISkills = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: UpdateWorkspaceAISkillsRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceAISkillsMutationResult> => {
    const { workspaceId, csrf, ...body } = data
    const outcome = await mutateAuthed<WorkspaceAISkills>(
      context,
      { path: skillsPath(workspaceId), method: 'PATCH', csrf, body },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return { status: outcome.status, skills: outcome.result, problem: outcome.problem }
  })

export type WorkspaceAIExceptionsLoadResult = PostSelectView<{ exceptions: WorkspaceAIExceptions; csrf: string | null }>

export const loadWorkspaceAIExceptions = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceAIExceptionsLoadResult> => {
    const result = await loadAuthedGet<WorkspaceAIExceptions>(
      context,
      {
        path: exceptionsPath(data.workspaceId),
        deniedStatuses: [403],
        errorMessage: 'Unable to load workspace approval exceptions',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', exceptions: result.data, csrf: context.csrfCookie }
  })

export type WorkspaceAIExceptionsView = PostSelectView<{ exceptions: WorkspaceAIExceptions; csrf: string | null }>

export function workspaceAIExceptionsOptions(query: { workspaceId: number }) {
  return queryOptions({
    staleTime: 0,
    queryKey: ['workspace-ai-exceptions', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadWorkspaceAIExceptions({ data: { workspaceId: query.workspaceId } }),
    select: (result): WorkspaceAIExceptionsView =>
      result.status === 'ok'
        ? { status: 'ok', exceptions: result.exceptions, csrf: result.csrf }
        : result,
  })
}

export type WorkspaceAIExceptionsMutationResult = { status: number; exceptions: WorkspaceAIExceptions | null; problem: Problem | null }

export const updateWorkspaceAIExceptions = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: UpdateWorkspaceAIExceptionsRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceAIExceptionsMutationResult> => {
    const { workspaceId, csrf, ...body } = data
    const outcome = await mutateAuthed<WorkspaceAIExceptions>(
      context,
      { path: exceptionsPath(workspaceId), method: 'PATCH', csrf, body },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return { status: outcome.status, exceptions: outcome.result, problem: outcome.problem }
  })
