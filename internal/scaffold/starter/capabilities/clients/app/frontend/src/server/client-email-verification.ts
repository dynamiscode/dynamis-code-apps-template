import { createServerFn } from '@tanstack/react-start'
import { getRequestHeader } from '@tanstack/react-start/server'
import { privateUIFetch, publicOrigin } from './private-ui'

export const completeClientEmailVerification = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: string; code: string }) => input)
  .handler(async ({ data }): Promise<{ ok: boolean; forbidden: boolean }> => {
    const origin = getRequestHeader('origin')
    if (!publicOrigin || (origin !== null && origin !== publicOrigin)) return { ok: false, forbidden: true }
    if (typeof data.code !== 'string') return { ok: false, forbidden: false }
    const response = await privateUIFetch({
      path: `/_internal/ui/v1/public/client-email-verification/${encodeURIComponent(data.workspaceId)}`,
      method: 'POST',
      unauthenticated: true,
      origin: origin ?? publicOrigin,
      body: JSON.stringify({ code: data.code }),
    }).catch(() => undefined)
    return { ok: Boolean(response?.ok), forbidden: false }
  })
