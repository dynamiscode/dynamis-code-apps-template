import { createServerFn } from '@tanstack/react-start'

import type { ShellContext } from './private-ui-types'
import { privateUIFetch, readProblem } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type ShellLoadResult = { shell: ShellContext | null; csrf: string | null }

export const loadShellContext = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId?: number }) => input)
  .handler(async ({ data, context }): Promise<ShellLoadResult> => {
    const query = data.workspaceId ? `?workspaceId=${data.workspaceId}` : ''
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/shell-context${query}`,
      method: 'GET',
      session: context.session,
      requestId: context.requestId,
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { shell: null, csrf: null }
    }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load shell context')
    }
    return {
      shell: (await response.json()) as ShellContext,
      csrf: context.csrfCookie,
    }
  })
