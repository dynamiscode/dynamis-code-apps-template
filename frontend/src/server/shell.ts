import { createServerFn } from '@tanstack/react-start'
import { getRequestHeader } from '@tanstack/react-start/server'

import type { ShellContext } from './private-ui-types'
import { loadAuthedGet } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { localeFromAcceptLanguage, type Locale } from '../lib/locale'

// `locale`: saved user preference when signed in; Accept-Language fallback
// when signed out (no shell), so signed-out SSR (e.g. /login lang) is right.
export type ShellLoadResult = { shell: ShellContext | null; csrf: string | null; locale: Locale }

export const loadShellContext = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId?: number }) => input)
  .handler(async ({ data, context }): Promise<ShellLoadResult> => {
    const query = data.workspaceId ? `?workspaceId=${data.workspaceId}` : ''
    const options = { onUnauthorized: () => clearSessionCookies() }
    let result = await loadAuthedGet<ShellContext>(
      context,
      { path: `/_internal/ui/v1/shell-context${query}`, deniedStatuses: data.workspaceId ? [403] : [], errorMessage: 'Unable to load shell context' },
      options,
    )
    if (result.status === 'denied' && data.workspaceId) {
      result = await loadAuthedGet<ShellContext>(
        context,
        { path: '/_internal/ui/v1/shell-context', errorMessage: 'Unable to load shell context' },
        options,
      )
    }
    if (result.status !== 'ok') return { shell: null, csrf: null, locale: localeFromAcceptLanguage(getRequestHeader('accept-language')) }
    return { shell: result.data, csrf: context.csrfCookie, locale: result.data.user.locale === 'es' ? 'es' : 'en' }
  })
