import { createServerFn } from '@tanstack/react-start'
import { getRequestHeader } from '@tanstack/react-start/server'
import { privateUIFetch, publicOrigin } from './private-ui'
import { consumePublicLimit } from './public-limit'

export const completeClientEmailVerification = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: string; code: string }) => input)
  .handler(async ({ data }): Promise<{ ok: boolean; forbidden: boolean; limited: boolean }> => {
    const origin = getRequestHeader('origin')
    if (!publicOrigin || (origin !== null && origin !== publicOrigin)) return { ok: false, forbidden: true, limited: false }
    const limit = await consumePublicLimit({ route: 'verify-client-email', target: data.workspaceId })
    if (!limit.allowed) return { ok: false, forbidden: false, limited: true }
    if (typeof data.code !== 'string') return { ok: false, forbidden: false, limited: false }
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/public/client-email-verification/${encodeURIComponent(data.workspaceId)}`,
      method: 'POST',
      unauthenticated: true,
      origin: origin ?? publicOrigin,
      body: JSON.stringify({ code: data.code }),
    }).catch(() => undefined)
    return { ok: Boolean(response?.ok), forbidden: false, limited: false }
  })
