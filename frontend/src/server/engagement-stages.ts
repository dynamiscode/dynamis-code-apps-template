import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { queryOptions } from '@tanstack/react-query'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type {
  EngagementStageItem,
  EngagementStageLabelResult,
  EngagementStageResult,
  EngagementStageValidationProblem,
  EngagementStagesContext,
  ReorderEngagementStagesResult,
} from './private-ui-types'
import { privateUIFetch, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type EngagementStagesLoadResult =
  | { status: 'ok'; context: EngagementStagesContext; csrf: string | null }
  | { status: 'signed-out' }
  | { status: 'denied' }

const stagesPath = (workspaceId: number) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/settings/engagement-stages`

export const loadEngagementStages = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data }): Promise<EngagementStagesLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const cookies = getCookies()
    const response = await privateUIFetch({
      path: stagesPath(data.workspaceId),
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
      throw new Error(problem?.detail ?? 'Unable to load engagement stages')
    }
    return {
      status: 'ok',
      context: (await response.json()) as EngagementStagesContext,
      csrf: cookies[csrfCookieName] ?? null,
    }
  })

// QUERY-11: component-facing shape after select. The cache stores the raw
// load result; select derives this on every read (loader query() and
// useSuspenseQuery alike), so server and client render the same view.
// signed-out/denied stay bare discriminants: no EngagementStagesContext
// exists for them, so none is fabricated.
export type EngagementStagesView =
  | { status: 'ok'; context: EngagementStagesContext; csrf: string | null; stages: EngagementStageItem[] }
  | { status: 'signed-out' }
  | { status: 'denied' }

// QUERY-07/14/17: shared key+fn for loader prefetch and component suspense
// read. Server identity is workspaceId only: verified loader input is
// { workspaceId } with no validateSearch/filters/page, so no further
// identity exists to add. Key holds no session/CSRF/token values.
export function engagementStagesOptions(query: { workspaceId: number }) {
  return queryOptions({
    // staleTime 0: loader prefetches carry authorized data; never serve the
    // router-wide 60s cache across navigations (revoked access must bite).
    staleTime: 0,
    queryKey: ['engagement-stages', { workspaceId: query.workspaceId }] as const,
    queryFn: () => loadEngagementStages({ data: { workspaceId: query.workspaceId } }),
    select: (result): EngagementStagesView =>
      result.status === 'ok'
        ? { status: 'ok', context: result.context, csrf: result.csrf, stages: result.context.stages }
        : result,
  })
}

export type EngagementStageProblem = EngagementStageValidationProblem

export type EngagementStageOutcome<T> =
  | { status: number; result: T | null; problem: EngagementStageProblem | null }

async function stagePost<T>(
  path: string,
  csrf: string,
  body: Record<string, unknown>,
): Promise<EngagementStageOutcome<T>> {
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
      problem: ((await readProblem(response)) ?? null) as EngagementStageProblem | null,
    }
  return { status: response.status, result: (await response.json()) as T, problem: null }
}

export const createEngagementStage = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; name: string; kind: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<EngagementStageOutcome<EngagementStageResult>> =>
    stagePost(stagesPath(data.workspaceId), data.csrf, { name: data.name, kind: data.kind }),
  )

export const setEngagementStageLabel = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; label: string; csrf: string }) => input)
  .handler(async ({ data }): Promise<EngagementStageOutcome<EngagementStageLabelResult>> =>
    stagePost(`${stagesPath(data.workspaceId)}/label`, data.csrf, { label: data.label }),
  )

export const reorderEngagementStages = createServerFn({ method: 'POST' })
  .validator(
    (input: {
      workspaceId: number
      stageId: string
      kind: string
      beforeId: string
      snapshot: string
      confirmMove: boolean
      count: number
      csrf: string
    }) => input,
  )
  .handler(async ({ data }): Promise<EngagementStageOutcome<ReorderEngagementStagesResult>> =>
    stagePost(`${stagesPath(data.workspaceId)}/reorder`, data.csrf, {
      stageId: data.stageId,
      kind: data.kind,
      beforeId: data.beforeId,
      snapshot: data.snapshot,
      confirmMove: data.confirmMove,
      count: data.count,
    }),
  )

export const archiveEngagementStage = createServerFn({ method: 'POST' })
  .validator((input: { workspaceId: number; stageId: string; confirm: boolean; csrf: string }) => input)
  .handler(async ({ data }): Promise<EngagementStageOutcome<EngagementStageResult>> =>
    stagePost(`${stagesPath(data.workspaceId)}/${encodeURIComponent(data.stageId)}/archive`, data.csrf, {
      confirm: data.confirm,
    }),
  )

const escapeHTML = (value: string) => value.replace(/[&<>"']/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[character] ?? character)

// Ordinary POST (not a serverFn) so the label and create-stage forms work
// with JavaScript disabled. Failures re-render the same form with the draft
// preserved; permission comes from a fresh context read, and Go rechecks
// canManageLabel/canCreate on the mutation itself.
export const handleEngagementStagesNative = createServerOnlyFn(async (request: Request, rawWorkspaceId: string): Promise<Response> => {
  const headers = { 'Cache-Control': 'private, no-store' }
  const workspaceId = Number(rawWorkspaceId)
  if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return new Response('Invalid workspace', { status: 400, headers })
  const page = `/workspaces/${encodeURIComponent(rawWorkspaceId)}/settings/engagement-stages`
  const cookies = getCookies()
  const login = () => new Response(null, { status: 303, headers: { ...headers, Location: `/login?return_to=${encodeURIComponent(page)}` } })
  if (!cookies[sessionCookieName]) return login()
  if (!publicOrigin || request.headers.get('origin') !== publicOrigin) return new Response('Forbidden', { status: 403, headers })
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid form', { status: 400, headers }) }
  const text = (key: string) => { const value = form.get(key); return typeof value === 'string' ? value : '' }
  const csrf = text('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Invalid CSRF token', { status: 403, headers })
  const spanish = text('locale') === 'es'
  const labels = spanish
    ? { title: 'Etapas de gestión', label: 'Nombre del trabajo (dejar vacío para restablecer)', saveLabel: 'Guardar nombre', name: 'Nombre', kind: 'Tipo', add: 'Añadir etapa', invalid: 'Introduce un nombre y tipo válidos.', invalidLabel: 'Introduce un nombre de hasta 100 caracteres.', failure: 'Las etapas de gestión no se pudieron guardar. Revisa las etapas actuales e inténtalo de nuevo.', forbidden: 'Este espacio de trabajo no está disponible con tus permisos actuales.', back: 'Volver a las etapas', stale: 'Las etapas o el número de gestiones afectadas cambiaron. Revisa las etapas actuales y vuelve a intentarlo.', invalidMove: 'Este movimiento de etapa no es válido. Revisa las etapas y vuelve a intentarlo.', archiveConfirmationRequired: 'Confirma las consecuencias antes de archivar esta etapa.', confirmMoveTitle: 'Confirmar cambio de grupo de etapa', stage: 'Etapa', oldKind: 'Grupo actual', newKind: 'Nuevo grupo', affectedCount: 'Gestiones afectadas', moveConsequence: 'Esto cambia la clasificación de estas gestiones en el panel y la cola. Las gestiones y su historial se conservan.', confirmMoveCheckbox: 'Confirmo este cambio de grupo.', confirmMove: 'Confirmar cambio de grupo de etapa', archiveNoRestore: 'Actualmente no se pueden restaurar las etapas archivadas. Las gestiones todavía se pueden mover fuera de ellas.', archiveConsequence: 'Entiendo que las gestiones permanecen en esta etapa, pero no se pueden mover gestiones a ella:', archiveConfirm: 'Confirmar archivo', retry: 'Confirmar' }
    : { title: 'Engagement stages', label: 'Work item label (leave empty to reset)', saveLabel: 'Save label', name: 'Name', kind: 'Kind', add: 'Add stage', invalid: 'Enter a valid name and kind.', invalidLabel: 'Enter a label of at most 100 characters.', failure: 'The engagement stages could not be saved. Review the current stages and try again.', forbidden: 'This workspace is not available with your current permissions.', back: 'Back to engagement stages', stale: 'Stages or the number of affected engagements changed. Review the current stages and try again.', invalidMove: 'This stage move is not valid. Review the stages and try again.', archiveConfirmationRequired: 'Confirm the consequences before archiving this stage.', confirmMoveTitle: 'Confirm stage group change', stage: 'Stage', oldKind: 'Current group', newKind: 'New group', affectedCount: 'Affected engagements', moveConsequence: 'This changes how these engagements are classified on the dashboard and in the queue. Engagements and their history are preserved.', confirmMoveCheckbox: 'I confirm this group change.', confirmMove: 'Confirm stage group change', archiveNoRestore: 'Archived stages cannot currently be restored. Work can still be moved out.', archiveConsequence: 'I understand work stays in this stage, but no work can be moved into it:', archiveConfirm: 'Confirm archive', retry: 'Confirm' }
  const operation = text('operation')
  if (!['label', 'create', 'reorder', 'archive'].includes(operation)) return new Response('Invalid form', { status: 400, headers })
  const session = cookies[sessionCookieName]
  const origin = request.headers.get('origin') ?? undefined
  const requestId = request.headers.get('x-request-id') ?? undefined
  const label = text('label')
  const name = text('name')
  const kind = text('kind')
  const stageId = text('stageId')
  const beforeId = text('beforeId')
  const snapshot = text('snapshot')
  const confirmMove = text('confirmMove') === 'true'
  const count = Number(text('count'))
  const validCount = Number.isSafeInteger(count) && count >= 0
  const valid = operation === 'label' ? label.length <= 100
    : operation === 'create' ? name.trim() !== '' && name.length <= 200 && ['open', 'won', 'lost'].includes(kind)
    : operation === 'reorder' ? stageId !== '' && ['open', 'won', 'lost'].includes(kind) && snapshot !== '' && validCount && (!confirmMove || text('confirm') === 'yes')
    : stageId !== '' && text('confirm') === 'yes'
  let response: Response | undefined
  let confirmationCount: number | null = null
  if (valid) {
    const path = operation === 'label' ? `${stagesPath(workspaceId)}/label`
      : operation === 'create' ? stagesPath(workspaceId)
      : operation === 'reorder' ? `${stagesPath(workspaceId)}/reorder`
      : `${stagesPath(workspaceId)}/${encodeURIComponent(stageId)}/archive`
    const body = operation === 'label' ? { label }
      : operation === 'create' ? { name, kind }
      : operation === 'reorder' ? { stageId, kind, beforeId, snapshot, confirmMove, count }
      : { confirm: true }
    response = await privateUIFetch({ path, method: 'POST', session, csrf, origin, requestId, body: JSON.stringify(body) }).catch(() => undefined)
    if (response?.status === 401) { clearSessionCookies(); return login() }
    if (response?.ok) {
      if (operation === 'reorder') {
        const result = (await response.json().catch(() => null)) as { confirmationRequired?: boolean; count?: number } | null
        if (result?.confirmationRequired) confirmationCount = result.count ?? count
        else return new Response(null, { status: 303, headers: { ...headers, Location: page } })
      } else {
        return new Response(null, { status: 303, headers: { ...headers, Location: page } })
      }
    }
  }
  const problem = response ? await readProblem(response).catch(() => undefined) : undefined
  const shell = (body: string, status: number) => new Response(`<!doctype html><html lang="${spanish ? 'es' : 'en'}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${labels.title}</title></head><body><main><h1>${labels.title}</h1>${body}<p><a href="${escapeHTML(page)}">${labels.back}</a></p></main></body></html>`, { status, headers: { ...headers, 'Content-Type': 'text/html; charset=utf-8' } })
  if (response?.status === 403 || response?.status === 404) return shell(`<p role="alert">${labels.forbidden}</p>`, response.status)
  const message = !valid || problem?.code === 'stage-invalid' ? labels.invalid : problem?.code === 'stage-label-invalid' ? labels.invalidLabel : labels.failure
  const status = response?.status ?? (valid ? 503 : 422)
  if (operation === 'reorder' || operation === 'archive') {
    const contextResponse = await privateUIFetch({ path: stagesPath(workspaceId), method: 'GET', session, requestId }).catch(() => undefined)
    const context = contextResponse?.ok ? (await contextResponse.json().catch(() => null)) as EngagementStagesContext | null : null
    const hidden = (n: string, v: string) => `<input type="hidden" name="${n}" value="${escapeHTML(v)}">`
    const head = hidden('csrf', csrf) + hidden('locale', spanish ? 'es' : 'en')
    if (operation === 'archive') {
      if (!context?.canArchive) return shell(`<p role="alert">${labels.forbidden}</p>`, 403)
      const stage = context.stages.find((item) => item.id === stageId)
      const archiveMessage = problem?.code === 'stage-invalid' ? labels.invalid : !valid || problem?.code === 'archive-confirmation-required' ? labels.archiveConfirmationRequired : labels.failure
      return shell(`<p role="alert">${archiveMessage}</p><p>${labels.archiveNoRestore}</p><form method="post" action="${escapeHTML(page)}">${head}${hidden('operation', 'archive')}${hidden('stageId', stageId)}<p>${labels.archiveConsequence} ${escapeHTML(stage?.name ?? '')}</p><p><label><input type="checkbox" name="confirm" value="yes" required> ${labels.archiveConsequence} ${escapeHTML(stage?.name ?? '')}</label></p><p><button type="submit">${labels.archiveConfirm}</button></p></form>`, status)
    }
    if (!context?.canUpdate) return shell(`<p role="alert">${labels.forbidden}</p>`, 403)
    const stage = context.stages.find((item) => item.id === stageId)
    const isMove = stage ? stage.kind !== kind : confirmMove
    const effectiveCount = confirmationCount ?? (validCount ? count : 0)
    const details = stage ? `<dl><div><dt>${labels.stage}</dt><dd>${escapeHTML(stage.name)}</dd></div><div><dt>${labels.oldKind}</dt><dd>${escapeHTML(stage.kind)}</dd></div><div><dt>${labels.newKind}</dt><dd>${escapeHTML(kind)}</dd></div><div><dt>${labels.affectedCount}</dt><dd>${effectiveCount}</dd></div></dl>` : ''
    if (confirmationCount !== null || isMove || confirmMove) {
      const moveMessage = confirmationCount !== null ? labels.confirmMoveTitle : problem?.code === 'engagement-stages-stale' ? labels.stale : problem?.code === 'invalid-stage-move' ? labels.invalidMove : !valid ? labels.invalid : labels.failure
      return shell(`<p role="alert">${moveMessage}</p>${details}<p>${labels.moveConsequence}</p><form method="post" action="${escapeHTML(page)}">${head}${hidden('operation', 'reorder')}${hidden('stageId', stageId)}${hidden('kind', kind)}${hidden('beforeId', beforeId)}${hidden('snapshot', context.snapshot)}${hidden('confirmMove', 'true')}${hidden('count', String(effectiveCount))}<p><label><input type="checkbox" name="confirm" value="yes" required> ${labels.confirmMoveCheckbox}</label></p><p><button type="submit">${labels.confirmMove}</button></p></form>`, confirmationCount !== null ? 200 : status)
    }
    const reorderMessage = problem?.code === 'engagement-stages-stale' ? labels.stale : problem?.code === 'invalid-stage-move' ? labels.invalidMove : problem?.code === 'stage-invalid' || !valid ? labels.invalid : labels.failure
    return shell(`<p role="alert">${reorderMessage}</p>${details}<form method="post" action="${escapeHTML(page)}">${head}${hidden('operation', 'reorder')}${hidden('stageId', stageId)}${hidden('kind', kind)}${hidden('beforeId', beforeId)}${hidden('snapshot', context.snapshot)}${hidden('confirmMove', 'false')}${hidden('count', '0')}<p><button type="submit">${labels.retry}</button></p></form>`, status)
  }
  if (operation === 'label') {
    const contextResponse = await privateUIFetch({ path: stagesPath(workspaceId), method: 'GET', session, requestId }).catch(() => undefined)
    const context = contextResponse?.ok ? (await contextResponse.json().catch(() => null)) as EngagementStagesContext | null : null
    if (!context?.canManageLabel) return shell(`<p role="alert">${labels.forbidden}</p>`, 403)
    return shell(`<p role="alert">${message}</p><form method="post" action="${escapeHTML(page)}"><input type="hidden" name="csrf" value="${escapeHTML(csrf)}"><input type="hidden" name="locale" value="${spanish ? 'es' : 'en'}"><input type="hidden" name="operation" value="label"><p><label>${labels.label} <input name="label" maxlength="100" value="${escapeHTML(label)}"></label></p><p><button type="submit">${labels.saveLabel}</button></p></form>`, status)
  }
  const options = ['open', 'won', 'lost'].map((item) => `<option value="${item}"${item === kind ? ' selected' : ''}>${item}</option>`).join('')
  return shell(`<p role="alert">${message}</p><form method="post" action="${escapeHTML(page)}"><input type="hidden" name="csrf" value="${escapeHTML(csrf)}"><input type="hidden" name="locale" value="${spanish ? 'es' : 'en'}"><input type="hidden" name="operation" value="create"><p><label>${labels.name} <input name="name" maxlength="200" required value="${escapeHTML(name)}"></label></p><p><label>${labels.kind} <select name="kind" required>${options}</select></label></p><p><button type="submit">${labels.add}</button></p></form>`, status)
})
