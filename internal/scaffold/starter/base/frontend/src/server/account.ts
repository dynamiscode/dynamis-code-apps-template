import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { AccountContext, AccountUser, Problem, SetAccountLocaleRequest, UpdateAccountRequest, UpdateNotificationPreferenceRequest } from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type AccountLoadResult =
  | { status: 'ok'; account: AccountContext; csrf: string | null }
  | { status: 'signed-out' }

export const loadAccount = createServerFn({ method: 'GET' }).handler(async (): Promise<AccountLoadResult> => {
  setResponseHeader('Cache-Control', 'private, no-store')
  const cookies = getCookies()
  const response = await privateUIFetch({
    path: '/_internal/ui/v1/account',
    method: 'GET',
    session: cookies[sessionCookieName],
    requestId: getRequestHeader('x-request-id'),
  })
  if (response.status === 401) {
    clearSessionCookies()
    return { status: 'signed-out' }
  }
  if (!response.ok) {
    const problem = await readProblem(response)
    throw new Error(problem?.detail ?? 'Unable to load account')
  }
  return {
    status: 'ok',
    account: (await response.json()) as AccountContext,
    csrf: cookies[csrfCookieName] ?? null,
  }
})

export type UpdateAccountResult = { status: number; user: AccountUser | null; problem: Problem | null }

export const updateAccountProfile = createServerFn({ method: 'POST' })
  .validator((input: UpdateAccountRequest & { csrf: string }) => input)
  .handler(async ({ data }): Promise<UpdateAccountResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const { csrf, ...body } = data
    const response = await privateUIFetch({
      path: '/_internal/ui/v1/account',
      method: 'PATCH',
      session: getCookies()[sessionCookieName],
      csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify(body),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) return { status: response.status, user: null, problem: (await readProblem(response)) ?? null }
    return { status: response.status, user: (await response.json()) as AccountUser, problem: null }
  })

export type UpdateNotificationPreferenceResult = { status: number; problem: Problem | null }

export const updateNotificationPreference = createServerFn({ method: 'POST' })
  .validator((input: UpdateNotificationPreferenceRequest & { csrf: string }) => input)
  .handler(async ({ data }): Promise<UpdateNotificationPreferenceResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const { csrf, ...body } = data
    const response = await privateUIFetch({
      path: '/_internal/ui/v1/account/notification-preferences',
      method: 'PATCH',
      session: getCookies()[sessionCookieName],
      csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify(body),
    })
    if (response.status === 401) clearSessionCookies()
    return { status: response.status, problem: response.ok ? null : ((await readProblem(response)) ?? null) }
  })

export type UpdateAccountLocaleResult = { status: number; problem: Problem | null }

export const updateAccountLocale = createServerFn({ method: 'POST' })
  .validator((input: SetAccountLocaleRequest & { csrf: string }) => input)
  .handler(async ({ data }): Promise<UpdateAccountLocaleResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const { csrf, ...body } = data
    const response = await privateUIFetch({
      path: '/_internal/ui/v1/account/locale',
      method: 'PATCH',
      session: getCookies()[sessionCookieName],
      csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify(body),
    })
    if (response.status === 401) clearSessionCookies()
    return { status: response.status, problem: response.ok ? null : ((await readProblem(response)) ?? null) }
  })
