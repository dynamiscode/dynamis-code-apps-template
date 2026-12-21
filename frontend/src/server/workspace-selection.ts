import { createServerFn } from '@tanstack/react-start'
import type { CreateWorkspaceRequest, CreateWorkspaceResponse } from './private-ui-types'
import { mutateAuthed } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type CreateWorkspaceInput = CreateWorkspaceRequest & { csrf: string }

export type CreateWorkspaceResult =
  | { status: 'ok'; workspaceId: string }
  | { status: 'error'; detail: string }

export const createWorkspace = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: CreateWorkspaceInput) => input)
  .handler(async ({ data, context }): Promise<CreateWorkspaceResult> => {
    const { csrf, ...body } = data
    const outcome = await mutateAuthed<CreateWorkspaceResponse>(
      context,
      { path: '/_internal/ui/v1/workspaces', csrf, body },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (outcome.status < 200 || outcome.status >= 300)
      return { status: 'error', detail: outcome.problem?.detail ?? 'Unable to create the workspace. Please try again.' }
    return { status: 'ok', workspaceId: String(outcome.result!.workspaceId) }
  })
