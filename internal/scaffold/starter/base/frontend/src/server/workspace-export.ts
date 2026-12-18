import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { WorkspaceExportSettingsContext } from './private-ui-types'
import { privateUIFetch, readProblem, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type WorkspaceExportLoadResult =
  | { status: 'ok'; export: WorkspaceExportSettingsContext }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'unavailable' }

export const loadWorkspaceExportSettings = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<WorkspaceExportLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/export`,
      method: 'GET',
      session: getCookies()[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403) return { status: 'denied' }
    if (response.status === 404) return { status: 'unavailable' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load workspace export settings')
    }
    return { status: 'ok', export: (await response.json()) as WorkspaceExportSettingsContext }
  })

// shortcut: streams the raw Response via createServerOnlyFn because a serverFn RPC cannot carry a download body; upgrade if the BFF gains a streaming path. Go rechecks session + exports:create; status and body pass through and the export never enters page data.
export const fetchWorkspaceExportDownload = createServerOnlyFn(
  async (workspaceId: number): Promise<Response> => {
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/workspaces/${workspaceId}/settings/export/download`,
      method: 'GET',
      session: getCookies()[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) {
      return new Response(response.body, { status: response.status, headers: { 'Cache-Control': 'no-store', 'Content-Type': response.headers.get('Content-Type') ?? 'text/plain' } })
    }
    const headers = new Headers({ 'Cache-Control': 'no-store' })
    for (const name of ['Content-Type', 'Content-Disposition', 'Content-Length']) {
      const value = response.headers.get(name)
      if (value) headers.set(name, value)
    }
    return new Response(response.body, { status: 200, headers })
  },
)
