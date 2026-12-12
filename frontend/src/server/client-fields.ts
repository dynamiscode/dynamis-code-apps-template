import { createServerFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import type {
  ClientFieldValidationProblem,
  ClientSettingsChangeResult,
  ClientSettingsContext,
  ClientSettingsFieldItem,
  MutationOutcome,
  PostSelectView,
} from './private-ui-types'
import { loadAuthedGet, mutateAuthed } from './private-ui'
import { sessionMiddleware } from './middleware'
import type { PrivateUIContext } from './private-ui'
import { clearSessionCookies } from './session'

export type ClientFieldsLoadResult = PostSelectView<{ context: ClientSettingsContext; csrf: string | null }>

const fieldsPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/client-fields`

export const loadClientFields = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }): Promise<ClientFieldsLoadResult> => {
    const result = await loadAuthedGet<ClientSettingsContext>(
      context,
      {
        path: fieldsPath(data.workspaceId),
        deniedStatuses: [403, 404],
        errorMessage: 'Unable to load custom fields',
      },
      { onUnauthorized: () => clearSessionCookies() },
    )
    if (result.status !== 'ok') return result
    return {
      status: 'ok',
      context: result.data,
      csrf: context.csrfCookie,
    }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied stay bare discriminants: no ClientSettingsContext
// exists for them, so none is fabricated.
export type ClientFieldsView = PostSelectView<{
  context: ClientSettingsContext
  csrf: string | null
  fields: ClientSettingsFieldItem[]
}>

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

export type ClientFieldOutcome = MutationOutcome<ClientSettingsChangeResult, ClientFieldProblem>

async function fieldPost(
  context: PrivateUIContext,
  path: string,
  csrf: string,
  body: { label: string; type?: string; options?: string[] } | Record<string, never>,
): Promise<ClientFieldOutcome> {
  const outcome = await mutateAuthed<ClientSettingsChangeResult>(
    context,
    { path, csrf, body },
    { onUnauthorized: () => clearSessionCookies() },
  )
  return {
    status: outcome.status,
    result: outcome.result,
    problem: outcome.problem as ClientFieldProblem | null,
  }
}

export const createClientField = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; label: string; type: string; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<ClientFieldOutcome> =>
    fieldPost(context, fieldsPath(data.workspaceId), data.csrf, { label: data.label, type: data.type }),
  )

// Atomic create: Go validates field + every option in one transaction and
// rolls back all of it on any failure (blank/over-limit option, field cap).
export const createClientFieldBatch = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; label: string; type: string; options: string[]; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<ClientFieldOutcome> =>
    fieldPost(context, `${fieldsPath(data.workspaceId)}/batch`, data.csrf, {
      label: data.label,
      type: data.type,
      options: data.options,
    }),
  )

export const archiveClientField = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; fieldId: string; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<ClientFieldOutcome> =>
    fieldPost(context, `${fieldsPath(data.workspaceId)}/${encodeURIComponent(data.fieldId)}/archive`, data.csrf, {}),
  )

export const restoreClientField = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; fieldId: string; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<ClientFieldOutcome> =>
    fieldPost(context, `${fieldsPath(data.workspaceId)}/${encodeURIComponent(data.fieldId)}/restore`, data.csrf, {}),
  )

export const deleteClientField = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; fieldId: string; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<ClientFieldOutcome> =>
    fieldPost(context, `${fieldsPath(data.workspaceId)}/${encodeURIComponent(data.fieldId)}/delete`, data.csrf, {}),
  )

export const createClientFieldOption = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; fieldId: string; label: string; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<ClientFieldOutcome> =>
    fieldPost(context, `${fieldsPath(data.workspaceId)}/${encodeURIComponent(data.fieldId)}/options`, data.csrf, { label: data.label }),
  )

export const deleteClientFieldOption = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; fieldId: string; optionId: string; csrf: string }) => input)
  .handler(async ({ data, context }): Promise<ClientFieldOutcome> =>
    fieldPost(
      context,
      `${fieldsPath(data.workspaceId)}/${encodeURIComponent(data.fieldId)}/options/${encodeURIComponent(data.optionId)}/delete`,
      data.csrf,
      {},
    ),
  )
