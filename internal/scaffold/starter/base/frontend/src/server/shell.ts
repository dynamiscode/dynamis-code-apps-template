import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { ShellContext } from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type ShellLoadResult = { shell: ShellContext | null; csrf: string | null }

export const loadShellContext = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId?: number }) => input)
  .handler(async ({ data }): Promise<ShellLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const query = data.workspaceId ? `?workspaceId=${data.workspaceId}` : ''
    const fetchShell = (path: string) => privateUIFetch({
      path,
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    let response = await fetchShell(`/_internal/ui/v1/shell-context${query}`)
    if (response.status === 403 && data.workspaceId) {
      response = await fetchShell('/_internal/ui/v1/shell-context')
    }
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
      csrf: cookies[csrfCookieName] ?? null,
    }
  })
