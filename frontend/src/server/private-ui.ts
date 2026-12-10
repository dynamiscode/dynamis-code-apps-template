import type { Problem } from './private-ui-types'

const env = (globalThis as typeof globalThis & { process?: { env?: Record<string, string | undefined> } }).process?.env
const baseURL = env?.PRIVATE_UI_API_URL
const serviceCredential = env?.PRIVATE_UI_SERVICE_CREDENTIAL
const publicOrigin = env?.PUBLIC_ORIGIN

export type PrivateUIRequest = {
  path: string
  method: 'GET' | 'PATCH' | 'POST' | 'PUT' | 'DELETE'
  session?: string
  csrf?: string
  unauthenticated?: boolean
  origin?: string
  requestId?: string
  body?: BodyInit
}

export async function privateUIFetch(input: PrivateUIRequest): Promise<Response> {
  if (typeof window !== 'undefined') throw new Error('Private UI API adapter is server-only')
  if (!baseURL || !serviceCredential || !publicOrigin) {
    throw new Error('Private UI API server configuration is missing')
  }
  if (!input.path.startsWith('/') || input.path.startsWith('//')) {
    throw new Error('Private UI API path must be absolute and same-service')
  }

  const headers = new Headers({
    Authorization: `Bearer ${serviceCredential}`,
    Accept: 'application/json, application/problem+json',
  })
  if (input.session) headers.set('Cookie', `session=${input.session}`)
  if (input.requestId) headers.set('X-Request-ID', input.requestId)
  if (input.body !== undefined) headers.set('Content-Type', 'application/json')
  if (input.method !== 'GET') {
    if (input.origin !== publicOrigin) throw new Error('Request origin does not match configured public origin')
    headers.set('Origin', input.origin)
    // Unauthenticated mutations (sign-in) carry the exact origin but no
    // session or CSRF token; Go has no session to bind a token to yet.
    if (input.unauthenticated) {
      if (input.session || input.csrf) throw new Error('Unauthenticated mutation must not carry session or CSRF token')
    } else {
      if (!input.session || !input.csrf) throw new Error('Authenticated mutation requires session and CSRF token')
      headers.set('X-CSRF-Token', input.csrf)
    }
  }

  const url = new URL(input.path, baseURL)
  if (url.origin !== new URL(baseURL).origin) throw new Error('Private UI API path escaped configured service')
  return fetch(url, {
    method: input.method,
    headers,
    body: input.body,
    cache: 'no-store',
    redirect: 'manual',
  })
}

export async function readProblem(response: Response): Promise<Problem | undefined> {
  if (response.headers.get('content-type')?.split(';', 1)[0] !== 'application/problem+json') return undefined
  return (await response.json()) as Problem
}
