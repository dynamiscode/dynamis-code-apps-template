import { createServerFn } from '@tanstack/react-start'
import { deleteCookie, getCookies, getRequestHeader, setCookie, setResponseHeader } from '@tanstack/react-start/server'
import type { CreateFirstOwnerRequest, CreateFirstOwnerResponse, Problem, SetupStatus } from './private-ui-types'
import { privateUIFetch, readProblem } from './private-ui'

export type SetupLoadResult = { status: SetupStatus; csrf: string | null }

export const loadSetupStatus = createServerFn({ method: 'GET' }).handler(async (): Promise<SetupLoadResult> => {
  setResponseHeader('Cache-Control', 'private, no-store')
  const response = await privateUIFetch({
    path: '/_internal/ui/v1/setup',
    method: 'GET',
    requestId: getRequestHeader('x-request-id'),
  })
  if (!response.ok) {
    const problem = await readProblem(response)
    throw new Error(problem?.detail ?? 'Unable to load setup status')
  }
  const status = (await response.json()) as SetupStatus
  if (status.available && status.csrfToken) {
    // Double-submit setup CSRF: HttpOnly cookie set here, token echoed by the
    // client as X-CSRF-Token on the create mutation. Ten-minute life mirrors
    // the legacy setup form.
    setCookie('__Host-setup-csrf', status.csrfToken, {
      path: '/',
      secure: true,
      httpOnly: true,
      sameSite: 'lax',
      maxAge: 600,
    })
  }
  return { status, csrf: status.available ? status.csrfToken : null }
})

export type CreateFirstOwnerInput = CreateFirstOwnerRequest & { csrf: string }

export type CreateFirstOwnerResult = { status: number; problem: Problem | null }

export const createFirstOwner = createServerFn({ method: 'POST' })
  .validator((input: CreateFirstOwnerInput) => input)
  .handler(async ({ data }): Promise<CreateFirstOwnerResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const { csrf, ...body } = data
    const response = await privateUIFetch({
      path: '/_internal/ui/v1/setup',
      method: 'POST',
      csrf,
      setupCsrfCookie: getCookies()['__Host-setup-csrf'],
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify(body),
    })
    if (response.ok) {
      // Go returns the raw session/CSRF secrets only to this service. They
      // become host-only browser cookies here and never reach page data.
      const created = (await response.json()) as CreateFirstOwnerResponse
      const options = {
        path: '/',
        secure: true,
        httpOnly: true,
        sameSite: 'lax' as const,
        expires: new Date(created.expiresAt),
      }
      setCookie('__Host-session', created.sessionSecret, options)
      setCookie('__Host-csrf', created.csrfSecret, options)
      deleteCookie('__Host-setup-csrf', { path: '/', secure: true, httpOnly: true, sameSite: 'lax' })
      return { status: response.status, problem: null }
    }
    return { status: response.status, problem: (await readProblem(response)) ?? null }
  })
