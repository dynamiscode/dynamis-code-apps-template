import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  CreateNewClientRequest,
  CreateNewClientResult,
  NewClientContext,
  NewClientValidationProblem,
} from './private-ui-types'
import { loadAuthedGet, mutateAuthed, csrfCookieName, sessionCookieName } from './private-ui'
import type { PrivateUIContext } from './private-ui'
import { clearSessionCookies } from './session'

export type NewClientLoadResult =
  | { status: 'ok'; context: NewClientContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

const newClientPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/clients/new`

export const loadNewClient = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<NewClientLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const context: PrivateUIContext = {
      session: cookies[sessionCookieName],
      origin: undefined,
      requestId: getRequestHeader('x-request-id'),
    }
    const result = await loadAuthedGet<NewClientContext>(
      context,
      {
        path: newClientPath(data.workspaceId),
        deniedStatuses: [403],
        errorMessage: 'Unable to load new client',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    return {
      status: 'ok',
      context: result.data,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied stay bare discriminants: no NewClientContext exists
// for them, so none is fabricated.
export type NewClientView =
  | { status: 'ok'; workspaceId: number; canReadClients: boolean; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Key/input carry workspaceId only; the csrf returned by the fn is
// response data, never key/input material.
export function newClientOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['new-client', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadNewClient({ data: query }),
    select: (result): NewClientView =>
      result.status === 'ok'
        ? {
            status: 'ok',
            workspaceId: result.context.workspaceId,
            canReadClients: result.context.canReadClients,
            csrf: result.csrf,
          }
        : result,
  })
}

export type NewClientOutcome =
  | { status: number; result: CreateNewClientResult | null; problem: NewClientValidationProblem | null }

export const createNewClient = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; body: CreateNewClientRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<NewClientOutcome> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const context: PrivateUIContext = {
      session: getCookies()[sessionCookieName],
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
    }
    const outcome = await mutateAuthed<CreateNewClientResult>(
      context,
      { path: newClientPath(data.workspaceId), csrf: data.csrf, body: data.body },
      { onUnauthorized: () => clearSessionCookies() },
    )
    return {
      status: outcome.status,
      result: outcome.result,
      problem: outcome.problem as NewClientValidationProblem | null,
    }
  })
