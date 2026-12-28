import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  CancelTransactionRequest,
  CheckTransactionRequest,
  CheckTransactionResult,
  CreateTransactionRequest,
  Problem,
  TransactionActionResult,
  TransactionsContext,
  UpdateTransactionFieldRequest,
  VoidTransactionRequest,
} from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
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

export const loadWorkspaceTransactions = createServerFn({ method: 'GET' })
  .validator((input: WorkspaceTransactionsQuery) => input)
  .handler(async ({ data }): Promise<WorkspaceTransactionsLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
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
      throw new Error(problem?.detail ?? 'Unable to load transactions')
    }
    return {
      status: 'ok',
      transactions: (await response.json()) as TransactionsContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type WorkspaceTransactionActionOutcome = {
  status: number
  result: TransactionActionResult | null
  problem: Problem | null
}

async function postTransactionAction<T = TransactionActionResult>(
  path: string,
  body: CreateTransactionRequest | CheckTransactionRequest | CancelTransactionRequest | VoidTransactionRequest | UpdateTransactionFieldRequest,
  csrf: string,
) {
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
    return { status: response.status, result: null, problem: (await readProblem(response)) ?? null }
  return { status: response.status, result: (await response.json()) as T, problem: null }
}

export const createWorkspaceTransaction = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; body: CreateTransactionRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceTransactionActionOutcome> =>
    postTransactionAction(transactionsBase(data.workspaceId), data.body, data.csrf),
  )

export const checkWorkspaceTransaction = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; requestId: string; cancelIfUncommitted?: boolean; csrf: string }) => input)
  .handler(async ({ data }) =>
    postTransactionAction<CheckTransactionResult>(
      transactionsBase(data.workspaceId),
      data.cancelIfUncommitted === true
        ? { cancelIfUncommitted: true, requestId: data.requestId }
        : { checkOnly: true, requestId: data.requestId },
      data.csrf,
    ),
  )

export const voidWorkspaceTransaction = createServerFn({ method: 'POST' })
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

export const updateWorkspaceTransactionField = createServerFn({ method: 'POST' })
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
