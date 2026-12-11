import { Alert } from '../../../../components/ui/alert'
import { Badge } from '../../../../components/ui/badge'
import { Button, buttonVariants } from '../../../../components/ui/button'
import { useEffect, useRef, useState } from 'react'
import { useAppForm } from '../../../../lib/app-form'
import { createFileRoute, getRouteApi, Link, redirect } from '@tanstack/react-router'
import { z } from 'zod'
import { useMutation, useSuspenseQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { engagementBoardOptions, moveEngagementBoardItem, type EngagementBoardKind, type EngagementBoardLoadResult, type EngagementBoardView } from '../../../../server/engagement-board'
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

// catch+prefault: missing/invalid -> 'open' (key always present, as manual validator)
const boardSearchSchema = z.object({
  kind: z.enum(['won', 'lost', 'open']).catch('open').prefault('open'),
})

type BoardSearch = z.infer<typeof boardSearchSchema>

const rootApi = getRouteApi('__root__')

function RoutePending() {
  return (
    <div aria-busy="true" className="mx-auto max-w-xl p-6">
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <span className="sr-only">Loading…</span>
    </div>
  )
}

function RouteError({ error, reset }: { error: unknown; reset?: () => void }) {
  const message = error instanceof Error && error.message ? error.message : 'Unable to load this page. Please try again.'
  return (
    <div role="alert" className="mx-auto max-w-xl p-6">
      <h1 className="text-2xl font-bold">Something went wrong</h1>
      <p className="mt-2">{message}</p>
      {reset ? (
        <button type="button" className={`mt-4 ${buttonVariants()}`} onClick={reset}>
          Try again
        </button>
      ) : null}
    </div>
  )
}

export const Route = createFileRoute('/workspaces/$workspaceId/engagements/board')({
  head: () => ({ meta: [{ title: 'Engagement board' }] }),
  validateSearch: boardSearchSchema,
  loaderDeps: ({ search }: { search: BoardSearch }) => search,
  loader: async ({ params, deps, context }: { params: { workspaceId: string }; deps: BoardSearch; context: { queryClient: QueryClient } }) => {
    const workspaceId = Number(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/engagements/board?kind=${deps.kind}`
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) {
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
      throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
    }
    return result
  },
  pendingComponent: RoutePending,
  errorComponent: RouteError,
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
    <form method="post" className="mt-2 flex flex-col gap-2" noValidate onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}>
      <form.AppField name="stageId">
        {(field) => (
          <field.NativeSelectField id={`move-target-${item.id}`} name="stageId" required label={moveTo} labelClassName="text-sm font-medium" className="min-h-11 w-full" disabled={busy}>
            <option value="" disabled>{moveTo}</option>
            {options.map((stage) => (
              <option key={stage.id} value={stage.id}>{stage.name}</option>
            ))}
          </field.NativeSelectField>
        )}
      </form.AppField>
      <form.SubmitButton variant="outline" className="min-h-11" disabled={busy}>
        {move}
      </form.SubmitButton>
    </form>
  )
}

function EngagementBoardStatusView({ data }: { data: EngagementBoardView }) {
  const params = Route.useParams()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  if (data.status !== 'denied') return null
  const engagementsHref = `/workspaces/${encodeURIComponent(params.workspaceId)}/engagements`
  return (
    <div className="flex flex-col gap-4">
      <a className="underline underline-offset-2 w-fit" href={engagementsHref}>{labels.back}</a>
      <section className="flex min-w-0 flex-col rounded-2xl bg-background p-5 shadow-xl" aria-labelledby="engagement-board-denied-heading">
        <h1 id="engagement-board-denied-heading" className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </section>
    </div>
  )
}

function EngagementBoardPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const workspaceIdNum = Number(params.workspaceId)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided denied view here instead of querying. Valid ids
  // render via EngagementBoardContent, whose options the loader already
  // prefetched through queryClient.query.
  if (!Number.isInteger(workspaceIdNum) || workspaceIdNum <= 0) {
    return <EngagementBoardStatusView data={loaderData} />
  }
  return <EngagementBoardContent workspaceIdNum={workspaceIdNum} />
}

function EngagementBoardContent({ workspaceIdNum }: { workspaceIdNum: number }) {
  const search = Route.useSearch()
  const params = Route.useParams()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const errorRef = useRef<HTMLDivElement>(null)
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
  const csrf = data.status === 'ok' ? data.csrf : null

  const [pending, setPending] = useState<PendingMove | null>(null)
  const [busyId, setBusyId] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [saved, setSaved] = useState(false)

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  const engagementsHref = `/workspaces/${encodeURIComponent(params.workspaceId)}/engagements`

  function showProblem(code: string | undefined, status: number) {
    if (status === 409 || code === 'engagement-board-stale') { setError(labels.stale); void queryClient.invalidateQueries({ queryKey: boardOptions.queryKey }); return }
    if (status === 422 || code === 'engagement-board-invalid') { setError(labels.invalidMove); return }
    if (status === 403 || code === 'engagement-board-denied') { setError(labels.deniedMove); return }
    if (status === 404 || code === 'engagement-board-not-found') { setError(labels.notAvailable); void queryClient.invalidateQueries({ queryKey: boardOptions.queryKey }); return }
    setError(labels.failure)
  }

  function onPick(item: EngagementBoardItem, stageId: string) {
    // One move at a time: a second pick/mutation would let the first
    // rollback overwrite it with a stale whole-cache snapshot.
    if (pending || busyId !== '' || moveMutation.isPending || stageId === item.stageId) return
    setSaved(false)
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
        setSaved(true)
        await queryClient.invalidateQueries({ queryKey: boardOptions.queryKey })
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

  // 'signed-out' cannot arrive here from the loader (it redirects), but a
  // client refetch can surface it via suspense; fail closed to denied copy.
  if (data.status === 'denied' || data.status === 'signed-out') {
    return (
      <div className="flex flex-col gap-4">
        <a className="underline underline-offset-2 w-fit" href={engagementsHref}>{labels.back}</a>
        <section className="flex min-w-0 flex-col rounded-2xl bg-background p-5 shadow-xl" aria-labelledby="engagement-board-denied-heading">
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
      <a className="underline underline-offset-2 w-fit" href={engagementsHref}>{labels.back}</a>
      <header>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1">{labels.help}</p>
      </header>

      <nav aria-label={labels.title} className="flex flex-wrap gap-2">
        {KINDS.map((k) => (
          <Link
            key={k}
            to="/workspaces/$workspaceId/engagements/board"
            params={{ workspaceId: params.workspaceId }}
            search={{ kind: k }}
            aria-current={k === kind ? 'page' : undefined}
            className={k === kind ? buttonVariants({ className: 'min-h-11' }) : buttonVariants({ variant: 'outline', className: 'min-h-11' })}
          >
            {labels[k]}
          </Link>
        ))}
      </nav>

      {saved ? (
        <Alert role="status" variant="success">
          <span>{labels.saved}</span>
        </Alert>
      ) : null}

      {error ? (
        <Alert ref={errorRef} id="engagement-board-error" tabIndex={-1} role="alert" variant="destructive" className="outline-none">
          <span>{error}</span>
        </Alert>
      ) : null}

      {pending && csrf ? (
        <section className="flex min-w-0 flex-col rounded-2xl bg-background p-5 shadow-xl" aria-labelledby="engagement-board-confirm-heading">
          <h2 id="engagement-board-confirm-heading" className="text-xl font-bold">{labels.confirmMove}</h2>
          <p className="mt-2">
            {labels.confirmText} <strong>{pending.item.name}</strong> → <strong>{moveTargetName(pending.stageId)}</strong>
          </p>
          <div className="mt-4 flex flex-wrap gap-2">
            <Button type="button" className="min-h-11" disabled={busyId !== ''} onClick={() => void onConfirmMove()}>
              {busyId !== '' ? labels.moving : labels.confirmMove}
            </Button>
            <Button type="button" variant="outline" className="min-h-11" disabled={busyId !== ''} onClick={() => setPending(null)}>
              {labels.cancel}
            </Button>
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
              className="flex min-w-72 flex-1 flex-col rounded-2xl bg-background p-4 shadow-xl"
              aria-labelledby={`engagement-board-stage-${column.stage.id}`}
            >
              <h2 id={`engagement-board-stage-${column.stage.id}`} className="text-lg font-bold">
                {column.stage.name}
                {column.stage.archived ? (
                  <Badge variant="outline" className="ml-2">{labels.archived}</Badge>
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
                    <li key={item.id} className="rounded-2xl bg-muted p-3">
                      <p className="font-medium">{item.name}</p>
                      <p className="text-sm opacity-80">{item.clientName}</p>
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
