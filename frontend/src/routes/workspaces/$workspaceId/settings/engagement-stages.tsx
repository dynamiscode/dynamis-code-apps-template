import { Alert } from '../../../../components/ui/alert'
import { Badge } from '../../../../components/ui/badge'
import { Button, buttonVariants } from '../../../../components/ui/button'
import { applyProblem, busyFormOptions, CsrfHidden, useAppForm } from '../../../../lib/app-form'
import { parseRouteId } from '../../../../lib/route-id'
import { useSelector } from '@tanstack/react-form'
import { Toggle } from '@ui-sdk/react/toggle'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, Link } from '@tanstack/react-router'
import { RoutePending, InvalidIdScreen } from '../../../../lib/route-boundaries'
import { goToLogin, throwSignedOut } from '../../../../lib/auth-redirects'
import { createLabels, withCommonLabels, useLocale, useLabels } from '../../../../lib/locale'
import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import {
  archiveEngagementStage,
  createEngagementStage,
  engagementStagesOptions,
  handleEngagementStagesNative,
  reorderEngagementStages,
  setEngagementStageLabel,
  type EngagementStagesView,
} from '../../../../server/engagement-stages'
import {headingPageClass, MUTED_TEXT} from '../../../../lib/table-classes'
import type { EngagementStageItem } from '../../../../server/private-ui-types'

type StageKind = 'open' | 'won' | 'lost'

const KINDS: StageKind[] = ['open', 'won', 'lost']

// Legacy engagement-stage strings, kept word for word in both locales.
const LABELS = withCommonLabels({
    title: 'Engagement stages', shortTitle: 'Stages', setup: 'Workspace setup', back: 'Back to engagements',
    help: 'Stages group engagements from open to won or lost. Reorder within a group or move a stage to another group.',
    signedOut: 'Sign in to manage engagement stages.',
    label: 'Work item label (leave empty to reset)', saveLabel: 'Save label',
    name: 'Name', kind: 'Kind', add: 'Add stage', adding: 'Adding stage…',
    stageExamplesHint: 'Choose an example or enter your own stage name.',
    exampleDiscovery: 'Discovery', exampleProposal: 'Proposal', exampleDelivery: 'Delivery',
    open: 'Open', won: 'Won', lost: 'Lost',
    status: 'Status', active: 'Active', archived: 'Archived',
    up: 'Move up', down: 'Move down', moveTo: 'Move to', moveStage: 'Move stage',
    archive: 'Archive', archiveNoRestore: 'Archived stages cannot currently be restored. Work can still be moved out.',
    archiveConsequence: 'I understand work stays in this stage, but no work can be moved into it:',
    archiveConfirm: 'Confirm archive', cancel: 'Cancel',
    confirmMoveTitle: 'Confirm stage group change', stage: 'Stage', oldKind: 'Current group', newKind: 'New group',
    affectedCount: 'Affected engagements',
    moveConsequence: 'This changes how these engagements are classified on the dashboard and in the queue. Engagements and their history are preserved.',
    confirmMoveCheckbox: 'I confirm this group change.', confirmMove: 'Confirm stage group change',
    saved: 'Engagement stages saved.',
    invalid: 'Enter a valid name and kind.', invalidLabel: 'Enter a label of at most 100 characters.',
    stale: 'Stages or the number of affected engagements changed. Review the current stages and try again.',
    invalidMove: 'This stage move is not valid. Review the stages and try again.',
    archiveConfirmationRequired: 'Confirm the consequences before archiving this stage.',
    failure: 'The engagement stages could not be saved. Review the current stages and try again.',
    checkFields: 'Check the highlighted fields, then try again.',
    none: 'No stages yet.', filteredEmpty: 'No stages match this status.',
}, {
    title: 'Etapas de gestión', shortTitle: 'Etapas', setup: 'Configuración del espacio de trabajo', back: 'Volver a gestiones',
    help: 'Las etapas agrupan las gestiones de abiertas a ganadas o perdidas. Reordena dentro de un grupo o mueve una etapa a otro grupo.',
    signedOut: 'Inicia sesión para administrar las etapas de gestión.',
    label: 'Nombre del trabajo (dejar vacío para restablecer)', saveLabel: 'Guardar nombre',
    name: 'Nombre', kind: 'Tipo', add: 'Añadir etapa', adding: 'Añadiendo etapa…',
    stageExamplesHint: 'Elige un ejemplo o introduce tu propio nombre de etapa.',
    exampleDiscovery: 'Descubrimiento', exampleProposal: 'Propuesta', exampleDelivery: 'Ejecución',
    open: 'Abierta', won: 'Ganada', lost: 'Perdida',
    status: 'Estado', active: 'Activa', archived: 'Archivada',
    up: 'Subir', down: 'Bajar', moveTo: 'Mover a', moveStage: 'Mover etapa',
    archive: 'Archivar', archiveNoRestore: 'Actualmente no se pueden restaurar las etapas archivadas. Las gestiones todavía se pueden mover fuera de ellas.',
    archiveConsequence: 'Entiendo que las gestiones permanecen en esta etapa, pero no se pueden mover gestiones a ella:',
    archiveConfirm: 'Confirmar archivo', cancel: 'Cancelar',
    confirmMoveTitle: 'Confirmar cambio de grupo de etapa', stage: 'Etapa', oldKind: 'Grupo actual', newKind: 'Nuevo grupo',
    affectedCount: 'Gestiones afectadas',
    moveConsequence: 'Esto cambia la clasificación de estas gestiones en el panel y la cola. Las gestiones y su historial se conservan.',
    confirmMoveCheckbox: 'Confirmo este cambio de grupo.', confirmMove: 'Confirmar cambio de grupo de etapa',
    saved: 'Etapas de gestión guardadas.',
    invalid: 'Introduce un nombre y tipo válidos.', invalidLabel: 'Introduce un nombre de hasta 100 caracteres.',
    stale: 'Las etapas o el número de gestiones afectadas cambiaron. Revisa las etapas actuales y vuelve a intentarlo.',
    invalidMove: 'Este movimiento de etapa no es válido. Revisa las etapas y vuelve a intentarlo.',
    archiveConfirmationRequired: 'Confirma las consecuencias antes de archivar esta etapa.',
    failure: 'Las etapas de gestión no se pudieron guardar. Revisa las etapas actuales e inténtalo de nuevo.',
    checkFields: 'Comprueba los campos marcados e inténtalo de nuevo.',
    none: 'Aún no hay etapas.', filteredEmpty: 'No hay etapas que coincidan con este estado.',
  })



export const Route = createFileRoute('/workspaces/$workspaceId/settings/engagement-stages')({
  head: () => ({ meta: [{ title: 'Engagement stages' }] }),
  server: { handlers: { POST: ({ request, params }) => handleEngagementStagesNative(request, params.workspaceId) } },
  // Reference data: within the gc window revisits reuse this loader's data
  // (shouldReload:false); JS mutations invalidate on success, native POSTs
  // 303-reload the page, so edits never wait out the window.
  staleTime: 60_000,
  gcTime: 60_000,
  shouldReload: false,
  loader: async ({ params, context }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/settings/engagement-stages`
    if (workspaceId === null) return { status: 'denied' as const }
    // QUERY-17: engagement stages is critical page data, so await (no
    // .catch noop); a failed load propagates to the error boundary as
    // before. Loader input is { workspaceId } only — no validateSearch,
    // filters, or page — so workspaceId is the complete query identity.
    const result = await context.queryClient.query(engagementStagesOptions({ workspaceId }))
    if (result.status === 'signed-out') {
      throwSignedOut({ returnTo })
    }
    return result
  },
  pendingComponent: RoutePending,
  component: EngagementStagesPage,
})

type PendingMove = { stage: EngagementStageItem; newKind: StageKind; beforeId: string; count: number }

// FORM-22: reorder intent is submit meta (deletion.tsx precedent), not
// form fields synced before submit. 'confirm' carries the pending move's
// count snapshot; initial moves always send count 0 / confirmMove false.
type ReorderMeta =
  | { operation: 'reorder'; stageId: string; kind: StageKind; beforeId: string }
  | { operation: 'confirm'; stageId: string; kind: StageKind; beforeId: string; count: number }

function EngagementStagesPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const workspaceIdNum = Number(params.workspaceId)
  const labels = useLabels(LABELS)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id guard renders here, before any loader-dependent render,
  // instead of querying. The loader still early-returns the same
  // 'denied' for invalid ids (untouched), so InvalidIdScreen shows
  // exactly today's denied screen. Valid ids
  // render via EngagementStagesContent, whose options the loader already
  // prefetched through queryClient.query.
  if (!Number.isInteger(workspaceIdNum) || workspaceIdNum <= 0) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  return <EngagementStagesContent workspaceIdNum={workspaceIdNum} loaderData={loaderData} />
}

function EngagementStagesContent({ workspaceIdNum, loaderData }: { workspaceIdNum: number; loaderData: EngagementStagesView }) {
  const params = Route.useParams()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). 'signed-out' cannot arrive
  // from the loader (it redirects), so a client refetch returning it still
  // falls back to the loader-provided view, as before. Form drafts and
  // invalidations below are untouched. Any cold suspend is covered by
  // the route pendingComponent inside the shell.
  const routeWorkspaceId = workspaceIdNum
  const { data: queryData } = useSuspenseQuery(engagementStagesOptions({ workspaceId: routeWorkspaceId }))
  const data = queryData.status !== 'signed-out' ? queryData : loaderData
  const locale = useLocale()
  const labels = LABELS[locale]
  const queryClient = useQueryClient()
  const errorRef = useRef<HTMLDivElement>(null)

  const [showArchived, setShowArchived] = useState(false)
  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [errorTarget, setErrorTarget] = useState('')
  const [saved, setSaved] = useState(false)
  const [confirmArchiveId, setConfirmArchiveId] = useState('')
  const [pendingMove, setPendingMove] = useState<PendingMove | null>(null)

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  const context = data.status === 'ok' ? data.context : null
  const workspaceId = context ? context.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''

  // FORM-18 array field does not fit reorder: the server RPC moves one stage
  // (stageId/kind/beforeId/snapshot/confirmMove/count) with a confirmation
  // round-trip, so buttons pass the move as submit meta then submit (FORM-22).
  const labelForm = useAppForm(busyFormOptions({
    busyKey: 'label', setBusy,
    defaultValues: { label: context?.label ?? '' },
    onSubmit: async (value) => {
      clearNotice()
      try {
        const outcome = await setEngagementStageLabel({ data: { workspaceId, label: value.label, csrf } })
        if (outcome.status === 200 && outcome.result) {
          labelForm.setFieldValue('label', outcome.result.label)
          setSaved(true)
          await queryClient.invalidateQueries({ queryKey: ['engagement-stages', { workspaceId: routeWorkspaceId }] })
        } else if (outcome.problem) {
          setErrorTarget('')
          applyProblem({
            problem: outcome.problem, status: outcome.status,
            codeMap: {
              'stage-invalid': labels.invalid,
              'stage-label-invalid': labels.invalidLabel,
              'engagement-stages-stale': labels.stale,
              'invalid-stage-move': labels.invalidMove,
              'archive-confirmation-required': labels.archiveConfirmationRequired,
            },
            fallback: labels.failure, setError,
            on401: () => goToLogin(`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/engagement-stages`),
            onMatch: ({ code }) => {
              if (code === 'stage-invalid') setErrorTarget('label')
              else if (code === 'stage-label-invalid') setErrorTarget('label')
              else if (code === 'engagement-stages-stale' || code === 'invalid-stage-move') void queryClient.invalidateQueries({ queryKey: ['engagement-stages', { workspaceId: routeWorkspaceId }] })
            },
          })
        } else {
          setError(labels.failure)
        }
      } catch {
        setError(labels.failure)
      }
    },
  }))
  const createForm = useAppForm(busyFormOptions({
    busyKey: 'create', setBusy,
    defaultValues: { name: '', kind: 'open' },
    onSubmit: async (value) => {
      clearNotice()
      try {
        const outcome = await createEngagementStage({ data: { workspaceId, name: value.name, kind: value.kind as StageKind, csrf } })
        if ((outcome.status === 200 || outcome.status === 201) && outcome.result) {
          createForm.setFieldValue('name', '')
          setSaved(true)
          await queryClient.invalidateQueries({ queryKey: ['engagement-stages', { workspaceId: routeWorkspaceId }] })
        } else if (outcome.problem) {
          setErrorTarget('')
          applyProblem({
            problem: outcome.problem, status: outcome.status,
            codeMap: {
              'stage-invalid': labels.invalid,
              'stage-label-invalid': labels.invalidLabel,
              'engagement-stages-stale': labels.stale,
              'invalid-stage-move': labels.invalidMove,
              'archive-confirmation-required': labels.archiveConfirmationRequired,
            },
            fallback: labels.failure, setError,
            on401: () => goToLogin(`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/engagement-stages`),
            onMatch: ({ code }) => {
              if (code === 'stage-invalid') setErrorTarget('new')
              else if (code === 'stage-label-invalid') setErrorTarget('label')
              else if (code === 'engagement-stages-stale' || code === 'invalid-stage-move') void queryClient.invalidateQueries({ queryKey: ['engagement-stages', { workspaceId: routeWorkspaceId }] })
            },
          })
        } else {
          setError(labels.failure)
        }
      } catch {
        setError(labels.failure)
      }
    },
  }))
  // Busy key is the per-row stage id (from value.stageId), which busyFormOptions' static key cannot express — keep manual set/clear (tokens revoke precedent).
  const archiveForm = useAppForm({
    defaultValues: { stageId: '', confirm: false },
    onSubmit: async ({ value }) => {
      const stage = context?.stages.find((item) => item.id === value.stageId)
      if (!stage) { setError(labels.failure); return }
      clearNotice()
      setBusy(stage.id)
      try {
        const outcome = await archiveEngagementStage({ data: { workspaceId, stageId: stage.id, confirm: true, csrf } })
        if (outcome.status === 200 && outcome.result) {
          setConfirmArchiveId('')
          setSaved(true)
          await queryClient.invalidateQueries({ queryKey: ['engagement-stages', { workspaceId: routeWorkspaceId }] })
        } else if (outcome.problem) {
          setErrorTarget('')
          applyProblem({
            problem: outcome.problem, status: outcome.status,
            codeMap: {
              'stage-invalid': labels.invalid,
              'stage-label-invalid': labels.invalidLabel,
              'engagement-stages-stale': labels.stale,
              'invalid-stage-move': labels.invalidMove,
              'archive-confirmation-required': labels.archiveConfirmationRequired,
            },
            fallback: labels.failure, setError,
            on401: () => goToLogin(`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/engagement-stages`),
            onMatch: ({ code }) => {
              if (code === 'stage-invalid') setErrorTarget(stage.id)
              else if (code === 'stage-label-invalid') setErrorTarget('label')
              else if (code === 'engagement-stages-stale' || code === 'invalid-stage-move') void queryClient.invalidateQueries({ queryKey: ['engagement-stages', { workspaceId: routeWorkspaceId }] })
            },
          })
        } else {
          setError(labels.failure)
        }
      } catch {
        setError(labels.failure)
      } finally {
        setBusy(null)
      }
    },
  })
  // Busy key is the per-row stage id (from meta.stageId), which busyFormOptions' static key cannot express — keep manual set/clear (tokens revoke precedent).
  const reorderForm = useAppForm({
    defaultValues: { confirmMove: false },
    onSubmitMeta: { operation: 'reorder', stageId: '', kind: 'open', beforeId: '' } as ReorderMeta,
    onSubmit: async ({ value, meta }) => {
      const stage = context?.stages.find((item) => item.id === meta.stageId)
      if (!stage) { setError(labels.failure); return }
      const confirming = meta.operation === 'confirm'
      clearNotice()
      setBusy(stage.id)
      try {
        const outcome = await reorderEngagementStages({
          data: { workspaceId, stageId: stage.id, kind: meta.kind, beforeId: meta.beforeId, snapshot: context?.snapshot ?? '', confirmMove: confirming ? value.confirmMove : false, count: confirming ? meta.count : 0, csrf },
        })
        if (outcome.status === 200 && outcome.result) {
          if (outcome.result.confirmationRequired) {
            setPendingMove({ stage, newKind: meta.kind, beforeId: meta.beforeId, count: outcome.result.count })
            reorderForm.setFieldValue('confirmMove', false)
          } else {
            setPendingMove(null)
            setSaved(true)
            await queryClient.invalidateQueries({ queryKey: ['engagement-stages', { workspaceId: routeWorkspaceId }] })
          }
        } else if (outcome.problem) {
          setErrorTarget('')
          applyProblem({
            problem: outcome.problem, status: outcome.status,
            codeMap: {
              'stage-invalid': labels.invalid,
              'stage-label-invalid': labels.invalidLabel,
              'engagement-stages-stale': labels.stale,
              'invalid-stage-move': labels.invalidMove,
              'archive-confirmation-required': labels.archiveConfirmationRequired,
            },
            fallback: labels.failure, setError,
            on401: () => goToLogin(`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/engagement-stages`),
            onMatch: ({ code }) => {
              if (code === 'stage-invalid') setErrorTarget(stage.id)
              else if (code === 'stage-label-invalid') setErrorTarget('label')
              else if (code === 'engagement-stages-stale' || code === 'invalid-stage-move') void queryClient.invalidateQueries({ queryKey: ['engagement-stages', { workspaceId: routeWorkspaceId }] })
            },
          })
        } else {
          setError(labels.failure)
        }
      } catch {
        setError(labels.failure)
      } finally {
        setBusy(null)
      }
    },
  })
  const savingLabel = useSelector(labelForm.store, (state) => state.isSubmitting)
  const savingCreate = useSelector(createForm.store, (state) => state.isSubmitting)
  const savingArchive = useSelector(archiveForm.store, (state) => state.isSubmitting)
  const savingReorder = useSelector(reorderForm.store, (state) => state.isSubmitting)

  function submitReorder(stageId: string, kind: StageKind, beforeId: string) {
    void reorderForm.handleSubmit({ operation: 'reorder', stageId, kind, beforeId })
  }

  if (data.status === 'denied') {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }

  const stagesAction = `/workspaces/${encodeURIComponent(params.workspaceId)}/settings/engagement-stages`
  const stages = data.status === 'ok' ? data.stages : []
  const hasArchived = stages.some((stage) => stage.archived)
  const visible = stages.filter((stage) => stage.archived === showArchived)
  const groupOf = (kind: StageKind) => visible.filter((stage) => stage.kind === kind)

  function clearNotice() {
    setError(null); setErrorTarget(''); setSaved(false)
  }

  const failedNew = error !== null && errorTarget === 'new'
  const kindLabel = (kind: string) => labels[kind] ?? kind
  const nativeHidden = (operation: string, extra: Record<string, string>) => (
    <>
      <CsrfHidden token={csrf} />
      <input type="hidden" name="locale" value={locale} />
      <input type="hidden" name="operation" value={operation} />
      {Object.entries(extra).map(([name, value]) => (
        <input key={name} type="hidden" name={name} value={value} />
      ))}
    </>
  )
  const nativeStageForms = (stage: EngagementStageItem, kind: StageKind, index: number, group: EngagementStageItem[]) => (
    <noscript>
      {context?.canUpdate ? (
        <div className="mt-3 flex flex-wrap gap-2">
          {index > 0 ? (
            <form method="post" action={stagesAction}>
              {nativeHidden('reorder', { stageId: stage.id, kind, beforeId: group[index - 1]?.id ?? '', snapshot: context.snapshot, confirmMove: 'false', count: '0' })}
              <button type="submit" className="min-h-11" aria-label={`${labels.up}: ${stage.name}`}>{labels.up}</button>
            </form>
          ) : null}
          {index < group.length - 1 ? (
            <form method="post" action={stagesAction}>
              {nativeHidden('reorder', { stageId: stage.id, kind, beforeId: group[index + 2]?.id ?? '', snapshot: context.snapshot, confirmMove: 'false', count: '0' })}
              <button type="submit" className="min-h-11" aria-label={`${labels.down}: ${stage.name}`}>{labels.down}</button>
            </form>
          ) : null}
          {KINDS.filter((target) => target !== kind).map((target) => (
            <form key={target} method="post" action={stagesAction}>
              {nativeHidden('reorder', { stageId: stage.id, kind: target, beforeId: '', snapshot: context.snapshot, confirmMove: 'false', count: '0' })}
              <button type="submit" className="min-h-11" aria-label={`${labels.moveTo} ${kindLabel(target)}: ${stage.name}`}>{labels.moveTo} {kindLabel(target)}</button>
            </form>
          ))}
        </div>
      ) : null}
      {context?.canArchive ? (
        <details className="mt-3">
          <summary>{labels.archive} {stage.name}</summary>
          <form method="post" action={stagesAction}>
            {nativeHidden('archive', { stageId: stage.id })}
            <p>{labels.archiveNoRestore}</p>
            <p><label><input type="checkbox" name="confirm" value="yes" required /> {labels.archiveConsequence} {stage.name}</label></p>
            <p><button type="submit" className="min-h-11">{labels.archiveConfirm}</button></p>
          </form>
        </details>
      ) : null}
    </noscript>
  )

  return (
    <div className="flex flex-col gap-4">
      <Link className="cursor-pointer underline w-fit" to="/workspaces/$workspaceId/engagements" params={{ workspaceId: params.workspaceId }}>{labels.back}</Link>
      <header>
        <p className={MUTED_TEXT}>{labels.setup}</p>
        <h1 className={headingPageClass}>{labels.title}</h1>
      </header>
      <section className="settings-panel flex flex-col rounded-2xl min-w-0 bg-background p-5 shadow-xl" aria-labelledby="engagement-stages-heading">
        <h2 id="engagement-stages-heading" className="text-xl font-bold">{labels.shortTitle}</h2>
        <p className="mt-2">{labels.help}</p>

        {saved ? (
          <Alert variant="success" role="status" className="mt-4">
            <span>{labels.saved}</span>
          </Alert>
        ) : null}

        {error ? (
          <Alert variant="destructive" ref={errorRef} id="engagement-stage-error" tabIndex={-1} role="alert" className="mt-4 outline-none">
            <span>{error}</span>
          </Alert>
        ) : null}

        {context?.canManageLabel ? (
          <form method="post" action={`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/engagement-stages`} className="mt-4 flex max-w-xl flex-col gap-3" noValidate aria-busy={savingLabel} onSubmit={(event) => { event.preventDefault(); void labelForm.handleSubmit() }}><labelForm.AppForm>
            <CsrfHidden token={csrf} />
            <input type="hidden" name="locale" value={locale} />
            <input type="hidden" name="operation" value="label" />
            <div>
              <labelForm.AppField name="label">
                {(field) => (
                  <field.TextField
                    id="engagement-stage-label" name="label" type="text" maxLength={100} autoComplete="off"
                    label={labels.label} labelClassName="block font-medium"
                    aria-invalid={error !== null && errorTarget === 'label' ? true : undefined}
                    aria-describedby={error !== null && errorTarget === 'label' ? 'engagement-stage-error' : undefined}
                    className="mt-1 min-h-11 w-full"
                  />
                )}
              </labelForm.AppField>
            </div>
            <div>
              <labelForm.SubmitButton className="min-h-11" disabled={busy !== null}>
                {labels.saveLabel}
              </labelForm.SubmitButton>
            </div>
          </labelForm.AppForm></form>
        ) : context?.label ? (
          <p className="mt-4">{context.label}</p>
        ) : null}

        {context?.canCreate ? (
          <form method="post" action={`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/engagement-stages`} className="mt-6 flex max-w-xl flex-col gap-3" noValidate aria-busy={savingCreate} onSubmit={(event) => { event.preventDefault(); void createForm.handleSubmit() }}><createForm.AppForm>
            <CsrfHidden token={csrf} />
            <input type="hidden" name="locale" value={locale} />
            <input type="hidden" name="operation" value="create" />
            <div>
              <createForm.AppField name="name">
                {(field) => (
                  <field.TextField
                    id="engagement-stage-name" name="name" type="text" maxLength={200} required autoComplete="off"
                    autoFocus={failedNew}
                    label={labels.name} labelClassName="block font-medium"
                    help={labels.stageExamplesHint} helpId="engagement-stage-name-hint" helpClassName="mt-1 text-sm opacity-80"
                    aria-invalid={failedNew ? true : undefined}
                    aria-describedby={failedNew ? 'engagement-stage-error' : undefined}
                    list="engagement-stage-name-examples"
                    className="mt-1 min-h-11 w-full"
                  />
                )}
              </createForm.AppField>
              <datalist id="engagement-stage-name-examples">
                <option value={labels.exampleDiscovery} />
                <option value={labels.exampleProposal} />
                <option value={labels.exampleDelivery} />
              </datalist>
            </div>
            <div>
              <createForm.AppField name="kind">
                {(field) => (
                  <field.NativeSelectField
                    id="engagement-stage-kind" name="kind" required
                    label={labels.kind} labelClassName="block font-medium"
                    className="mt-1 min-h-11 w-full"
                  >
                    {KINDS.map((kind) => (
                      <option key={kind} value={kind}>{kindLabel(kind)}</option>
                    ))}
                  </field.NativeSelectField>
                )}
              </createForm.AppField>
            </div>
            <div>
              <createForm.SubmitButton className="min-h-11" disabled={busy !== null} pendingChildren={labels.adding}>
                {labels.add}
              </createForm.SubmitButton>
            </div>
          </createForm.AppForm></form>
        ) : null}

        {hasArchived ? (
          <div className="mt-6 flex flex-wrap items-center gap-2">
            <span>{labels.status}:</span>
            <Toggle
              className={buttonVariants({ variant: showArchived ? 'outline' : 'default', size: 'sm', className: 'min-h-11' })}
              pressed={!showArchived}
              onPressedChange={() => { setShowArchived(false); setConfirmArchiveId('') }}
            >
              {labels.active}
            </Toggle>
            <Toggle
              className={buttonVariants({ variant: showArchived ? 'default' : 'outline', size: 'sm', className: 'min-h-11' })}
              pressed={showArchived}
              onPressedChange={() => { setShowArchived(true); setConfirmArchiveId('') }}
            >
              {labels.archived}
            </Toggle>
          </div>
        ) : null}

        {pendingMove ? (
          <Alert variant="warning" role="alertdialog" aria-labelledby="confirm-stage-move-title" className="mt-6 outline-none">
            <div className="flex w-full flex-col items-start gap-2">
            <h3 id="confirm-stage-move-title" className="text-lg font-bold">{labels.confirmMoveTitle}</h3>
            <dl className="mt-2 grid gap-1">
              <div className="flex gap-2"><dt className="font-medium">{labels.stage}</dt><dd>{pendingMove.stage.name}</dd></div>
              <div className="flex gap-2"><dt className="font-medium">{labels.oldKind}</dt><dd>{kindLabel(pendingMove.stage.kind)}</dd></div>
              <div className="flex gap-2"><dt className="font-medium">{labels.newKind}</dt><dd>{kindLabel(pendingMove.newKind)}</dd></div>
              <div className="flex gap-2"><dt className="font-medium">{labels.affectedCount}</dt><dd>{pendingMove.count}</dd></div>
            </dl>
            <p className="mt-2">{labels.moveConsequence}</p>
            <form
              method="post"
              action={stagesAction}
              aria-busy={savingReorder}
              onSubmit={(event) => { event.preventDefault(); const move = pendingMove; if (move) void reorderForm.handleSubmit({ operation: 'confirm', stageId: move.stage.id, kind: move.newKind, beforeId: move.beforeId, count: move.count }) }}
            >
              <CsrfHidden token={csrf} />
              <input type="hidden" name="locale" value={locale} />
              <input type="hidden" name="operation" value="reorder" />
              <input type="hidden" name="stageId" value={pendingMove.stage.id} />
              <input type="hidden" name="kind" value={pendingMove.newKind} />
              <input type="hidden" name="beforeId" value={pendingMove.beforeId} />
              <input type="hidden" name="snapshot" value={context?.snapshot ?? ''} />
              <input type="hidden" name="confirmMove" value="true" />
              <input type="hidden" name="count" value={pendingMove.count} />
            <reorderForm.AppField name="confirmMove">
              {(field) => (
                <field.CheckboxField
                  name="confirm"
                  value="yes"
                  required
                  label={labels.confirmMoveCheckbox}
                  wrapperClassName="mt-3 flex items-center gap-2"
                />
              )}
            </reorderForm.AppField>
            <div className="mt-3 flex flex-wrap gap-2">
              <Button
                type="submit" className="min-h-11" disabled={busy !== null}
              >
                {labels.confirmMove}
              </Button>
              <Button type="button" variant="outline" className="min-h-11" disabled={busy !== null} onClick={() => setPendingMove(null)}>
                {labels.cancel}
              </Button>
            </div>
            </form>
            </div>
          </Alert>
        ) : null}

        {visible.length === 0 ? (
          <p className="mt-4 text-sm opacity-80">{stages.length === 0 ? labels.none : labels.filteredEmpty}</p>
        ) : (
          KINDS.filter((kind) => groupOf(kind).length > 0).map((kind) => {
            const group = groupOf(kind)
            return (
              <section key={kind} className="mt-6" aria-labelledby={`stage-group-${kind}`}>
                <h3 id={`stage-group-${kind}`} className="text-lg font-bold">{kindLabel(kind)}</h3>
                <ul className="mt-2 grid list-none gap-3 p-0">
                  {group.map((stage, index) => (
                    <li key={stage.id} className="settings-record flex flex-col rounded-2xl  bg-muted px-4 py-3">
                      <div className="flex flex-wrap items-center justify-between gap-3">
                        <span className="min-w-0 font-medium">{stage.name}</span>
                        {stage.archived ? <Badge >{labels.archived}</Badge> : null}
                      </div>
                      {!stage.archived && (context?.canUpdate || context?.canArchive) ? (
                        <div className="mt-3 flex flex-wrap gap-2">
                          {context.canUpdate ? (
                            <>
                              <Button
                                type="button" variant="outline" className="min-h-11" disabled={busy !== null || index === 0}
                                aria-label={`${labels.up}: ${stage.name}`}
                                onClick={() => submitReorder(stage.id, kind, group[index - 1]?.id ?? '')}
                              >
                                {labels.up}
                              </Button>
                              <Button
                                type="button" variant="outline" className="min-h-11" disabled={busy !== null || index === group.length - 1}
                                aria-label={`${labels.down}: ${stage.name}`}
                                onClick={() => submitReorder(stage.id, kind, group[index + 2]?.id ?? '')}
                              >
                                {labels.down}
                              </Button>
                              {KINDS.filter((target) => target !== kind).map((target) => (
                                <Button
                                  key={target}
                                  type="button" variant="ghost" className="min-h-11" disabled={busy !== null}
                                  aria-label={`${labels.moveTo} ${kindLabel(target)}: ${stage.name}`}
                                  onClick={() => submitReorder(stage.id, target, '')}
                                >
                                  {labels.moveTo} {kindLabel(target)}
                                </Button>
                              ))}
                            </>
                          ) : null}
                          {context.canArchive ? (
                            <Button
                              type="button" variant="ghost" className="min-h-11" disabled={busy !== null}
                              aria-label={`${labels.archive}: ${stage.name}`}
                              aria-expanded={confirmArchiveId === stage.id}
                              onClick={() => {
                                if (confirmArchiveId === stage.id) { setConfirmArchiveId(''); return }
                                archiveForm.setFieldValue('stageId', stage.id)
                                archiveForm.setFieldValue('confirm', false)
                                setConfirmArchiveId(stage.id)
                              }}
                            >
                              {labels.archive} {stage.name}
                            </Button>
                          ) : null}
                        </div>
                      ) : null}
                      {!stage.archived ? nativeStageForms(stage, kind, index, group) : null}
                      {confirmArchiveId === stage.id && context?.canArchive && !stage.archived ? (
                        <Alert variant="warning" role="alert" className="mt-3 outline-none">
                          <form
                            method="post"
                            action={stagesAction}
                            className="flex w-full flex-col items-start gap-2"
                            aria-busy={savingArchive}
                            onSubmit={(event) => { event.preventDefault(); void archiveForm.handleSubmit() }}
                          >
                            <CsrfHidden token={csrf} />
                            <input type="hidden" name="locale" value={locale} />
                            <input type="hidden" name="operation" value="archive" />
                            <input type="hidden" name="stageId" value={stage.id} />
                          <p>{labels.archiveNoRestore}</p>
                          <archiveForm.AppField name="confirm">
                            {(field) => (
                              <field.CheckboxField required
                                name="confirm"
                                value="yes"
                                label={`${labels.archiveConsequence} ${stage.name}`}
                                wrapperClassName="mt-2 flex items-center gap-2"
                              />
                            )}
                          </archiveForm.AppField>
                          <div className="mt-3 flex flex-wrap gap-2">
                            <Button
                              type="submit" variant="destructive" className="min-h-11" disabled={busy !== null}
                            >
                              {labels.archiveConfirm}
                            </Button>
                            <Button type="button" variant="outline" className="min-h-11" disabled={busy !== null} onClick={() => setConfirmArchiveId('')}>
                              {labels.cancel}
                            </Button>
                          </div>
                          </form>
                        </Alert>
                      ) : null}
                    </li>
                  ))}
                </ul>
              </section>
            )
          })
        )}
      </section>
    </div>
  )
}
