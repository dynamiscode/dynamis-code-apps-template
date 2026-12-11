import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  ClientFieldValidationProblem,
  ClientSettingsChangeResult,
  ClientSettingsContext,
  ClientSettingsFieldItem,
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

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied stay bare discriminants: no ClientSettingsContext
// exists for them, so none is fabricated.
export type ClientFieldsView =
  | { status: 'ok'; context: ClientSettingsContext; csrf: string | null; fields: ClientSettingsFieldItem[] }
  | { status: 'signed-out' }
  | { status: 'denied' }

// QUERY-07/14/17: shared key+fn for loader prefetch and component suspense
// read. Server identity is workspaceId only: verified loader input is
// { workspaceId } with no validateSearch/filters/page, so no further
// identity exists to add. Key holds no session/CSRF/token values.
export function clientFieldsOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['client-fields', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadClientFields({ data: { workspaceId: query.workspaceId } }),
    select: (result): ClientFieldsView =>
      result.status === 'ok'
        ? { status: 'ok', context: result.context, csrf: result.csrf, fields: result.context.fields }
        : result,
  })
}

export type ClientFieldProblem = ClientFieldValidationProblem

export type ClientFieldOutcome =
  | { status: number; result: ClientSettingsChangeResult | null; problem: ClientFieldProblem | null }

async function fieldPost(
  path: string,
  csrf: string,
  body: { label: string; type?: string; options?: string[] } | Record<string, never>,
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

// Atomic create: Go validates field + every option in one transaction and
// rolls back all of it on any failure (blank/over-limit option, field cap).
export const createClientFieldBatch = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; label: string; type: string; options: string[]; csrf: string }) => input)
  .handler(async ({ data }): Promise<ClientFieldOutcome> =>
    fieldPost(`${fieldsPath(data.workspaceId)}/batch`, data.csrf, {
      label: data.label,
      type: data.type,
      options: data.options,
    }),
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
