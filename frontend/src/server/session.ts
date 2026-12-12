import { createServerFn } from '@tanstack/react-start'
import { deleteCookie } from '@tanstack/react-start/server'
import type { Session } from './private-ui-types'
import { clearSessionOn401, fetchAuthed, loadAuthedGet, readProblem, csrfCookieName, secureCookies, sessionCookieName } from './private-ui'
import { sessionMiddleware } from './middleware'

export const loadCurrentSession = createServerFn({ method: 'GET' }).middleware([sessionMiddleware]).handler(async ({ context }) => {
  const result = await loadAuthedGet<Session>(
    context,
    { path: '/_internal/ui/v1/session', errorMessage: 'Unable to load session' },
    { onUnauthorized: () => clearSessionCookies() },
  )
  if (result.status !== 'ok') return { session: null, csrf: null }
  return { session: result.data, csrf: context.csrfCookie }
})

export const setUserLocale = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { locale: string; csrf: string }) => input)
  .handler(async ({ data, context }) => {
    const response = await fetchAuthed(context, {
      path: '/_internal/ui/v1/account/locale',
      method: 'PATCH',
      csrf: data.csrf,
      body: { locale: data.locale },
    })
    clearSessionOn401(response, clearSessionCookies)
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
