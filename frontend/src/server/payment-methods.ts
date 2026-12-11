import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'

import type {
  Problem,
  SaveWorkspacePaymentMethodRequest,
  SaveWorkspacePaymentMethodResult,
  WorkspacePaymentMethodsContext,
} from './private-ui-types'
import { privateUIFetch, readProblem } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export type WorkspacePaymentMethodsLoadResult =
  | { status: 'ok'; context: WorkspacePaymentMethodsContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

const paymentMethodsPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/transactions/payment-methods`

export const loadWorkspacePaymentMethods = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<WorkspacePaymentMethodsLoadResult> => {
    const response = await privateUIFetch({
      path: paymentMethodsPath(data.workspaceId),
      method: 'GET',
      session: context.session,
      requestId: context.requestId,
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403) return { status: 'denied' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load payment methods')
    }
    return {
      status: 'ok',
      context: (await response.json()) as WorkspacePaymentMethodsContext,
      csrf: context.csrfCookie,
    }
  })

// QUERY-11: component-facing shape after select. Cache stores raw load
// result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type WorkspacePaymentMethodsView =
  | { status: 'ok'; workspaceId: number; canRead: boolean; canCreate: boolean; canUpdate: boolean; methods: WorkspacePaymentMethodsContext['methods']; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

// QUERY-07/14/17: shared key+fn for loader prefetch and component suspense
// read. Server identity is workspaceId only: verified loader input is
// { workspaceId } with no validateSearch/filters/page, so no filter or
// page identity exists to add. Key holds no session/CSRF/token values.
export function workspacePaymentMethodsOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['workspace-payment-methods', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadWorkspacePaymentMethods({ data: { workspaceId: query.workspaceId } }),
    select: (result): WorkspacePaymentMethodsView =>
      result.status === 'ok' ? { status: 'ok', ...result.context, csrf: result.csrf } : result,
  })
}

export type WorkspacePaymentMethodOutcome<T> =
  | { status: number; result: T | null; problem: Problem | null }

export type WorkspacePaymentMethodCheckResult = { name: string; available: boolean }

// FORM-08: advisory peek only — creates, seeds, and audits nothing on
// the Go side. Any non-OK response degrades to available so the client
// never blocks on a peek failure; submit-time validation stays
// authoritative.
export const checkWorkspacePaymentMethod = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; name: string; id?: string; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<{ available: boolean }> => {
    const response = await privateUIFetch({
      path: `${paymentMethodsPath(data.workspaceId)}/check`,
      method: 'POST',
      session: context.session,
      csrf: data.csrf,
      origin: context.origin,
      requestId: context.requestId,
      body: JSON.stringify({ name: data.name, ...(data.id ? { id: data.id } : {}) }),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok) return { available: true }
    const result = (await response.json().catch(() => null)) as WorkspacePaymentMethodCheckResult | null
    return { available: result?.available !== false }
  })

export const saveWorkspacePaymentMethod = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; body: SaveWorkspacePaymentMethodRequest; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<WorkspacePaymentMethodOutcome<SaveWorkspacePaymentMethodResult>> => {
    const response = await privateUIFetch({
      path: paymentMethodsPath(data.workspaceId),
      method: 'POST',
      session: context.session,
      csrf: data.csrf,
      origin: context.origin,
      requestId: context.requestId,
      body: JSON.stringify(data.body),
    })
    if (response.status === 401) clearSessionCookies()
    if (!response.ok)
      return { status: response.status, result: null, problem: ((await readProblem(response)) ?? null) as Problem | null }
    return { status: response.status, result: (await response.json()) as SaveWorkspacePaymentMethodResult, problem: null }
  })
