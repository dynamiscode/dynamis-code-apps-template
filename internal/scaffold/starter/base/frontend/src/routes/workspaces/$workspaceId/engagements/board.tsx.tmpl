import { cardClass } from '../../../../components/ui/card'
import { alertVariants } from '../../../../components/ui/alert'
import { badgeVariants } from '../../../../components/ui/badge'
import { Select } from '../../../../components/ui/select'
import { buttonVariants } from '../../../../components/ui/button'
import { FilterPanel } from '../../../../components/FilterPanel'
import { FilterActions, FilterCondition } from '../../../../components/FilterCondition'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, getRouteApi, redirect, useRouter } from '@tanstack/react-router'
import { loadEngagementBoard, moveEngagementBoardItem, type EngagementBoardKind } from '../../../../server/engagement-board'
import type { EngagementBoardItem } from '../../../../server/private-ui-types'

type Locale = 'en' | 'es'

const KINDS: EngagementBoardKind[] = ['open', 'won', 'lost']

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Engagement board', back: 'Back to engagements',
    signedOut: 'Sign in to view the engagement board.',
    denied: 'Engagement board not available',
    deniedBody: 'You do not have access to the engagement board in this workspace.',
    open: 'Open', won: 'Won', lost: 'Lost',
    filters: 'Filters', field: 'Field', operator: 'Operator', value: 'Value', is: 'is', kind: 'Status', apply: 'Apply filters',
    help: 'Engagements grouped by stage. Use the stage picker on an engagement, then confirm, to move it. No drag is required.',
    emptyColumn: 'No engagements in this stage.', emptyBoard: 'No stages in this group yet.',
    archived: 'Archived', total: 'engagements', showing: 'Showing',
    moveTo: 'Move to stage', move: 'Move engagement', confirmMove: 'Confirm move', cancel: 'Cancel',
    confirmText: 'Move this engagement to the selected stage?',
    saved: 'Engagement moved.', moving: 'Moving…',
    stale: 'This engagement has already moved. Review the current board and try again.',
    invalidMove: 'This stage move is not valid. Review the stages and try again.',
    deniedMove: 'This engagement board action is not available.',
    failure: 'The engagement could not be moved. Review the board and try again.',
    notAvailable: 'This engagement is not available.',
  },
  es: {
    title: 'Tablero de gestiones', back: 'Volver a gestiones',
    signedOut: 'Inicia sesión para ver el tablero de gestiones.',
    denied: 'Tablero de gestiones no disponible',
    deniedBody: 'No tienes acceso al tablero de gestiones en este espacio de trabajo.',
    open: 'Abiertas', won: 'Ganadas', lost: 'Perdidas',
    filters: 'Filtros', field: 'Campo', operator: 'Operador', value: 'Valor', is: 'es', kind: 'Estado', apply: 'Aplicar filtros',
    help: 'Gestiones agrupadas por etapa. Usa el selector de etapa en una gestión y confirma para moverla. No necesitas arrastrar.',
    emptyColumn: 'No hay gestiones en esta etapa.', emptyBoard: 'Aún no hay etapas en este grupo.',
    archived: 'Archivada', total: 'gestiones', showing: 'Mostrando',
    moveTo: 'Mover a la etapa', move: 'Mover gestión', confirmMove: 'Confirmar movimiento', cancel: 'Cancelar',
    confirmText: '¿Mover esta gestión a la etapa seleccionada?',
    saved: 'Gestión movida.', moving: 'Moviendo…',
    stale: 'Esta gestión ya se movió. Revisa el tablero actual y vuelve a intentarlo.',
    invalidMove: 'Este movimiento de etapa no es válido. Revisa las etapas y vuelve a intentarlo.',
    deniedMove: 'Esta acción del tablero no está disponible.',
    failure: 'No se pudo mover la gestión. Revisa el tablero y vuelve a intentarlo.',
    notAvailable: 'Esta gestión no está disponible.',
  },
}

type BoardSearch = { kind: EngagementBoardKind }

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/engagements/board')({
  head: () => ({ meta: [{ title: 'Engagement board' }] }),
  validateSearch: (search: Record<string, unknown>): BoardSearch => ({
    kind: search.kind === 'won' || search.kind === 'lost' ? search.kind : 'open',
  }),
  loaderDeps: ({ search }: { search: BoardSearch }) => search,
  loader: ({ params, deps }: { params: { workspaceId: string }; deps: BoardSearch }) => {
    const workspaceId = Number(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/engagements/board?kind=${deps.kind}`
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) {
      return Promise.resolve({ status: 'denied' as const })
    }
    return loadEngagementBoard({ data: { workspaceId, kind: deps.kind } }).then((result) => {
      if (result.status === 'signed-out') {
        throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
      }
      return result
    })
  },
  component: EngagementBoardPage,
})

type PendingMove = { item: EngagementBoardItem; stageId: string }

function EngagementBoardPage() {
  const data = Route.useLoaderData()
  const search = Route.useSearch()
  const params = Route.useParams()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const router = useRouter()
  const errorRef = useRef<HTMLDivElement>(null)
  const workspaceId = Number(params.workspaceId)
  const kind = search.kind

  const board = data.status === 'ok' ? data.board : null
  const csrf = data.status === 'ok' ? data.csrf : null

  const [targets, setTargets] = useState<Record<string, string>>({})
  const [pending, setPending] = useState<PendingMove | null>(null)
  const [busyId, setBusyId] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [saved, setSaved] = useState(false)
  const [filterOpen, setFilterOpen] = useState(false)
  const [kindDraft, setKindDraft] = useState(kind)

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  const engagementsHref = `/workspaces/${encodeURIComponent(params.workspaceId)}/engagements`

  function showProblem(code: string | undefined, status: number) {
    if (status === 409 || code === 'engagement-board-stale') { setError(labels.stale); void router.invalidate(); return }
    if (status === 422 || code === 'engagement-board-invalid') { setError(labels.invalidMove); return }
    if (status === 403 || code === 'engagement-board-denied') { setError(labels.deniedMove); return }
    if (status === 404 || code === 'engagement-board-not-found') { setError(labels.notAvailable); void router.invalidate(); return }
    setError(labels.failure)
  }

  function onPick(item: EngagementBoardItem, event: FormEvent) {
    event.preventDefault()
    const stageId = targets[item.id] ?? ''
    if (!stageId || stageId === item.stageId) return
    setSaved(false)
    setError(null)
    setPending({ item, stageId })
  }

  async function onConfirmMove() {
    if (!pending || !csrf) return
    setBusyId(pending.item.id)
    setError(null)
    try {
      const outcome = await moveEngagementBoardItem({
        data: {
          workspaceId,
          engagementId: pending.item.id,
          stageId: pending.stageId,
          expectedStageId: pending.item.stageId,
          csrf,
        },
      })
      if (outcome.status === 200 && outcome.result) {
        setPending(null)
        setSaved(true)
        await router.invalidate()
      } else if (outcome.problem) {
        setPending(null)
        showProblem(outcome.problem.code, outcome.status)
      } else {
        setPending(null)
        setError(labels.failure)
      }
    } catch {
      setError(labels.failure)
    } finally {
      setBusyId('')
    }
  }

  if (data.status === 'denied') {
    return (
      <div className="flex flex-col gap-4">
        <a className="underline underline-offset-4 w-fit" href={engagementsHref}>{labels.back}</a>
        <section className={`${cardClass} min-w-0 p-5`} aria-labelledby="engagement-board-denied-heading">
          <h1 id="engagement-board-denied-heading" className="text-2xl font-bold">{labels.denied}</h1>
          <p className="mt-2">{labels.deniedBody}</p>
        </section>
      </div>
    )
  }

  const moveTargetName = (stageId: string) =>
    board?.moveTargets.find((stage) => stage.id === stageId)?.name ?? stageId

  return (
    <div className="flex flex-col gap-4">
      <a className="underline underline-offset-4 w-fit" href={engagementsHref}>{labels.back}</a>
      <header>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1">{labels.help}</p>
      </header>

      <FilterPanel count={Number(kind !== 'open')} labels={ { filters: labels.filters }} open={filterOpen} onOpenChange={(open) => {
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
        <div role="status" className={alertVariants({ variant: 'success' })}>
          <span>{labels.saved}</span>
        </div>
      ) : null}

      {error ? (
        <div ref={errorRef} id="engagement-board-error" tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}>
          <span>{error}</span>
        </div>
      ) : null}

      {pending && csrf ? (
        <section className={`${cardClass} min-w-0 p-5`} aria-labelledby="engagement-board-confirm-heading">
          <h2 id="engagement-board-confirm-heading" className="text-xl font-bold">{labels.confirmMove}</h2>
          <p className="mt-2">
            {labels.confirmText} <strong>{pending.item.name}</strong> → <strong>{moveTargetName(pending.stageId)}</strong>
          </p>
          <div className="mt-4 flex flex-wrap gap-2">
            <button type="button" className={buttonVariants({ variant: 'default', className: 'min-h-11' })} disabled={busyId !== ''} onClick={() => void onConfirmMove()}>
              {busyId !== '' ? labels.moving : labels.confirmMove}
            </button>
            <button type="button" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} disabled={busyId !== ''} onClick={() => setPending(null)}>
              {labels.cancel}
            </button>
          </div>
        </section>
      ) : null}

      {!board || board.columns.length === 0 ? (
        <p>{labels.emptyBoard}</p>
      ) : (
        <div className="flex gap-4 overflow-x-auto pb-2">
          {board.columns.map((column) => (
            <section
              key={column.stage.id}
              className={`${cardClass} min-w-72 flex-1 p-4`}
              aria-labelledby={`engagement-board-stage-${column.stage.id}`}
            >
              <h2 id={`engagement-board-stage-${column.stage.id}`} className="text-lg font-bold">
                {column.stage.name}
                {column.stage.archived ? (
                  <span className={badgeVariants({ variant: 'outline', className: 'ml-2' })}>{labels.archived}</span>
                ) : null}
              </h2>
              <p className="mt-1 text-sm opacity-80">
                {column.total} {labels.total}
                {column.total > column.engagements.length
                  ? ` · ${labels.showing} ${column.engagements.length}`
                  : ''}
              </p>
              {column.engagements.length === 0 ? (
                <p className="mt-3 text-sm opacity-80">{labels.emptyColumn}</p>
              ) : (
                <ul className="mt-3 flex flex-col gap-3">
                  {column.engagements.map((item) => (
                    <li key={item.id} className="rounded-sm bg-muted p-3">
                      <p className="font-medium">{item.name}</p>
                      <p className="text-sm opacity-80">{item.clientName}</p>
                      {item.canUpdate && csrf ? (
                        <form method="post" className="mt-2 flex flex-col gap-2" noValidate onSubmit={(event) => onPick(item, event)}>
                          {/* SDK-074 class A/SDK-083 MAY-REPLACE re-checked: no action=, no route POST handler, onPick reads targets state and confirm calls the board-move server fn (Go endpoint is _internal JSON, not a form post) — JS-only proven. */}
                          <label htmlFor={`move-target-${item.id}`} className="text-sm font-medium">
                            {labels.moveTo}
                          </label>
                          <Select
                            id={`move-target-${item.id}`}
                            name="stageId"
                            required
                            className="min-h-11 w-full"
                            items={[
                              { value: '', label: labels.moveTo, disabled: true },
                              ...board.moveTargets
                                .filter((stage) => stage.id !== item.stageId)
                                .map((stage) => ({ value: stage.id, label: stage.name })),
                            ]}
                            value={targets[item.id] ?? ''}
                            onValueChange={(value) =>
                              setTargets((prev) => ({ ...prev, [item.id]: value ?? '' }))
                            }
                          />
                          <button type="submit" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} disabled={busyId !== ''}>
                            {labels.move}
                          </button>
                        </form>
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
