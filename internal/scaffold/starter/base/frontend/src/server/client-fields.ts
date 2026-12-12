import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  ClientFieldValidationProblem,
  ClientSettingsChangeResult,
  ClientSettingsContext,
} from './private-ui-types'
import { privateUIFetch, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type ClientFieldsLoadResult =
  | { status: 'ok'; context: ClientSettingsContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

const fieldsPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/client-fields`

export const loadClientFields = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<ClientFieldsLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: fieldsPath(data.workspaceId),
      method: 'GET',
      session: cookies[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403 || response.status === 404) return { status: 'denied' }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load custom fields')
    }
    return {
      status: 'ok',
      context: (await response.json()) as ClientSettingsContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

export type ClientFieldProblem = ClientFieldValidationProblem

export type ClientFieldOutcome =
  | { status: number; result: ClientSettingsChangeResult | null; problem: ClientFieldProblem | null }

async function fieldPost(
  path: string,
  csrf: string,
  body: { label: string; type?: string } | Record<string, never>,
): Promise<ClientFieldOutcome> {
  setResponseHeader('Cache-Control', 'private, no-store')
  const response = await privateUIFetch({
    path,
    method: 'POST',
    session: getCookies()[sessionCookieName],
    csrf,
    origin: getRequestHeader('origin'),
    requestId: getRequestHeader('x-request-id'),
    body: JSON.stringify(body),
  })
  if (response.status === 401) clearSessionCookies()
  if (!response.ok)
    return {
      status: response.status,
      result: null,
      problem: ((await readProblem(response)) ?? null) as ClientFieldProblem | null,
    }
  return { status: response.status, result: (await response.json()) as ClientSettingsChangeResult, problem: null }
}

export const createClientField = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; label: string; type: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<ClientFieldOutcome> =>
    fieldPost(fieldsPath(data.workspaceId), data.csrf, { label: data.label, type: data.type }),
  )

export const archiveClientField = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; fieldId: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<ClientFieldOutcome> =>
    fieldPost(`${fieldsPath(data.workspaceId)}/${encodeURIComponent(data.fieldId)}/archive`, data.csrf, {}),
  )

export const restoreClientField = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; fieldId: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<ClientFieldOutcome> =>
    fieldPost(`${fieldsPath(data.workspaceId)}/${encodeURIComponent(data.fieldId)}/restore`, data.csrf, {}),
  )

export const deleteClientField = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; fieldId: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<ClientFieldOutcome> =>
    fieldPost(`${fieldsPath(data.workspaceId)}/${encodeURIComponent(data.fieldId)}/delete`, data.csrf, {}),
  )

export const createClientFieldOption = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; fieldId: string; label: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<ClientFieldOutcome> =>
    fieldPost(`${fieldsPath(data.workspaceId)}/${encodeURIComponent(data.fieldId)}/options`, data.csrf, { label: data.label }),
  )

export const deleteClientFieldOption = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; fieldId: string; optionId: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<ClientFieldOutcome> =>
    fieldPost(
      `${fieldsPath(data.workspaceId)}/${encodeURIComponent(data.fieldId)}/options/${encodeURIComponent(data.optionId)}/delete`,
      data.csrf,
      {},
    ),
  )
