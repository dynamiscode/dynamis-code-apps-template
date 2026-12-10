import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  AddClientTimelineRequest,
  ClearClientValueRequest,
  ClientDetailContext,
  ClientDetailResult,
  ClientDetailValidationProblem,
  ClientTimelineResult,
  SetClientValueRequest,
  UpdateClientFieldRequest,
  UpdateClientRequest,
} from './private-ui-types'
import { privateUIFetch, readProblem } from './private-ui'
import { clearSessionCookies } from './session'

export type ClientDetailLoadResult =
  | { status: 'ok'; context: ClientDetailContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

const detailPath = (workspaceId: number, clientId: string) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/clients/${encodeURIComponent(clientId)}/detail`

export const loadClientDetail = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number; clientId: string; timelinePage?: number }) => input)
  .handler(async ({ data }): Promise<ClientDetailLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const suffix = data.timelinePage && data.timelinePage > 1 ? `?timeline_page=${data.timelinePage}` : ''
    const response = await privateUIFetch({
      path: `${detailPath(data.workspaceId, data.clientId)}${suffix}`,
      method: 'GET',
      session: cookies['__Host-session'],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403 || response.status === 404) return { status: 'denied' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load client detail')
    }
    return {
      status: 'ok',
      context: (await response.json()) as ClientDetailContext,
      csrf: cookies['__Host-csrf'] ?? null,
    }
  })

export type ClientDetailOutcome<T> = {
  status: number
  result: T | null
  problem: ClientDetailValidationProblem | null
}

async function mutate<T>(
  workspaceId: number,
  clientId: string,
  suffix: string,
  body: unknown,
  csrf: string,
): Promise<ClientDetailOutcome<T>> {
  setResponseHeader('Cache-Control', 'private, no-store')
  const response = await privateUIFetch({
    path: `${detailPath(workspaceId, clientId)}${suffix}`,
    method: 'POST',
    session: getCookies()['__Host-session'],
    csrf,
    origin: getRequestHeader('origin'),
    requestId: getRequestHeader('x-request-id'),
    body: JSON.stringify(body ?? {}),
  })
  if (response.status === 401) clearSessionCookies()
  if (!response.ok) {
    return {
      status: response.status,
      result: null,
      problem: ((await readProblem(response)) ?? null) as ClientDetailValidationProblem | null,
    }
  }
  return { status: response.status, result: (await response.json()) as T, problem: null }
}

type Base = { workspaceId: number; clientId: string; csrf: string }

export const updateClientDetail = createServerFn({ method: 'POST' })
  .validator((input: Base & { body: UpdateClientRequest }) => input)
  .handler(({ data }): Promise<ClientDetailOutcome<ClientDetailResult>> =>
    mutate(data.workspaceId, data.clientId, '', data.body, data.csrf),
  )

export const updateClientField = createServerFn({ method: 'POST' })
  .validator((input: Base & { body: UpdateClientFieldRequest }) => input)
  .handler(({ data }): Promise<ClientDetailOutcome<ClientDetailResult>> =>
    mutate(data.workspaceId, data.clientId, '/field', data.body, data.csrf),
  )

export const setClientValue = createServerFn({ method: 'POST' })
  .validator((input: Base & { fieldId: string; body: SetClientValueRequest }) => input)
  .handler(({ data }): Promise<ClientDetailOutcome<ClientDetailResult>> =>
    mutate(data.workspaceId, data.clientId, `/values/${encodeURIComponent(data.fieldId)}`, data.body, data.csrf),
  )

export const clearClientValue = createServerFn({ method: 'POST' })
  .validator((input: Base & { fieldId: string; body: ClearClientValueRequest }) => input)
  .handler(({ data }): Promise<ClientDetailOutcome<ClientDetailResult>> =>
    mutate(data.workspaceId, data.clientId, `/values/${encodeURIComponent(data.fieldId)}/clear`, data.body, data.csrf),
  )

export const addClientTimelineEntry = createServerFn({ method: 'POST' })
  .validator((input: Base & { body: AddClientTimelineRequest }) => input)
  .handler(({ data }): Promise<ClientDetailOutcome<ClientTimelineResult>> =>
    mutate(data.workspaceId, data.clientId, '/timeline', data.body, data.csrf),
  )

export const archiveClient = createServerFn({ method: 'POST' })
  .validator((input: Base) => input)
  .handler(({ data }): Promise<ClientDetailOutcome<ClientDetailResult>> =>
    mutate(data.workspaceId, data.clientId, '/archive', {}, data.csrf),
  )

export const unarchiveClient = createServerFn({ method: 'POST' })
  .validator((input: Base) => input)
  .handler(({ data }): Promise<ClientDetailOutcome<ClientDetailResult>> =>
    mutate(data.workspaceId, data.clientId, '/unarchive', {}, data.csrf),
  )
