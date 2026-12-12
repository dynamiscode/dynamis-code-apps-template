import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { ClientsContext } from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type WorkspaceClientsLoadResult =
  | { status: 'ok'; clients: ClientsContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

export type WorkspaceClientsQuery = {
  workspaceId: number
  q?: string
  sort?: string
  order?: string
  archived?: string
  match?: string
  filters?: string[]
  page?: number
  limit?: number
}

const clientsBase = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/clients`

export const loadWorkspaceClients = createServerFn({ method: 'GET' })
  .validator((input: WorkspaceClientsQuery) => input)
  .handler(async ({ data }): Promise<WorkspaceClientsLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const params = new URLSearchParams()
    for (const key of ['q', 'sort', 'order', 'archived', 'match'] as const) {
      if (data[key]) params.set(key, data[key] as string)
    }
    for (const filter of data.filters ?? []) params.append('filter', filter)
    if (data.page) params.set('page', String(data.page))
    if (data.limit) params.set('limit', String(data.limit))
    const suffix = params.toString() ? `?${params.toString()}` : ''
    const response = await privateUIFetch({
      path: `${clientsBase(data.workspaceId)}${suffix}`,
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    // 403 (member without clients:read) and 404 (non-member concealed by Go)
    // are the one denied state; no client data accompanies either.
    if (response.status === 403 || response.status === 404) return { status: 'denied' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load clients')
    }
    return {
      status: 'ok',
      clients: (await response.json()) as ClientsContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })
