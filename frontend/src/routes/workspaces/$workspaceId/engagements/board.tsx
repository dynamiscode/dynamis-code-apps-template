import { Alert } from '../../../../components/ui/alert'
import { Badge } from '../../../../components/ui/badge'
import { AlertDialog } from '../../../../components/ui/alert-dialog'
import { FilterPanel } from '../../../../components/FilterPanel'
import { FilterActions, FilterCondition } from '../../../../components/FilterCondition'
import { Select } from '../../../../components/ui/select'
import { useEffect, useRef, useState } from 'react'
import { SelectField, applyProblem, useAppForm } from '../../../../lib/app-form'
import { parseRouteId } from '../../../../lib/route-id'
import { createFileRoute } from '@tanstack/react-router'
import { z } from 'zod'
import { useMutation, useSuspenseQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { engagementBoardOptions, moveEngagementBoardItem, type EngagementBoardKind, type EngagementBoardLoadResult } from '../../../../server/engagement-board'
import type { EngagementBoardItem } from '../../../../server/private-ui-types'
import { createLabels, useLabels, useLocale } from '../../../../lib/locale'
import { applyWorkspaceTerms } from '../../../../lib/workspace-terms'
import { RoutePending, RouteError } from '../../../../lib/route-boundaries'
import { StatePage } from '../../../../lib/state-page'
import { throwSignedOut } from '../../../../lib/auth-redirects'
import {headingPageClass, MUTED_TEXT} from '../../../../lib/table-classes'
import { EmptyState } from '../../../../lib/empty-state'


const KINDS: EngagementBoardKind[] = ['open', 'won', 'lost']

const LABELS = createLabels({
  title: 'Engagement board', back: 'Back to engagements',
  newTab: 'new tab',
  signedOut: 'Sign in to view the engagement board.',
  denied: 'Engagement board not available',
  deniedBody: 'You do not have access to the engagement board in this workspace.',
  open: 'Open', won: 'Won', lost: 'Lost',
  filters: 'Filters', field: 'Field', operator: 'Operator', value: 'Value', is: 'is', kind: 'Status', apply: 'Apply filters',
  help: 'Engagements grouped by stage. Use the stage picker on each engagement, then confirm, to move it. No drag is required.',
  emptyColumn: 'No engagements in this stage.', emptyBoard: 'No stages in this group yet.',
  archived: 'Archived', total: 'engagements', showing: 'Showing',
  moveTo: 'Move to stage', move: 'Move engagement', confirmMove: 'Confirm move', cancel: 'Cancel',
  record: 'Engagement', destination: 'New stage',
  saved: 'Engagement moved.', moving: 'Moving…',
  stale: 'This engagement has already moved. Review the current board and try again.',
  invalidMove: 'This stage move is not valid. Review the stages and try again.',
  deniedMove: 'This engagement board action is not available.',
  failure: 'The engagement could not be moved. Review the board and try again.',
  notAvailable: 'This engagement is not available.',
}, {
  title: 'Tablero de gestiones', back: 'Volver a gestiones',
  newTab: 'nueva pestaña',
  signedOut: 'Inicia sesión para ver el tablero de gestiones.',
  denied: 'Tablero de gestiones no disponible',
  deniedBody: 'No tienes acceso al tablero de gestiones en este espacio de trabajo.',
  open: 'Abiertas', won: 'Ganadas', lost: 'Perdidas',
  filters: 'Filtros', field: 'Campo', operator: 'Operador', value: 'Valor', is: 'es', kind: 'Estado', apply: 'Aplicar filtros',
  help: 'Gestiones agrupadas por etapa. Usa el selector de etapa en cada gestión y confirma para moverla. No necesitas arrastrar.',
  emptyColumn: 'No hay gestiones en esta etapa.', emptyBoard: 'Aún no hay etapas en este grupo.',
  archived: 'Archivada', total: 'gestiones', showing: 'Mostrando',
  moveTo: 'Mover a la etapa', move: 'Mover gestión', confirmMove: 'Confirmar movimiento', cancel: 'Cancelar',
  record: 'Gestión', destination: 'Nueva etapa',
  saved: 'Gestión movida.', moving: 'Moviendo…',
  stale: 'Esta gestión ya se movió. Revisa el tablero actual y vuelve a intentarlo.',
  invalidMove: 'Este movimiento de etapa no es válido. Revisa las etapas y vuelve a intentarlo.',
  deniedMove: 'Esta acción del tablero no está disponible.',
  failure: 'No se pudo mover la gestión. Revisa el tablero y vuelve a intentarlo.',
  notAvailable: 'Esta gestión no está disponible.',
})

// catch+prefault: missing/invalid -> 'open' (key always present, as manual validator)
const boardSearchSchema = z.object({
  kind: z.enum(['won', 'lost', 'open']).catch('open').prefault('open'),
})

type BoardSearch = z.infer<typeof boardSearchSchema>




export const Route = createFileRoute('/workspaces/$workspaceId/engagements/board')({
  head: () => ({ meta: [{ title: 'Engagement board' }] }),
  validateSearch: boardSearchSchema,
  loaderDeps: ({ search }: { search: BoardSearch }) => search,
  loader: async ({ params, deps, context }: { params: { workspaceId: string }; deps: BoardSearch; context: { queryClient: QueryClient } }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/engagements/board?kind=${deps.kind}`
    if (workspaceId === null) {
      return { status: 'denied' as const }
    }
    // QUERY-10/17: mandatory awaited query() prefetch (no .catch noop);
    // board is critical page data and a failed load propagates to the
    // error boundary as before. The suspense read in the component
    // resolves synchronously from this entry on SSR and client nav alike.
    const result = await context.queryClient.query(
      engagementBoardOptions({ workspaceId, kind: deps.kind }),
    )
    if (result.status === 'signed-out') {
      throwSignedOut({ returnTo })
    }
    return result
  },
  pendingComponent: RoutePending,
  errorComponent: ({ error, reset }) => <RouteError title="Something went wrong" message={error instanceof Error && error.message ? error.message : 'Unable to load this page. Please try again.'} onReset={reset} />,
  component: EngagementBoardPage,
})

type PendingMove = { item: EngagementBoardItem; stageId: string }

// One useAppForm instance per card: hooks cannot be called in the card map.
function BoardMoveForm({ item, options, moveTo, move, busy, onPick }: {
  item: EngagementBoardItem
  options: { id: string; name: string }[]
  moveTo: string
  move: string
  busy: boolean
  onPick: (item: EngagementBoardItem, stageId: string) => void
}) {
  const form = useAppForm({
    defaultValues: { stageId: '' },
    onSubmit: async ({ value }) => {
      if (!value.stageId || value.stageId === item.stageId) return
      onPick(item, value.stageId)
    },
  })
  return (
    <form className="mt-2 flex flex-col gap-2" noValidate onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}><form.AppForm>
      <form.AppField name="stageId">
        {(field) => (
          <SelectField id={`move-target-${item.id}`} name="stageId" required label={moveTo} labelClassName="text-sm font-medium" className="min-h-11 w-full" disabled={busy} items={[{ value: '', label: moveTo, disabled: true }, ...options.map((stage) => (
              ({ value: String(stage.id), label: stage.name })
            ))]} />
        )}
      </form.AppField>
      <form.SubmitButton id={`move-action-${item.id}`} variant="outline" className="min-h-11" disabled={busy}>
        {move}
      </form.SubmitButton>
    </form.AppForm></form>
  )
}

function EngagementBoardPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const workspaceIdNum = Number(params.workspaceId)
  const labels = useLabels(LABELS)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided denied view here instead of querying. Valid ids
  // render via EngagementBoardContent, whose options the loader already
  // prefetched through queryClient.query.
  if (!Number.isInteger(workspaceIdNum) || workspaceIdNum <= 0) {
    return loaderData.status === 'denied' ? (
      <StatePage headingId="engagement-board-denied-heading" title={labels.denied} text={labels.deniedBody} sectionClassName="flex min-w-0 flex-col border-y border-border py-4" innerClassName="">
        <a className="mt-4 underline underline-offset-2 w-fit" href={`/workspaces/${encodeURIComponent(params.workspaceId)}/engagements`}>{labels.back}</a>
      </StatePage>
    ) : null
  }
  return <EngagementBoardContent workspaceIdNum={workspaceIdNum} />
}

function EngagementBoardContent({ workspaceIdNum }: { workspaceIdNum: number }) {
  const search = Route.useSearch()
  const params = Route.useParams()
  const baseLabels = useLabels(LABELS)
  const locale = useLocale()
  const feedbackRef = useRef<HTMLDivElement>(null)
  const workspaceId = workspaceIdNum
  const kind = search.kind
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). Hydration-safe by
  // construction: on SSR the loader await fills the dehydrated entry before
  // hydration, and on client navigation the loader awaits the same key
  // before this component commits — so the suspense read resolves
  // synchronously in both paths and never suspends cold (no mismatch, no
  // loader-data fallback needed). Suspend-on-kind-change can only occur
  // if the cache entry is absent at commit (e.g. evicted), which the
  // route pendingComponent above covers inside the shell. signed-out/
  // denied arrive as resolved values, not throws, so the denied branch
  // below renders them unchanged; only a failed load throws, to
  // RouteError/the loader await. QUERY-24 optimistic move is unchanged:
  // it snapshots and writes raw EngagementBoardLoadResult cache entries,
  // and select only shapes this read.
  const boardOptions = engagementBoardOptions({ workspaceId, kind })
  const queryClient = useQueryClient()
  const { data } = useSuspenseQuery(boardOptions)

  const board = data.status === 'ok' ? data.board : null
  const labels = applyWorkspaceTerms(baseLabels, locale, board?.workItemLabelSingular, board?.workItemLabelPlural)
  const csrf = data.status === 'ok' ? data.csrf : null

  const [pending, setPending] = useState<PendingMove | null>(null)
  const [busyId, setBusyId] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [saved, setSaved] = useState<PendingMove | null>(null)
  const [filterOpen, setFilterOpen] = useState(false)
  const [kindDraft, setKindDraft] = useState(kind)

  useEffect(() => {
    if (error || saved) requestAnimationFrame(() => feedbackRef.current?.focus())
  }, [error, saved])

  const engagementsHref = `/workspaces/${encodeURIComponent(params.workspaceId)}/engagements`

  function onPick(item: EngagementBoardItem, stageId: string) {
    // One move at a time: a second pick/mutation would let the first
    // rollback overwrite it with a stale whole-cache snapshot.
    if (pending || busyId !== '' || moveMutation.isPending || stageId === item.stageId) return
    setSaved(null)
    setError(null)
    setPending({ item, stageId })
  }

  // QUERY-20/24: optimistic move over the board query cache (JS only; the
  // native form/selection above is untouched). onMutate snapshots and moves
  // the card provisionally; resolved problem outcomes (stale/conflict etc.
  // arrive as values, not throws) roll back in onSuccess, thrown failures in
  // onError, and onSettled always invalidates so the server stays authority.
  const moveMutation = useMutation({
    mutationFn: (vars: { item: EngagementBoardItem; stageId: string; csrf: string }) =>
      moveEngagementBoardItem({
        data: {
          workspaceId,
          engagementId: vars.item.id,
          stageId: vars.stageId,
          expectedStageId: vars.item.stageId,
          csrf: vars.csrf,
        },
      }),
    onMutate: async (vars) => {
      // Same-stage is a no-op (picker already excludes it; this guards a
      // stale item snapshot) — filtering it out would vanish the card.
      if (vars.stageId === vars.item.stageId) return { previous: queryClient.getQueryData<EngagementBoardLoadResult>(boardOptions.queryKey) }
      await queryClient.cancelQueries({ queryKey: boardOptions.queryKey })
      const previous = queryClient.getQueryData<EngagementBoardLoadResult>(boardOptions.queryKey)
      if (previous?.status === 'ok') {
        const moved: EngagementBoardItem = { ...vars.item, stageId: vars.stageId }
        queryClient.setQueryData<EngagementBoardLoadResult>(boardOptions.queryKey, {
          ...previous,
          board: {
            ...previous.board,
            columns: previous.board.columns.map((column) => {
              const isSource = column.engagements.some((entry) => entry.id === vars.item.id)
              const isTarget = column.stage.id === vars.stageId
              if (!isSource && !isTarget) return column
              return {
                ...column,
                engagements: [
                  ...(isSource ? column.engagements.filter((entry) => entry.id !== vars.item.id) : column.engagements),
                  ...(isTarget && !isSource ? [moved] : []),
                ],
                total: Math.max(0, column.total + (isTarget && !isSource ? 1 : 0) - (isSource ? 1 : 0)),
              }
            }),
          },
        })
      }
      return { previous }
    },
    onError: (_error, _vars, context) => {
      if (context?.previous) queryClient.setQueryData(boardOptions.queryKey, context.previous)
    },
    onSuccess: (outcome, _vars, context) => {
      if (outcome.status !== 200 && context?.previous) {
        queryClient.setQueryData(boardOptions.queryKey, context.previous)
      }
    },
    onSettled: () => queryClient.invalidateQueries({ queryKey: boardOptions.queryKey }),
  })

  async function onConfirmMove() {
    if (!pending || !csrf) return
    setBusyId(pending.item.id)
    setError(null)
    try {
      const outcome = await moveMutation.mutateAsync({ item: pending.item, stageId: pending.stageId, csrf })
      if (outcome.status === 200 && outcome.result) {
        setPending(null)
        setSaved(pending)
        await queryClient.invalidateQueries({ queryKey: boardOptions.queryKey })
      } else if (outcome.problem) {
        setPending(null)
        applyProblem({
          problem: outcome.problem, status: outcome.status,
          rules: [
            { status: 409, message: labels.stale },
            { code: 'engagement-board-stale', message: labels.stale },
            { status: 422, message: labels.invalidMove },
            { code: 'engagement-board-invalid', message: labels.invalidMove },
            { status: 403, message: labels.deniedMove },
            { code: 'engagement-board-denied', message: labels.deniedMove },
            { status: 404, message: labels.notAvailable },
            { code: 'engagement-board-not-found', message: labels.notAvailable },
          ],
          fallback: labels.failure, setError,
          onMatch: ({ message }) => {
            if (message === labels.stale || message === labels.notAvailable) {
              void queryClient.invalidateQueries({ queryKey: boardOptions.queryKey })
            }
          },
        })
      } else {
        setPending(null)
        setError(labels.failure)
      }
    } catch {
      setPending(null)
      setError(labels.failure)
    } finally {
      setBusyId('')
    }
  }

  // 'signed-out' cannot arrive here from the loader (it redirects), but a
  // client refetch can surface it via suspense; fail closed to denied copy.
  if (data.status === 'denied' || data.status === 'signed-out') {
    return (
      <div className="flex flex-col gap-4">
        <a className="underline underline-offset-2 w-fit" href={engagementsHref}>{labels.back}</a>
        <section className="flex min-w-0 flex-col border-y border-border py-4" aria-labelledby="engagement-board-denied-heading">
          <h1 id="engagement-board-denied-heading" className={headingPageClass}>{labels.denied}</h1>
          <p className="mt-2">{labels.deniedBody}</p>
        </section>
      </div>
    )
  }

  const moveTargetName = (stageId: string) =>
    board?.moveTargets.find((stage) => stage.id === stageId)?.name ?? stageId

  return (
    <div className="flex flex-col gap-4">
      <a className="underline underline-offset-2 w-fit" href={engagementsHref}>{labels.back}</a>
      <header>
        <h1 className={headingPageClass}>{labels.title}</h1>
        <p className="mt-1">{labels.help}</p>
      </header>

      <FilterPanel count={Number(kind !== 'open')} labels={{ filters: labels.filters }} open={filterOpen} onOpenChange={(open) => {
        if (open) setKindDraft(kind)
        setFilterOpen(open)
      }}>
        <form method="get" aria-label={labels.title} className="flex flex-col gap-4 p-4">
          <FilterCondition
            field={<div><span className="block font-medium">{labels.field}</span><span className="flex min-h-11 items-center">{labels.kind}</span></div>}
            operator={<div><span className="block font-medium">{labels.operator}</span><span className="flex min-h-11 items-center">{labels.is}</span></div>}
            value={<div className="min-w-0 font-medium">
              <label htmlFor="engagement-board-kind" className="block">{labels.value}</label>
              <Select
                id="engagement-board-kind"
                name="kind"
                aria-label={`${labels.kind}: ${labels.value}`}
                value={kindDraft}
                onValueChange={(next) => setKindDraft(KINDS.find((k) => k === next) ?? 'open')}
                className="mt-1 min-h-11 w-full"
                items={KINDS.map((k) => ({ value: k, label: labels[k] }))}
              />
            </div>}
          />
          <FilterActions applyLabel={labels.apply} cancelLabel={labels.cancel} onCancel={() => setFilterOpen(false)} />
        </form>
      </FilterPanel>

      {saved ? (
        <Alert ref={feedbackRef} tabIndex={-1} role="status" variant="success">
          <span className="[overflow-wrap:anywhere]">
            <strong>{labels.saved}</strong>
            <span className="block">{saved.item.name}</span>
            <span className="block">{labels.destination}: {moveTargetName(saved.stageId)}</span>
          </span>
        </Alert>
      ) : null}

      {error ? (
        <Alert ref={feedbackRef} id="engagement-board-error" tabIndex={-1} role="alert" variant="destructive">
          <span>{error}</span>
        </Alert>
      ) : null}

      <AlertDialog
        open={Boolean(pending && csrf)}
        title={labels.confirmMove}
        description={pending && <>
          {labels.record}
          <strong className="mb-3 block text-foreground">{pending.item.name}</strong>
          {labels.destination}
          <strong className="block text-foreground">{moveTargetName(pending.stageId)}</strong>
        </>}
        confirmLabel={busyId ? labels.moving : labels.confirmMove}
        cancelLabel={labels.cancel}
        confirmDisabled={Boolean(busyId)}
        onConfirm={onConfirmMove}
        onOpenChange={(open) => {
          if (open || busyId || !pending) return
          setPending(null)
          requestAnimationFrame(() => document.getElementById(`move-action-${pending.item.id}`)?.focus({ preventScroll: true }))
        }}
      />

      {!board || board.columns.length === 0 ? (
        <p>{labels.emptyBoard}</p>
      ) : (
        <div className="flex gap-4 overflow-x-auto pb-2">
          {board.columns.map((column) => (
            <section
              key={column.stage.id}
              className="flex min-w-72 flex-1 flex-col border-t-2 border-primary bg-muted p-3"
              aria-labelledby={`engagement-board-stage-${column.stage.id}`}
            >
              <h2 id={`engagement-board-stage-${column.stage.id}`} className="text-lg font-bold [overflow-wrap:anywhere]">
                {column.stage.name}
                {column.stage.archived ? (
                  <Badge variant="outline" className="ml-2">{labels.archived}</Badge>
                ) : null}
              </h2>
              <p className="mt-1 text-sm text-muted-foreground">
                {column.total} {labels.total}
                {column.total > column.engagements.length
                  ? ` · ${labels.showing} ${column.engagements.length}`
                  : ''}
              </p>
              {column.engagements.length === 0 ? (
                <EmptyState as="p" className="mt-3 text-sm text-muted-foreground" description={labels.emptyColumn} />

              ) : (
                <ul className="mt-3 flex flex-col gap-3">
                  {column.engagements.map((item) => (
                    <li key={item.id} className="rounded-md bg-background p-3">
                      <a className="block font-medium [overflow-wrap:anywhere]" href={`${engagementsHref}/${encodeURIComponent(item.id)}`} target="_blank" rel="noopener noreferrer">
                        <span className="underline underline-offset-4">{item.name}</span>{' '}
                        <span className="text-sm font-normal">({labels.newTab})</span>
                      </a>
                      <p className={MUTED_TEXT}>{item.clientName}</p>
                      {item.canUpdate && csrf ? (
                        <BoardMoveForm
                          item={item}
                          options={board.moveTargets.filter((stage) => stage.id !== item.stageId)}
                          moveTo={labels.moveTo}
                          move={labels.move}
                          busy={pending !== null || busyId !== '' || moveMutation.isPending}
                          onPick={onPick}
                        />
                      ) : null}
                    </li>
                  ))}
                </ul>
              )}
            </section>
          ))}
        </div>
      )}
    </div>
  )
}
