import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type {
  CancelTransactionRequest,
  CheckTransactionRequest,
  CheckTransactionResult,
  CreateTransactionRequest,
  MutationOutcome,
  PostSelectView,
  Problem,
  TransactionActionResult,
  TransactionsContext,
  UpdateTransactionFieldRequest,
  VoidTransactionRequest,
} from './private-ui-types'
import { loadAuthedGet, mutateAuthed } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type WorkspaceTransactionsLoadResult = PostSelectView<{ transactions: TransactionsContext; csrf: string | null }>

export type WorkspaceTransactionsQuery = {
  workspaceId: number
  q?: string
  direction?: string
  payment_method?: string
  category_id?: string
  client_id?: string
  entry_id?: string
  refund_of_entry_id?: string
  from?: string
  to?: string
  sort?: string
  order?: string
  page?: number
  limit?: number
  details?: string
  client_q?: string
  client_page?: number
}

const transactionsBase = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/transactions`

export const loadWorkspaceTransactions = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: WorkspaceTransactionsQuery) => input)
  .handler(async ({ data, context }): Promise<WorkspaceTransactionsLoadResult> => {
    const params = new URLSearchParams()
    for (const key of [
      'q',
      'direction',
      'payment_method',
      'category_id',
      'client_id',
      'entry_id',
      'refund_of_entry_id',
      'from',
      'to',
      'sort',
      'order',
      'details',
      'client_q',
    ] as const) {
      if (data[key]) params.set(key, data[key] as string)
    }
    if (data.page) params.set('page', String(data.page))
    if (data.limit) params.set('limit', String(data.limit))
    if (data.client_page) params.set('client_page', String(data.client_page))
    const suffix = params.toString() ? `?${params.toString()}` : ''
    const result = await loadAuthedGet<TransactionsContext>(
      context,
      {
        path: `${transactionsBase(data.workspaceId)}${suffix}`,
        deniedStatuses: [403],
        errorMessage: 'Unable to load transactions',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', transactions: result.data, csrf: context.csrfCookie }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied stay bare discriminants: no TransactionsContext exists
// for them, so none is fabricated; guards above each use stay as they were.
export type WorkspaceTransactionsView = PostSelectView<{
  context: TransactionsContext
  csrf: string | null
  entries: TransactionsContext['entries']
  total: number
  page: number
  limit: number
}>

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Key carries workspaceId + validated list identity only; the query
// input holds no session/CSRF/token values (those stay server-side in the fn).
export function workspaceTransactionsOptions(query: WorkspaceTransactionsQuery) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: [
      'workspace-transactions',
      {
        workspaceId: query.workspaceId,
        q: query.q,
        direction: query.direction,
        payment_method: query.payment_method,
        category_id: query.category_id,
        client_id: query.client_id,
        entry_id: query.entry_id,
        refund_of_entry_id: query.refund_of_entry_id,
        from: query.from,
        to: query.to,
        sort: query.sort,
        order: query.order,
        page: query.page,
        limit: query.limit,
        details: query.details,
        client_q: query.client_q,
        client_page: query.client_page,
      },
    ] as const,
    queryFn: () => loadWorkspaceTransactions({ data: query }),
    select: (result): WorkspaceTransactionsView =>
      result.status === 'ok'
        ? {
            status: 'ok',
            context: result.transactions,
            csrf: result.csrf,
            entries: result.transactions.entries,
            total: result.transactions.total,
            page: result.transactions.page,
            limit: result.transactions.limit,
          }
        : result,
  })
}

export type WorkspaceTransactionActionOutcome = MutationOutcome<TransactionActionResult>

async function postTransactionAction(
  context: { session: string | undefined; origin: string | undefined; requestId: string | undefined },
  path: string,
  body: CreateTransactionRequest | VoidTransactionRequest | UpdateTransactionFieldRequest,
  csrf: string,
): Promise<WorkspaceTransactionActionOutcome> {
  return mutateAuthed<TransactionActionResult>(
    context,
    { path, csrf, body },
    { onUnauthorized: () => clearSessionCookies() },
  )
}

export const createWorkspaceTransaction = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; body: CreateTransactionRequest; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceTransactionActionOutcome> =>
    postTransactionAction(context, transactionsBase(data.workspaceId), data.body, data.csrf),
  )

export const checkWorkspaceTransaction = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; requestId: string; cancelIfUncommitted?: boolean; csrf: string }) => input)
  .handler(async ({ data, context }) => {
    const body: CheckTransactionRequest | CancelTransactionRequest = data.cancelIfUncommitted === true
      ? { cancelIfUncommitted: true, requestId: data.requestId }
      : { checkOnly: true, requestId: data.requestId }
    return mutateAuthed<CheckTransactionResult>(
      context,
      { path: transactionsBase(data.workspaceId), csrf: data.csrf, body },
      { onUnauthorized: () => clearSessionCookies() },
    )
  })

export const voidWorkspaceTransaction = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator(
    (input: { workspaceId: number; entryId: string; body: VoidTransactionRequest; csrf: string }) =>
      input,
  )
  .handler(async ({ data, context }): Promise<WorkspaceTransactionActionOutcome> =>
    postTransactionAction(
      context,
      `${transactionsBase(data.workspaceId)}/${encodeURIComponent(data.entryId)}/void`,
      data.body,
      data.csrf,
    ),
  )

export const updateWorkspaceTransactionField = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator(
    (input: {
      workspaceId: number
      entryId: string
      body: UpdateTransactionFieldRequest
      csrf: string
    }) => input,
  )
  .handler(async ({ data, context }): Promise<WorkspaceTransactionActionOutcome> =>
    postTransactionAction(
      context,
      `${transactionsBase(data.workspaceId)}/${encodeURIComponent(data.entryId)}/update-field`,
      data.body,
      data.csrf,
    ),
  )
