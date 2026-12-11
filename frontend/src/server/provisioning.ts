import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  CreateProvisioningCredentialRequest,
  ProvisioningCredentialResult,
  RevokeProvisioningCredentialRequest,
  SetProvisioningDefaultRoleRequest,
  WorkspaceProvisioningContext,
} from './private-ui-types'
import { loadPrivateGet, privateMutation, privateUIFetch, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type WorkspaceProvisioningLoadResult =
  | { status: 'ok'; context: WorkspaceProvisioningContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

const provisioningPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/provisioning`

export const loadWorkspaceProvisioning = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<WorkspaceProvisioningLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const result = await loadPrivateGet<WorkspaceProvisioningContext>(
      () =>
        privateUIFetch({
          path: provisioningPath(data.workspaceId),
          method: 'GET',
          session: cookies[sessionCookieName],
          requestId: getRequestHeader('x-request-id'),
        }),
      {
        onUnauthorized: () => clearSessionCookies(),
        deniedStatuses: [403],
        errorMessage: 'Unable to load SCIM provisioning',
      },
    )
    if (result.status !== 'ok') return result
    return { status: 'ok', context: result.data, csrf: cookies[csrfCookieName] ?? null }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
export type WorkspaceProvisioningView =
  | { status: 'ok'; context: WorkspaceProvisioningContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

// QUERY-07/14: shared key+fn for loader prefetch and component suspense
// read. Key carries workspaceId only; the query input holds no session/CSRF/token
// values (those stay server-side in the fn).
export function workspaceProvisioningOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['workspace-provisioning', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadWorkspaceProvisioning({ data: { workspaceId: query.workspaceId } }),
    select: (result): WorkspaceProvisioningView =>
      result.status === 'ok'
        ? { status: 'ok', context: result.context, csrf: result.csrf }
        : result,
  })
}

export type WorkspaceProvisioningOutcome =
  | { status: number; result: ProvisioningCredentialResult | null; problem: { code?: string; detail?: string } | null }

async function provisioningPost(
  path: string,
  csrf: string,
  body: CreateProvisioningCredentialRequest | RevokeProvisioningCredentialRequest | SetProvisioningDefaultRoleRequest,
): Promise<WorkspaceProvisioningOutcome> {
  setResponseHeader('Cache-Control', 'private, no-store')
  const outcome = await privateMutation<ProvisioningCredentialResult>(
    () =>
      privateUIFetch({
        path,
        method: 'POST',
        session: getCookies()[sessionCookieName],
        csrf,
        origin: getRequestHeader('origin'),
        requestId: getRequestHeader('x-request-id'),
        body: JSON.stringify(body),
      }),
    { onUnauthorized: () => clearSessionCookies() },
  )
  return { ...outcome, problem: outcome.problem as WorkspaceProvisioningOutcome['problem'] }
}

export const createProvisioningCredential = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; body: CreateProvisioningCredentialRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceProvisioningOutcome> =>
    provisioningPost(`${provisioningPath(data.workspaceId)}/create`, data.csrf, data.body),
  )

export const revokeProvisioningCredential = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; body: RevokeProvisioningCredentialRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceProvisioningOutcome> =>
    provisioningPost(`${provisioningPath(data.workspaceId)}/revoke`, data.csrf, data.body),
  )

export const setProvisioningDefaultRole = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; body: SetProvisioningDefaultRoleRequest; csrf: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceProvisioningOutcome> =>
    provisioningPost(`${provisioningPath(data.workspaceId)}/default-role`, data.csrf, data.body),
  )
