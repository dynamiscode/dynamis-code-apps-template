import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { CurrencySettingsContext, Problem, SaveCurrencySettingsRequest } from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type WorkspaceCurrenciesLoadResult =
  | { status: 'ok'; currencies: CurrencySettingsContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

const currenciesPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/currencies`

export const loadWorkspaceCurrencies = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<WorkspaceCurrenciesLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: currenciesPath(data.workspaceId),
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
      throw new Error(problem?.detail ?? 'Unable to load currency settings')
    }
    return {
      status: 'ok',
      currencies: (await response.json()) as CurrencySettingsContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type SaveWorkspaceCurrenciesResult = {
  status: number
  currencies: CurrencySettingsContext | null
  problem: Problem | null
}

export const saveWorkspaceCurrencies = createServerFn({ method: 'POST' })
  .validator((input: SaveCurrencySettingsRequest & { workspaceId: number; csrf: string }) => input)
  .handler(async ({ data }): Promise<SaveWorkspaceCurrenciesResult> => {
    const { workspaceId, csrf, ...body } = data
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: currenciesPath(workspaceId),
      method: 'POST',
      session: getCookies()[sessionCookieName],
      csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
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
