import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import type { ClientField, ClientItem, ClientsContext } from './private-ui-types'
import { privateUIFetch, readProblem } from './private-ui'
import { sessionMiddleware } from './middleware'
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

export const loadWorkspaceClients = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: WorkspaceClientsQuery) => input)
  .handler(async ({ data, context }): Promise<WorkspaceClientsLoadResult> => {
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
      session: context.session,
      requestId: context.requestId,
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
      csrf: context.csrfCookie,
    }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied stay bare discriminants: no ClientsContext exists for
// them, so none is fabricated; guards above each use stay as they were.
export type WorkspaceClientsView =
  | {
      status: 'ok'
      context: ClientsContext
      csrf: string | null
      rows: ClientItem[]
      fields: ClientField[]
      total: number
      page: number
      limit: number
    }
  | { status: 'signed-out' }
  | { status: 'denied' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Key carries workspaceId + validated list identity only; the query
// input holds no session/CSRF/token values (those stay server-side in the fn).
export function workspaceClientsOptions(query: WorkspaceClientsQuery) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    // QUERY-06/28 (UNBLOCK-D3): SSE-owned query — focus must not double-fetch
    // beside SSE invalidation; clients refresh only on SSE/navigation.
    refetchOnWindowFocus: false,
    queryKey: [
      'workspace-clients',
      {
        workspaceId: query.workspaceId,
        q: query.q,
        sort: query.sort,
        order: query.order,
        archived: query.archived,
        match: query.match,
        filters: query.filters,
        page: query.page,
        limit: query.limit,
      },
    ] as const,
    queryFn: () => loadWorkspaceClients({ data: query }),
    select: (result): WorkspaceClientsView =>
      result.status === 'ok'
        ? {
            status: 'ok',
            context: result.clients,
            csrf: result.csrf,
            rows: result.clients.clients,
            fields: result.clients.fields,
            total: result.clients.total,
            page: result.clients.page,
            limit: result.clients.limit,
          }
        : result,
  })
}
