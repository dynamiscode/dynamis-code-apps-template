import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getCookies, getRequestHeader } from '@tanstack/react-start/server'

import type {
  ChangeExpenseCategoryResult,
  ExpenseCategoriesContext,
  ExpenseCategoryValidationProblem,
} from './private-ui-types'
import { loadPrivateGet, peekAvailable, privateMutation, privateUIFetch, sessionCookieName } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type ExpenseCategoriesLoadResult =
  | { status: 'ok'; context: ExpenseCategoriesContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

const categoriesPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/transactions/categories`

export const loadExpenseCategories = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<ExpenseCategoriesLoadResult> => {
    const result = await loadPrivateGet<ExpenseCategoriesContext>(
      () =>
        privateUIFetch({
          path: categoriesPath(data.workspaceId),
          method: 'GET',
          session: context.session,
          requestId: context.requestId,
        }),
      {
        onUnauthorized: () => clearSessionCookies(),
        deniedStatuses: [403, 404],
        errorMessage: 'Unable to load expense categories',
      },
    )
    if (result.status !== 'ok') return result
    return {
      status: 'ok',
      context: result.data,
      csrf: context.csrfCookie,
    }
  })

// QUERY-11: component-facing shape after select. Cache stores raw load
// result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type ExpenseCategoriesView =
  | { status: 'ok'; workspaceId: number; canRead: boolean; canCreate: boolean; canUpdate: boolean; canArchive: boolean; categories: ExpenseCategoriesContext['categories']; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

// QUERY-07/14/17: shared key+fn for loader prefetch and component suspense
// read. Server identity is workspaceId only: verified loader input is
// { workspaceId } with no validateSearch/filters/page, so no filter or
// page identity exists to add. Key holds no session/CSRF/token values.
export function expenseCategoriesOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['expense-categories', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadExpenseCategories({ data: { workspaceId: query.workspaceId } }),
    select: (result): ExpenseCategoriesView =>
      result.status === 'ok' ? { status: 'ok', ...result.context, csrf: result.csrf } : result,
  })
}

export type ExpenseCategoryProblem = ExpenseCategoryValidationProblem

export type ExpenseCategoryOutcome =
  | { status: number; result: ChangeExpenseCategoryResult | null; problem: ExpenseCategoryProblem | null }

async function categoryPost(
  path: string,
  csrf: string,
  body: { name: string } | Record<string, never>,
): Promise<ExpenseCategoryOutcome> {
  const outcome = await privateMutation<ChangeExpenseCategoryResult>(
    () =>
      privateUIFetch({
        path,
        method: 'POST',
        session: getCookies()[sessionCookieName],
        csrf,
        origin: getRequestHeader('origin'),
        requestId: getRequestHeader('x-request-id'),
        body: JSON.stringify(body),
      }),
    { onUnauthorized: () => clearSessionCookies() },
  )
  return {
    status: outcome.status,
    result: outcome.result,
    problem: outcome.problem as ExpenseCategoryProblem | null,
  }
}

export type ExpenseCategoryCheckResult = { name: string; available: boolean }

// FORM-08: advisory peek only — creates and audits nothing on the Go
// side. Any non-OK response degrades to available so the client never
// blocks on a peek failure; submit-time validation stays authoritative.
export const checkExpenseCategory = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; name: string; categoryId?: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<{ available: boolean }> =>
    peekAvailable(() =>
      privateUIFetch({
        path: `${categoriesPath(data.workspaceId)}/check`,
        method: 'POST',
        session: getCookies()[sessionCookieName],
        csrf: data.csrf,
        origin: getRequestHeader('origin'),
        requestId: getRequestHeader('x-request-id'),
        body: JSON.stringify({ name: data.name, ...(data.categoryId ? { categoryId: data.categoryId } : {}) }),
      }),
      clearSessionCookies,
    ),
  )

export const createExpenseCategory = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; name: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<ExpenseCategoryOutcome> =>
    categoryPost(categoriesPath(data.workspaceId), data.csrf, { name: data.name }),
  )

export const renameExpenseCategory = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; categoryId: string; name: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<ExpenseCategoryOutcome> =>
    categoryPost(
      `${categoriesPath(data.workspaceId)}/${encodeURIComponent(data.categoryId)}/rename`,
      data.csrf,
      { name: data.name },
    ),
  )

export const archiveExpenseCategory = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; categoryId: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<ExpenseCategoryOutcome> =>
    categoryPost(
      `${categoriesPath(data.workspaceId)}/${encodeURIComponent(data.categoryId)}/archive`,
      data.csrf,
      {},
    ),
  )
