import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getCookies, getRequestHeader } from '@tanstack/react-start/server'

import type {
  CreateTransactionRequest,
  Problem,
  TransactionActionResult,
  TransactionsContext,
  UpdateTransactionFieldRequest,
  VoidTransactionRequest,
} from './private-ui-types'
import { privateUIFetch, readProblem, sessionCookieName } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type WorkspaceTransactionsLoadResult =
  | { status: 'ok'; transactions: TransactionsContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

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
    const response = await privateUIFetch({
      path: `${transactionsBase(data.workspaceId)}${suffix}`,
      method: 'GET',
      session: context.session,
      requestId: context.requestId,
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403) return { status: 'denied' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load transactions')
    }
    return {
      status: 'ok',
      transactions: (await response.json()) as TransactionsContext,
      csrf: context.csrfCookie,
    }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied stay bare discriminants: no TransactionsContext exists
// for them, so none is fabricated; guards above each use stay as they were.
export type WorkspaceTransactionsView =
  | {
      status: 'ok'
      context: TransactionsContext
      csrf: string | null
      entries: TransactionsContext['entries']
      total: number
      page: number
      limit: number
    }
  | { status: 'signed-out' }
  | { status: 'denied' }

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

export type WorkspaceTransactionActionOutcome = {
  status: number
  result: TransactionActionResult | null
  problem: Problem | null
}

async function postTransactionAction(
  path: string,
  body: CreateTransactionRequest | VoidTransactionRequest | UpdateTransactionFieldRequest,
  csrf: string,
): Promise<WorkspaceTransactionActionOutcome> {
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
    return { status: response.status, result: null, problem: (await readProblem(response)) ?? null }
  return { status: response.status, result: (await response.json()) as TransactionActionResult, problem: null }
}

export const createWorkspaceTransaction = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; body: CreateTransactionRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceTransactionActionOutcome> =>
    postTransactionAction(transactionsBase(data.workspaceId), data.body, data.csrf),
  )

export const voidWorkspaceTransaction = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator(
    (input: { workspaceId: number; entryId: string; body: VoidTransactionRequest; csrf: string }) =>
      input,
  )
  .handler(async ({ data }): Promise<WorkspaceTransactionActionOutcome> =>
    postTransactionAction(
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
  .handler(async ({ data }): Promise<WorkspaceTransactionActionOutcome> =>
    postTransactionAction(
      `${transactionsBase(data.workspaceId)}/${encodeURIComponent(data.entryId)}/update-field`,
      data.body,
      data.csrf,
    ),
  )
