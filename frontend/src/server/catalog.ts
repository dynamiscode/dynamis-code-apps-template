import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  ArchiveCatalogEntryRequest,
  CatalogEntryResult,
  CatalogPriceInput,
  CatalogPriceResult,
  CreateCatalogEntryRequest,
  DeleteCatalogEntryResult,
  DeleteCatalogEntryRequest,
  DeleteCatalogPriceRequest,
  DeleteCatalogPriceResult,
  Problem,
  UpdateCatalogEntryRequest,
  UpdateCatalogEntryResult,
  UpdateCatalogPriceRequest,
  UpdateCatalogPriceResult,
  WorkspaceCatalogContext,
} from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type WorkspaceCatalogLoadResult =
  | { status: 'ok'; context: WorkspaceCatalogContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

const catalogPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/catalog`

export const loadWorkspaceCatalog = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<WorkspaceCatalogLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: catalogPath(data.workspaceId),
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403) return { status: 'denied' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load catalog')
    }
    return {
      status: 'ok',
      context: (await response.json()) as WorkspaceCatalogContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// `context`/`csrf` are flattened out of the ok branch so the route reads
// one shape for ok/denied/signed-out instead of narrowing the union.
export type WorkspaceCatalogView = {
  status: WorkspaceCatalogLoadResult['status']
  context: WorkspaceCatalogContext | null
  csrf: string
}

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Server identity is workspaceId only: the fn GETs the whole catalog
// (active + archived entries, prices, currencies) with no entry or
// includeArchived param — `?entry=` detail is a client find over that
// payload and includeArchived/status is the TABLE client filter, so
// neither belongs in the key. Key holds no session/CSRF/token values.
export type WorkspaceCatalogQuery = {
  workspaceId: number
}

export function workspaceCatalogOptions(query: WorkspaceCatalogQuery) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['workspace-catalog', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadWorkspaceCatalog({ data: { workspaceId: query.workspaceId } }),
    select: (result): WorkspaceCatalogView => ({
      status: result.status,
      context: result.status === 'ok' ? result.context : null,
      csrf: result.status === 'ok' ? (result.csrf ?? '') : '',
    }),
  })
}

export type WorkspaceCatalogOutcome<T> =
  | { status: number; result: T | null; problem: Problem | null }

async function catalogPost<T>(
  path: string,
  csrf: string,
  body: Record<string, unknown>,
): Promise<WorkspaceCatalogOutcome<T>> {
  setResponseHeader('Cache-Control', 'private, no-store')
  const response = await privateUIFetch({
    path,
    method: 'POST',
    session: getCookies()[sessionCookieName],
    csrf,
    origin: getRequestHeader('origin'),
    requestId: getRequestHeader('x-request-id'),
    body: JSON.stringify(body),
  })
  if (response.status === 401) clearSessionCookies()
  if (!response.ok)
    return { status: response.status, result: null, problem: ((await readProblem(response)) ?? null) as Problem | null }
  return { status: response.status, result: (await response.json()) as T, problem: null }
}

export const createWorkspaceCatalogEntry = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; body: CreateCatalogEntryRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceCatalogOutcome<CatalogEntryResult>> =>
    catalogPost<CatalogEntryResult>(catalogPath(data.workspaceId), data.csrf, data.body),
  )

export const updateWorkspaceCatalogEntry = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; entryId: string; body: UpdateCatalogEntryRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceCatalogOutcome<UpdateCatalogEntryResult>> =>
    catalogPost<UpdateCatalogEntryResult>(
      `${catalogPath(data.workspaceId)}/${encodeURIComponent(data.entryId)}/edit`,
      data.csrf,
      data.body,
    ),
  )

export const archiveWorkspaceCatalogEntry = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; entryId: string; body: ArchiveCatalogEntryRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceCatalogOutcome<{ archived: boolean }>> =>
    catalogPost<{ archived: boolean }>(
      `${catalogPath(data.workspaceId)}/${encodeURIComponent(data.entryId)}/archive`,
      data.csrf,
      data.body,
    ),
  )

export const deleteWorkspaceCatalogEntry = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; entryId: string; body: DeleteCatalogEntryRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceCatalogOutcome<DeleteCatalogEntryResult>> =>
    catalogPost<DeleteCatalogEntryResult>(
      `${catalogPath(data.workspaceId)}/${encodeURIComponent(data.entryId)}/delete`,
      data.csrf,
      data.body,
    ),
  )

export const addWorkspaceCatalogPrice = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; entryId: string; body: CatalogPriceInput; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceCatalogOutcome<CatalogPriceResult>> =>
    catalogPost<CatalogPriceResult>(
      `${catalogPath(data.workspaceId)}/${encodeURIComponent(data.entryId)}/prices`,
      data.csrf,
      data.body,
    ),
  )

export const updateWorkspaceCatalogPrice = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; entryId: string; priceId: string; body: UpdateCatalogPriceRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceCatalogOutcome<UpdateCatalogPriceResult>> =>
    catalogPost<UpdateCatalogPriceResult>(
      `${catalogPath(data.workspaceId)}/${encodeURIComponent(data.entryId)}/prices/${encodeURIComponent(data.priceId)}/edit`,
      data.csrf,
      data.body,
    ),
  )

export const deleteWorkspaceCatalogPrice = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; entryId: string; priceId: string; body: DeleteCatalogPriceRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceCatalogOutcome<DeleteCatalogPriceResult>> =>
    catalogPost<DeleteCatalogPriceResult>(
      `${catalogPath(data.workspaceId)}/${encodeURIComponent(data.entryId)}/prices/${encodeURIComponent(data.priceId)}/delete`,
      data.csrf,
      data.body,
    ),
  )
