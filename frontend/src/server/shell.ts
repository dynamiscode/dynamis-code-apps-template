import { createServerFn } from '@tanstack/react-start'

import type { ShellContext } from './private-ui-types'
import { loadPrivateGet, privateUIFetch } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type ShellLoadResult = { shell: ShellContext | null; csrf: string | null }

export const loadShellContext = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId?: number }) => input)
  .handler(async ({ data, context }): Promise<ShellLoadResult> => {
    const query = data.workspaceId ? `?workspaceId=${data.workspaceId}` : ''
    const result = await loadPrivateGet<ShellContext>(
      () =>
        privateUIFetch({
          path: `/_internal/ui/v1/shell-context${query}`,
          method: 'GET',
          session: context.session,
          requestId: context.requestId,
        }),
      { onUnauthorized: () => clearSessionCookies(), errorMessage: 'Unable to load shell context' },
    )
    if (result.status !== 'ok') return { shell: null, csrf: null }
    return { shell: result.data, csrf: context.csrfCookie }
  })
