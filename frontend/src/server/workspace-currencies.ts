import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type { CurrencySettingsContext, Problem, SaveCurrencySettingsRequest } from './private-ui-types'
import { privateUIFetch, readProblem } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type WorkspaceCurrenciesLoadResult =
  | { status: 'ok'; currencies: CurrencySettingsContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

const currenciesPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/currencies`

export const loadWorkspaceCurrencies = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<WorkspaceCurrenciesLoadResult> => {
    const response = await privateUIFetch({
      path: currenciesPath(data.workspaceId),
      method: 'GET',
      session: context.session,
      requestId: context.requestId,
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403 || response.status === 404) return { status: 'denied' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load currency settings')
    }
    return {
      status: 'ok',
      currencies: (await response.json()) as CurrencySettingsContext,
      csrf: context.csrfCookie,
    }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type WorkspaceCurrenciesView =
  | { status: 'ok'; currencies: CurrencySettingsContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Server identity is workspaceId only: verified loader input is
// { workspaceId } with no validateSearch/filters/page, so no filter or
// page identity exists to add. Key holds no session/CSRF/token values.
export function workspaceCurrenciesOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['workspace-currencies', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadWorkspaceCurrencies({ data: { workspaceId: query.workspaceId } }),
    select: (result): WorkspaceCurrenciesView =>
      result.status === 'ok'
        ? { status: 'ok', currencies: result.currencies, csrf: result.csrf }
        : result,
  })
}

export type SaveWorkspaceCurrenciesResult = {
  status: number
  currencies: CurrencySettingsContext | null
  problem: Problem | null
}

export const saveWorkspaceCurrencies = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: SaveCurrencySettingsRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<SaveWorkspaceCurrenciesResult> => {
    const { workspaceId, csrf, ...body } = data
    const response = await privateUIFetch({
      path: currenciesPath(workspaceId),
      method: 'POST',
      session: context.session,
      csrf,
      origin: context.origin,
      requestId: context.requestId,
      body: JSON.stringify(body),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok)
      return { status: response.status, currencies: null, problem: (await readProblem(response)) ?? null }
    return {
      status: response.status,
      currencies: (await response.json()) as CurrencySettingsContext,
      problem: null,
    }
  })
