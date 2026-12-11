import { createServerFn } from '@tanstack/react-start'
import { deleteCookie, getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { Session } from './private-ui-types'
import { loadPrivateGet, privateUIFetch, readProblem, csrfCookieName, secureCookies, sessionCookieName } from './private-ui'

export const loadCurrentSession = createServerFn({ method: 'GET' }).handler(async () => {
  setResponseHeader('Cache-Control', 'private, no-store')
  const cookies = getCookies()
  const result = await loadPrivateGet<Session>(
    () =>
      privateUIFetch({
        path: '/_internal/ui/v1/session',
        method: 'GET',
        session: cookies[sessionCookieName],
        requestId: getRequestHeader('x-request-id'),
      }),
    { onUnauthorized: () => clearSessionCookies(), errorMessage: 'Unable to load session' },
  )
  if (result.status !== 'ok') return { session: null, csrf: null }
  return { session: result.data, csrf: cookies[csrfCookieName] ?? null }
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
