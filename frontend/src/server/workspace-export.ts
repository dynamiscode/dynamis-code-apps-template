import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { WorkspaceExportSettingsContext } from './private-ui-types'
import { clearSessionOn401, loadAuthedGet, privateUIFetch, sessionCookieName } from './private-ui'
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
    const context = {
      session: getCookies()[sessionCookieName],
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
    }
    const result = await loadAuthedGet<WorkspaceExportSettingsContext, false, { status: 'unavailable' }>(
      context,
      {
        path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/export`,
        deniedStatuses: [403],
        mapStatus: (status) => (status === 404 ? { status: 'unavailable' } : null),
        errorMessage: 'Unable to load workspace export settings',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', export: result.data }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type WorkspaceExportSettingsView =
  | { status: 'ok'; export: WorkspaceExportSettingsContext }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'unavailable' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Server identity is workspaceId only; key/input hold no
// session/CSRF/token values.
export function workspaceExportSettingsOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['workspace-export-settings', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadWorkspaceExportSettings({ data: { workspaceId: query.workspaceId } }),
    select: (result): WorkspaceExportSettingsView =>
      result.status === 'ok' ? { status: 'ok', export: result.export } : result,
  })
}

// shortcut: streams the raw Response via createServerOnlyFn because a serverFn RPC cannot carry a download body; upgrade if the BFF gains a streaming path. Go rechecks session + exports:create; status and body pass through and the export never enters page data.
export const fetchWorkspaceExportDownload = createServerOnlyFn(
  async (workspaceId: number): Promise<Response> => {
    // Direct privateUIFetch (not fetchAuthed): the raw Response body streams to the client.
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/workspaces/${workspaceId}/settings/export/download`,
      method: 'GET',
      session: getCookies()[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    clearSessionOn401(response, clearSessionCookies)
    if (!response.ok) {
      return new Response(null, { status: response.status, headers: { 'Cache-Control': 'no-store' } })
    }
    const headers = new Headers({ 'Cache-Control': 'no-store' })
    for (const name of ['Content-Type', 'Content-Disposition', 'Content-Length']) {
      const value = response.headers.get(name)
      if (value) headers.set(name, value)
    }
    return new Response(response.body, { status: 200, headers })
  },
)
