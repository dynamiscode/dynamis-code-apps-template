import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  ChangeExpenseCategoryResult,
  ExpenseCategoriesContext,
  ExpenseCategoryValidationProblem,
} from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type ExpenseCategoriesLoadResult =
  | { status: 'ok'; context: ExpenseCategoriesContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

const categoriesPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/transactions/categories`

export const loadExpenseCategories = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<ExpenseCategoriesLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: categoriesPath(data.workspaceId),
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403 || response.status === 404) return { status: 'denied' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load expense categories')
    }
    return {
      status: 'ok',
      context: (await response.json()) as ExpenseCategoriesContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type ExpenseCategoryProblem = ExpenseCategoryValidationProblem

export type ExpenseCategoryOutcome =
  | { status: number; result: ChangeExpenseCategoryResult | null; problem: ExpenseCategoryProblem | null }

async function categoryPost(
  path: string,
  csrf: string,
  body: { name: string } | Record<string, never>,
): Promise<ExpenseCategoryOutcome> {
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
    return {
      status: response.status,
      result: null,
      problem: ((await readProblem(response)) ?? null) as ExpenseCategoryProblem | null,
    }
  return { status: response.status, result: (await response.json()) as ChangeExpenseCategoryResult, problem: null }
}

export const createExpenseCategory = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; name: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<ExpenseCategoryOutcome> =>
    categoryPost(categoriesPath(data.workspaceId), data.csrf, { name: data.name }),
  )

export const renameExpenseCategory = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; categoryId: string; name: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<ExpenseCategoryOutcome> =>
    categoryPost(
      `${categoriesPath(data.workspaceId)}/${encodeURIComponent(data.categoryId)}/rename`,
      data.csrf,
      { name: data.name },
    ),
  )

export const archiveExpenseCategory = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; categoryId: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<ExpenseCategoryOutcome> =>
    categoryPost(
      `${categoriesPath(data.workspaceId)}/${encodeURIComponent(data.categoryId)}/archive`,
      data.csrf,
      {},
    ),
  )
