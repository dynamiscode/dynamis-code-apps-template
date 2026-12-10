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
  setupCsrfCookie?: string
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
  else if (input.setupCsrfCookie) headers.set('Cookie', `setup_csrf=${input.setupCsrfCookie}`)
  if (input.requestId) headers.set('X-Request-ID', input.requestId)
  if (input.body !== undefined) headers.set('Content-Type', 'application/json')
  if (input.method !== 'GET') {
    if (input.origin !== publicOrigin) throw new Error('Request origin does not match configured public origin')
    headers.set('Origin', input.origin)
    // Authenticated mutations need session + CSRF. The one unauthenticated
    // mutation (first-owner setup) instead carries the setup CSRF cookie
    // (server-read) plus the client-supplied header value; Go compares the
    // pair. The cookie is never copied into the header here.
    const csrf = input.csrf
    if (input.session) {
      if (!csrf) throw new Error('Authenticated mutation requires CSRF token')
    } else if (!input.setupCsrfCookie || !csrf) {
      throw new Error('Unauthenticated mutation requires setup CSRF pair')
    }
    headers.set('X-CSRF-Token', csrf)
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
