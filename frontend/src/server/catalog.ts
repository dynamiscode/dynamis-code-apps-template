import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import type {
  CatalogArchiveSelection,
  CatalogEntryResult,
  CatalogPriceInput,
  CatalogPriceResult,
  CreateCatalogEntryRequest,
  DeleteCatalogEntryResult,
  DeleteCatalogEntryRequest,
  DeleteCatalogPriceRequest,
  DeleteCatalogPriceResult,
  MutationOutcome,
  PostSelectView,
  Problem,
  UpdateCatalogEntryRequest,
  UpdateCatalogEntryResult,
  UpdateCatalogPriceRequest,
  UpdateCatalogPriceResult,
  WorkspaceCatalogContext,
} from './private-ui-types'
import { fetchAuthed, loadPrivateGet, privateMutation } from './private-ui'
import type { PrivateUIContext } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type WorkspaceCatalogLoadResult = PostSelectView<{ context: WorkspaceCatalogContext; csrf: string | null }>

const catalogPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/catalog`

export const loadWorkspaceCatalog = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceCatalogLoadResult> => {
    const result = await loadPrivateGet<WorkspaceCatalogContext>(
      () =>
        fetchAuthed(
          context,
          { path: `${catalogPath(data.workspaceId)}/context`, method: 'GET' },
        ),
      {
        onUnauthorized: () => clearSessionCookies(),
        deniedStatuses: [403],
        errorMessage: 'Unable to load catalog',
      },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', context: result.data, csrf: context.csrfCookie }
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

export type WorkspaceCatalogOutcome<T> = MutationOutcome<T>

async function catalogPost<T>(
  context: PrivateUIContext,
  path: string,
  csrf: string,
  body: Record<string, unknown>,
): Promise<WorkspaceCatalogOutcome<T>> {
  return privateMutation<T>(
    () =>
      fetchAuthed(
        context,
        { path, method: 'POST', csrf, body: JSON.stringify(body) },
      ),
    { onUnauthorized: () => clearSessionCookies() },
  )
}

export const createWorkspaceCatalogEntry = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; body: CreateCatalogEntryRequest; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceCatalogOutcome<CatalogEntryResult>> =>
    catalogPost<CatalogEntryResult>(context, catalogPath(data.workspaceId), data.csrf, data.body),
  )

export const updateWorkspaceCatalogEntry = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; entryId: string; body: UpdateCatalogEntryRequest; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceCatalogOutcome<UpdateCatalogEntryResult>> =>
    catalogPost<UpdateCatalogEntryResult>(
      context,
      `${catalogPath(data.workspaceId)}/${encodeURIComponent(data.entryId)}/edit`,
      data.csrf,
      data.body,
    ),
  )

export const archiveWorkspaceCatalogEntry = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; entryId: string; body: CatalogArchiveSelection; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceCatalogOutcome<{ entryId: string }>> =>
    catalogPost<{ entryId: string }>(
      context,
      `${catalogPath(data.workspaceId)}/${encodeURIComponent(data.entryId)}/${data.body.archived ? 'archive' : 'unarchive'}`,
      data.csrf,
      data.body.archived ? data.body : {},
    ),
  )

export const deleteWorkspaceCatalogEntry = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; entryId: string; body: DeleteCatalogEntryRequest; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceCatalogOutcome<DeleteCatalogEntryResult>> =>
    catalogPost<DeleteCatalogEntryResult>(
      context,
      `${catalogPath(data.workspaceId)}/${encodeURIComponent(data.entryId)}/delete`,
      data.csrf,
      data.body,
    ),
  )

export const addWorkspaceCatalogPrice = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; entryId: string; body: CatalogPriceInput; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceCatalogOutcome<CatalogPriceResult>> =>
    catalogPost<CatalogPriceResult>(
      context,
      `${catalogPath(data.workspaceId)}/${encodeURIComponent(data.entryId)}/prices`,
      data.csrf,
      data.body,
    ),
  )

export const updateWorkspaceCatalogPrice = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; entryId: string; priceId: string; body: UpdateCatalogPriceRequest; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceCatalogOutcome<UpdateCatalogPriceResult>> =>
    catalogPost<UpdateCatalogPriceResult>(
      context,
      `${catalogPath(data.workspaceId)}/${encodeURIComponent(data.entryId)}/prices/${encodeURIComponent(data.priceId)}/edit`,
      data.csrf,
      data.body,
    ),
  )

export const deleteWorkspaceCatalogPrice = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; entryId: string; priceId: string; body: DeleteCatalogPriceRequest; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceCatalogOutcome<DeleteCatalogPriceResult>> =>
    catalogPost<DeleteCatalogPriceResult>(
      context,
      `${catalogPath(data.workspaceId)}/${encodeURIComponent(data.entryId)}/prices/${encodeURIComponent(data.priceId)}/delete`,
      data.csrf,
      data.body,
    ),
  )
