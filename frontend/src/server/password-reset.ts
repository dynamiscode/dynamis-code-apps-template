import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { PasswordResetRequest } from './private-ui-types'
import { privateUIFetch, readProblem } from './private-ui'

export type PasswordResetOutcome =
  | { outcome: 'accepted' }
  | { outcome: 'error'; status: number; code: string | undefined; detail: string | undefined }

// Unauthenticated mutation like sign-in: exact origin only, no session/CSRF.
// Go answers identically for known and unknown emails, so this outcome
// cannot reveal whether an account exists.
export const requestPasswordReset = createServerFn({ method: 'POST' })
  .validator((input: PasswordResetRequest) => input)
  .handler(async ({ data }): Promise<PasswordResetOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    // Direct privateUIFetch (not fetchAuthed): unauthenticated request carries no session/CSRF pair.
    const response = await privateUIFetch({
      path: '/_internal/ui/v1/auth/password-reset',
      method: 'POST',
      unauthenticated: true,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify({ email: data.email }),
    })
    if (!response.ok) {
      const problem = await readProblem(response)
      return { outcome: 'error', status: response.status, code: problem?.code, detail: problem?.detail }
    }
    return { outcome: 'accepted' }
  })

export const handlePasswordResetForm = createServerOnlyFn(async (request: Request): Promise<Response> => {
  let state = 'error'
  try {
    const form = await request.formData()
    const email = form.get('email')
    if (typeof email !== 'string') {
      state = 'invalid'
    } else {
      // Direct privateUIFetch (not fetchAuthed): unauthenticated request carries no session/CSRF pair.
      const response = await privateUIFetch({
        path: '/_internal/ui/v1/auth/password-reset',
        method: 'POST',
        unauthenticated: true,
        origin: request.headers.get('origin') ?? undefined,
        requestId: request.headers.get('x-request-id') ?? undefined,
        body: JSON.stringify({ email }),
      })
      if (response.ok) state = 'sent'
      else if ((await readProblem(response))?.code === 'invalid-email') state = 'invalid'
    }
  } catch {
    state = 'error'
  }
  return new Response(null, {
    status: 303,
    headers: { Location: `/password-reset?state=${state}`, 'Cache-Control': 'private, no-store' },
  })
})
