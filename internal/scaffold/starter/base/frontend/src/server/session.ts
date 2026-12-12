import { createServerFn } from '@tanstack/react-start'
import { deleteCookie, getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { Session } from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, secureCookies, sessionCookieName } from './private-ui'

export const loadCurrentSession = createServerFn({ method: 'GET' }).handler(async () => {
  setResponseHeader('Cache-Control', 'private, no-store')
  const cookies = getCookies()
  const response = await privateUIFetch({
    path: '/_internal/ui/v1/session',
    method: 'GET',
    session: cookies[sessionCookieName],
    requestId: getRequestHeader('x-request-id'),
  })
  if (response.status === 401) {
    clearSessionCookies()
    return { session: null, csrf: null }
  }
  if (!response.ok) {
    const problem = await readProblem(response)
    throw new Error(problem?.detail ?? 'Unable to load session')
  }
  return {
    session: (await response.json()) as Session,
    csrf: cookies[csrfCookieName] ?? null,
  }
})

export const setUserLocale = createServerFn({ method: 'POST' })
  .validator((input: { locale: string; csrf: string }) => input)
  .handler(async ({ data }) => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: '/_internal/ui/v1/account/locale',
      method: 'PATCH',
      session: getCookies()[sessionCookieName],
      csrf: data.csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify({ locale: data.locale }),
    })
    if (response.status === 401) clearSessionCookies()
    return {
      status: response.status,
      problem: await readProblem(response),
    }
  })

export function clearSessionCookies() {
  const options = { path: '/', secure: secureCookies, httpOnly: true, sameSite: 'lax' as const }
  deleteCookie(sessionCookieName, options)
  deleteCookie(csrfCookieName, options)
}
