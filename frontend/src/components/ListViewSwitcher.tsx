import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from 'react'
import { useMutation } from '@tanstack/react-query'
import { useHydrated } from '@tanstack/react-router'
import { useServerFn } from '@tanstack/react-start'
import { mutateWorkspaceListView, type ListViewAction, type MutateListViewInput } from '../server/list-views'
import type { ListViewsContext } from '../server/private-ui-types'
import { Button, buttonVariants } from './ui/button'
import { Input } from './ui/input'
import { Badge } from './ui/badge'
import { Checkbox } from './ui/checkbox'
import { cn } from '../lib/utils'
import { createLabels, type Locale } from '../lib/locale'

const LABELS = createLabels({
    title: 'Saved views',
    intro: 'Apply a saved view, or save the current filters as a new one.',
    all: 'All',
    applied: 'Applied',
    apply: 'Apply',
    default: 'Default',
    shared: 'Shared',
    manage: 'Manage',
    makeDefault: 'Make default',
    clearDefault: 'Clear default',
    rename: 'Rename',
    name: 'Name',
    sharedLabel: 'Share with workspace',
    saveView: 'Save view',
    updateView: 'Update view to current filters',
    deleteView: 'Delete view',
    applyFailed: 'That saved view could not be applied.',
    saveFailed: 'That saved view could not be saved.',
    loading: 'Loading saved views…',
    unavailable: 'Saved views are not available here.',
    deleteConfirm: 'Delete this saved view?',
    columns: 'Columns',
    moveUp: 'Move up',
    moveDown: 'Move down',
  }, {
    title: 'Vistas guardadas',
    intro: 'Aplica una vista guardada o guarda los filtros actuales como una nueva.',
    all: 'Todas',
    applied: 'Aplicada',
    apply: 'Aplicar',
    default: 'Predeterminada',
    shared: 'Compartida',
    manage: 'Administrar',
    makeDefault: 'Hacer predeterminada',
    clearDefault: 'Quitar predeterminada',
    rename: 'Renombrar',
    name: 'Nombre',
    sharedLabel: 'Compartir con el espacio de trabajo',
    saveView: 'Guardar vista',
    updateView: 'Actualizar vista con los filtros actuales',
    deleteView: 'Eliminar vista',
    applyFailed: 'No se pudo aplicar esa vista guardada.',
    saveFailed: 'No se pudo guardar esa vista guardada.',
    loading: 'Cargando vistas guardadas…',
    unavailable: 'Las vistas guardadas no están disponibles aquí.',
    deleteConfirm: '¿Eliminar esta vista guardada?',
    columns: 'Columnas',
    moveUp: 'Subir',
    moveDown: 'Bajar',
  })

type ListViewSwitcherProps = {
  workspaceId: number
  listKey: string
  csrf: string | null
  initialViews: ListViewsContext | null
  columnLabels: Record<string, string>
  /** Query string this list would save (filters/sort/order, no search or paging). */
  currentQuery: string
  /** Current search text, preserved across apply like the legacy routes. */
  currentQ?: string
  /** False when the current state cannot be saved (e.g. archived scope). */
  canSave?: boolean
  locale?: Locale
  /** Navigate to a saved query string ('' = bare list). */
  onApplied: (query: string) => void
  onColumns?: (columns: Pick<ListViewsContext, 'visible' | 'order'>) => void
}

function sameQuery(a: string, b: string): boolean {
  const norm = (value: string) => {
    const params = new URLSearchParams(value)
    params.sort()
    return params.toString()
  }
  return norm(a) === norm(b)
}

function normalizeOrder(visible: Record<string, boolean>, all: readonly string[] | null | undefined): string[] {
  const order = [...(all ?? []).filter((key) => key in visible)]
  for (const key of Object.keys(visible)) if (!order.includes(key)) order.push(key)
  return order
}

function columnLabel(key: string, labels: Record<string, string>): string {
  return labels[key] ?? key
}

type Labels = (typeof LABELS)[Locale]

/**
 * Action strings shared by the noscript forms and the enhanced mutate UI.
 * `delete` is the one deliberate divergence: noscript posts `confirm-delete`
 * (server confirm roundtrip carrying viewName), while the enhanced UI posts
 * `delete` after window.confirm. Labels stay single-sourced in LABELS above;
 * the enhanced apply button shows the view name, not labels.apply.
 */
const VIEW_ACTION_PAIRS = {
  apply: { native: 'apply', enhanced: 'apply' },
  rename: { native: 'rename', enhanced: 'rename' },
  update: { native: 'update', enhanced: 'update' },
  delete: { native: 'confirm-delete', enhanced: 'delete' },
  columns: { native: 'columns', enhanced: 'columns' },
  create: { native: 'create', enhanced: 'create' },
} as const satisfies Record<string, { native: string; enhanced: ListViewAction }>

function defaultToggle(isDefault: boolean, labels: Labels): { action: ListViewAction; label: string } {
  return isDefault
    ? { action: 'clear-default', label: labels.clearDefault }
    : { action: 'default', label: labels.makeDefault }
}

const COLUMN_MOVES = [
  { step: -1, direction: 'up', glyph: '↑', labelKey: 'moveUp' },
  { step: 1, direction: 'down', glyph: '↓', labelKey: 'moveDown' },
] as const

// One move-button rendering for both modes: noscript submits name=move/value=
// direction:key (the server applies the move), enhanced swaps order locally
// and mutates. Variant/class/aria composition is shared; only the transport
// props differ, matching each mode's original Button props verbatim.
function ColumnMoveButton({
  move,
  labels,
  columnLabelText,
  disabled,
  columnKey,
  onClick,
}: {
  move: (typeof COLUMN_MOVES)[number]
  labels: Labels
  columnLabelText: string
  disabled: boolean
  columnKey?: string
  onClick?: () => void
}) {
  const ariaLabel = `${labels[move.labelKey]}: ${columnLabelText}`
  if (columnKey !== undefined) {
    return (
      <Button variant="outline" className="min-h-11" type="submit" name="move" value={`${move.direction}:${columnKey}`} disabled={disabled} aria-label={ariaLabel}>{move.glyph}</Button>
    )
  }
  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      className="min-h-11"
      disabled={disabled}
      aria-label={ariaLabel}
      onClick={onClick}
    >
      {move.glyph}
    </Button>
  )
}

function NameField({
  label,
  name,
  id,
  defaultValue,
}: {
  label: string
  name: string
  id?: string
  defaultValue?: string
}) {
  const input = (
    <Input
      id={id}
      name={name}
      required
      maxLength={60}
      defaultValue={defaultValue}
      {...(id ? { type: 'text', className: 'min-h-11 w-full' } : {})}
    />
  )
  return id ? (
    <>
      <label htmlFor={id} className="text-sm font-medium">
        {label}
      </label>
      {input}
    </>
  ) : (
    <label>
      {label}
      {input}
    </label>
  )
}

export function ListViewSwitcher({
  workspaceId,
  listKey,
  csrf,
  initialViews,
  columnLabels,
  currentQuery,
  currentQ,
  canSave = true,
  locale = 'en',
  onApplied,
  onColumns,
}: ListViewSwitcherProps) {
  const labels = LABELS[locale]
  const hydrated = useHydrated()
  const [context, setContext] = useState<ListViewsContext | null>(initialViews)
  const state = context ? 'ok' : 'unavailable'
  // QUERY-21/START-06: mutation status layer over the server fn (JS enhancement
  // only; the <noscript> native forms below keep the no-JS path unchanged).
  const mutateListView = useServerFn(mutateWorkspaceListView)
  const mutation = useMutation({
    mutationFn: (input: MutateListViewInput) => mutateListView({ data: input }),
  })
  // Server-returned problem detail stays local (server fns return, not throw);
  // thrown failures surface from mutation status.
  const [resultError, setResultError] = useState<string | null>(null)
  const error = resultError ?? (mutation.isError ? labels.saveFailed : null)
  const busy = mutation.isPending
  const openedDefault = useRef(false)
  // Panels are closed by default and render only when opened (Tier 3):
  // closed controls stay out of the DOM, so they are neither visible nor
  // focusable. The noscript <details> below keeps the no-JS path.
  const [viewsOpen, setViewsOpen] = useState(false)
  const [columnsOpen, setColumnsOpen] = useState(false)
  const viewsTriggerRef = useRef<HTMLButtonElement>(null)
  const columnsTriggerRef = useRef<HTMLButtonElement>(null)

  useEffect(() => {
    setContext(initialViews)
  }, [initialViews])

  useEffect(() => {
    if (context) onColumns?.({ visible: context.visible, order: context.order })
  }, [context, onColumns])

  useEffect(() => {
    if (state !== 'ok' || !context || openedDefault.current) return
    const fallback = context.views.find((view) => view.id === context.defaultViewId)
    const marker = new URLSearchParams(window.location.search).get('_defaultView')
    if (fallback && csrf && marker === String(fallback.id) && sameQuery(currentQuery, fallback.query)) {
      openedDefault.current = true
      void mutate(VIEW_ACTION_PAIRS.apply.enhanced, fallback.id)
    }
  }, [state, context, currentQuery, currentQ, onApplied])

  if (!csrf || !context) return null

  async function mutate(action: Parameters<typeof mutateWorkspaceListView>[0]['data']['action'], viewId?: number, extra: { name?: string; shared?: boolean; visible?: Record<string, boolean>; order?: string[] } = {}) {
    if (!csrf) return
    mutation.reset()
    setResultError(null)
    try {
      const result = await mutation.mutateAsync({
        workspaceId, list: listKey, csrf, action, viewId, query: currentQuery, q: currentQ, ...extra,
      })
      if (result.status === 'ok') {
        setContext(result.context)
      } else if (result.status === 'applied' && result.applied) {
        const applied = result.applied
        setContext((previous) => {
          if (!previous) return previous
          const visible = { ...previous.visible }
          for (const [key, value] of Object.entries(applied.visible ?? {})) {
            if (Object.hasOwn(visible, key)) visible[key] = value
          }
          return { ...previous, visible, order: (applied.order ?? []).filter((key) => Object.hasOwn(visible, key)) }
        })
        onApplied(applied.query)
      } else if (result.status === 'error') {
        setResultError(result.problem?.detail ?? labels.saveFailed)
      } else {
        setResultError(labels.applyFailed)
      }
    } catch {
      // Thrown failures surface via mutation.isError as labels.saveFailed.
    }
  }

  function onSwitcherKeyDown(event: KeyboardEvent<HTMLDivElement>) {
    if (event.key !== 'Escape') return
    if (columnsOpen) {
      setColumnsOpen(false)
      columnsTriggerRef.current?.focus()
      return
    }
    if (viewsOpen) {
      setViewsOpen(false)
      viewsTriggerRef.current?.focus()
    }
  }

  function onCreate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    const name = String(form.get('view_name') ?? '').trim()
    if (!name) return
    void mutate(VIEW_ACTION_PAIRS.create.enhanced, undefined, { name, shared: form.get('view_shared') === '1' })
  }

  const noneApplied = currentQuery === '' && !(context?.views.some((view) => sameQuery(view.query, currentQuery)) ?? false)
  const pageSegments: Record<string, string> = {
    clients: 'clients', files: 'files', members: 'settings/members', transactions: 'transactions',
  }
  const pagePath = `/workspaces/${workspaceId}/${pageSegments[listKey]}`
  const actionPath = `/workspaces/${workspaceId}/lists/${listKey}/views`
  const returnParams = new URLSearchParams(currentQuery)
  if (currentQ) returnParams.set('q', currentQ)
  // Hidden common fields are noscript-only: the enhanced UI sends
  // csrf/query/q in the mutate payload, so it renders no hidden inputs.
  const commonFields: readonly (readonly [string, string])[] = [
    ['csrf', csrf],
    ['locale', locale],
    ['query', currentQuery],
    ['q', currentQ ?? ''],
    ['returnQuery', returnParams.toString()],
  ]
  const common = (
    <>
      {commonFields.map(([name, value]) => (
        <input key={name} type="hidden" name={name} value={value} />
      ))}
    </>
  )
  const nativeVisible = context?.visible ?? {}
  const nativeOrder = normalizeOrder(nativeVisible, context?.order)

  return (
    <>
    <noscript>
      <style>{'.saved-views-enhanced{display:none}'}</style>
      <details className="rounded-lg border p-3">
        <summary className={buttonVariants({ variant: 'outline', size: 'touch' })}>{labels.title}</summary>
        <p>{labels.intro}</p>
        <p><a className="underline underline-offset-4" href={`${pagePath}?all=1`}>{labels.all}</a></p>
        {context?.views.map((view) => {
          const toggle = defaultToggle(view.default, labels)
          return (
          <section key={view.id} className="my-3 border-t pt-3">
            <h3 className="font-semibold">{view.name}{view.default ? ` · ${labels.default}` : ''}</h3>
            <form method="post" action={actionPath}>
              {common}<input type="hidden" name="action" value={VIEW_ACTION_PAIRS.apply.native} /><input type="hidden" name="viewId" value={view.id} />
              <Button variant="outline" className="min-h-11" type="submit">{labels.apply}</Button>
            </form>
            <form method="post" action={actionPath}>
              {common}<input type="hidden" name="action" value={toggle.action} /><input type="hidden" name="viewId" value={view.id} />
              <Button variant="outline" className="min-h-11" type="submit">{toggle.label}</Button>
            </form>
            {view.editable ? (
              <>
                <form method="post" action={actionPath}>
                  {common}<input type="hidden" name="action" value={VIEW_ACTION_PAIRS.rename.native} /><input type="hidden" name="viewId" value={view.id} />
                  <NameField label={labels.name} name="name" defaultValue={view.name} />
                  <Button variant="outline" className="min-h-11" type="submit">{labels.rename}</Button>
                </form>
                {canSave ? <form method="post" action={actionPath}>
                  {common}<input type="hidden" name="action" value={VIEW_ACTION_PAIRS.update.native} /><input type="hidden" name="viewId" value={view.id} />
                  <Button variant="outline" className="min-h-11" type="submit">{labels.updateView}</Button>
                </form> : null}
              </>
            ) : null}
            {view.deletable ? <form method="post" action={actionPath}>
              {common}<input type="hidden" name="action" value={VIEW_ACTION_PAIRS.delete.native} /><input type="hidden" name="viewId" value={view.id} />
              <input type="hidden" name="viewName" value={view.name} />
              <Button variant="destructive" className="min-h-11" type="submit">{labels.deleteView}</Button>
            </form> : null}
          </section>
          )
        })}
        <form method="post" action={actionPath} className="my-3 border-t pt-3">
          {common}<input type="hidden" name="action" value={VIEW_ACTION_PAIRS.columns.native} />
          <fieldset><legend>{labels.columns}</legend>
            {nativeOrder.map((key, index) => (
              <div key={key} className="flex flex-wrap items-center gap-2">
                <input type="hidden" name="column" value={key} />
                <label className="flex min-h-11 items-center gap-2">
                  <Checkbox name="visible" value={key} defaultChecked={nativeVisible[key]} />{columnLabel(key, columnLabels)}
                </label>
                {COLUMN_MOVES.map((move) => (
                  <ColumnMoveButton
                    key={move.direction}
                    move={move}
                    labels={labels}
                    columnLabelText={columnLabel(key, columnLabels)}
                    columnKey={key}
                    disabled={move.step < 0 ? index === 0 : index === nativeOrder.length - 1}
                  />
                ))}
              </div>
            ))}
          </fieldset>
          <Button variant="outline" className="min-h-11" type="submit">{labels.columns}</Button>
        </form>
        {canSave ? <form method="post" action={actionPath} className="my-3 border-t pt-3">
          {common}<input type="hidden" name="action" value={VIEW_ACTION_PAIRS.create.native} />
          <NameField label={labels.name} name="name" />
          {context?.canShare ? <label><Checkbox name="shared" value="1" />{labels.sharedLabel}</label> : null}
          <Button className="min-h-11" type="submit">{labels.saveView}</Button>
        </form> : null}
      </details>
    </noscript>
    <div className="relative inline-block saved-views-enhanced" onKeyDown={onSwitcherKeyDown}>
      <button ref={viewsTriggerRef} type="button" disabled={!hydrated} className={buttonVariants({ variant: 'outline', size: 'touch', className: 'h-auto max-w-full text-left' })} aria-label={labels.title} aria-expanded={viewsOpen} aria-controls="list-view-panel" onClick={() => setViewsOpen((open) => !open)}>
        {labels.title}
        {context?.views.some((view) => sameQuery(view.query, currentQuery)) ? (
          <Badge className="min-w-0 whitespace-normal [overflow-wrap:anywhere]">
            {context.views.find((view) => sameQuery(view.query, currentQuery))?.name}
          </Badge>
        ) : null}
      </button>
      {viewsOpen ? (
      <div id="list-view-panel" className="fixed inset-x-4 z-20 max-h-[75vh] overflow-y-auto rounded-lg border bg-background p-3 shadow-lg sm:absolute sm:inset-x-auto sm:right-0 sm:w-80 sm:max-w-[90vw]">
        <p className="text-sm">{labels.intro}</p>
        {error ? (
          <p role="alert" className="mt-2 text-sm text-destructive">
            {error}
          </p>
        ) : null}
        {context ? (
          <>
            {context.visible ? (
              <div className="mt-3 border-b pb-3">
                <button ref={columnsTriggerRef} type="button" className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-full' })} aria-expanded={columnsOpen} aria-controls="list-view-columns" onClick={() => setColumnsOpen((open) => !open)}>{labels.columns}</button>
                {columnsOpen ? (() => {
                  const visible = context.visible ?? {}
                  const order = normalizeOrder(visible, context.order)
                  return (
                    <ul id="list-view-columns" className="mt-2 flex flex-col gap-2">
                      {order.map((key, index) => (
                        <li key={key} className="flex items-center gap-2">
                          <label className="flex min-h-11 flex-1 items-center gap-2">
                            <Checkbox
                              checked={visible[key]}
                              disabled={busy}
                              onChange={(event) => void mutate(VIEW_ACTION_PAIRS.columns.enhanced, undefined, {
                                visible: { [key]: event.target.checked },
                                order: context.order ?? [],
                              })}
                            />
                            {columnLabel(key, columnLabels)}
                          </label>
                          {COLUMN_MOVES.map((move) => (
                            <ColumnMoveButton
                              key={move.direction}
                              move={move}
                              labels={labels}
                              columnLabelText={columnLabel(key, columnLabels)}
                              disabled={busy || index + move.step < 0 || index + move.step >= order.length}
                              onClick={() => {
                                const next = [...order]
                                ;[next[index], next[index + move.step]] = [next[index + move.step], next[index]]
                                void mutate(VIEW_ACTION_PAIRS.columns.enhanced, undefined, { visible: {}, order: next })
                              }}
                            />
                          ))}
                        </li>
                      ))}
                    </ul>
                  )
                })() : null}
              </div>
            ) : null}
            <ul className="mt-3 flex flex-col gap-2">
              <li>
                <Button
                  type="button"
                  variant="ghost"
                  className={cn('min-h-11 w-full justify-start', noneApplied && 'bg-muted font-bold')}
                  onClick={() => onApplied('')}
                >
                  {labels.all}
                  {noneApplied ? <Badge variant="secondary">{labels.applied}</Badge> : null}
                </Button>
              </li>
              {context.views.map((view) => {
                const applied = sameQuery(view.query, currentQuery)
                const toggle = defaultToggle(view.default, labels)
                return (
                  <li key={view.id} className="flex flex-col gap-1">
                    <div className="flex flex-wrap items-center gap-1">
                      <Button
                        type="button"
                        variant="ghost"
                        className={cn('h-auto min-h-11 min-w-0 flex-1 flex-wrap justify-start text-left pointer-coarse:h-auto', applied && 'bg-muted font-bold')}
                        disabled={busy}
                        onClick={() => void mutate(VIEW_ACTION_PAIRS.apply.enhanced, view.id)}
                      >
                        <span className="min-w-0 [overflow-wrap:anywhere]">{view.name}</span>
                        {applied ? <Badge>{labels.applied}</Badge> : null}
                        {view.default ? <Badge variant="outline">{labels.default}</Badge> : null}
                        {view.shared ? <Badge variant="outline">{labels.shared}</Badge> : null}
                      </Button>
                        <details className="w-full">
                          <summary className={buttonVariants({ variant: 'outline', size: 'sm', className: 'min-h-11' })} aria-label={`${labels.manage}: ${view.name}`}>
                            {labels.manage}
                          </summary>
                          <div className="mt-2 flex w-full flex-col gap-3 rounded-lg border bg-background p-3">
                            <Button
                              type="button"
                              variant="outline"
                              className="min-h-11"
                              disabled={busy}
                              onClick={() => void mutate(toggle.action, view.id)}
                            >
                              {toggle.label}
                            </Button>
                            {view.editable ? (
                              <form
                                className="flex flex-col gap-2"
                                onSubmit={(event) => {
                                  event.preventDefault()
                                  const name = String(new FormData(event.currentTarget).get('view_rename') ?? '').trim()
                                  if (name) void mutate(VIEW_ACTION_PAIRS.rename.enhanced, view.id, { name })
                                }}
                              >
                                <NameField
                                  label={labels.name}
                                  id={`list-view-rename-${view.id}`}
                                  name="view_rename"
                                  defaultValue={view.name}
                                />
                                <Button type="submit" variant="outline" className="min-h-11" disabled={busy}>
                                  {labels.rename}
                                </Button>
                              </form>
                            ) : null}
                            {view.editable && canSave ? (
                              <Button
                                type="button"
                                variant="outline"
                                className="min-h-11"
                                disabled={busy}
                                onClick={() => void mutate(VIEW_ACTION_PAIRS.update.enhanced, view.id)}
                              >
                                {labels.updateView}
                              </Button>
                            ) : null}
                            {view.deletable ? (
                              <Button
                                type="button"
                                variant="destructive"
                                className="min-h-11"
                                disabled={busy}
                                onClick={() => {
                                  if (window.confirm(labels.deleteConfirm)) void mutate(VIEW_ACTION_PAIRS.delete.enhanced, view.id)
                                }}
                              >
                                {labels.deleteView}
                              </Button>
                            ) : null}
                          </div>
                        </details>
                    </div>
                  </li>
                )
              })}
            </ul>
            {canSave ? (
              <form onSubmit={onCreate} className="mt-4 flex flex-col gap-2 border-t pt-3">
                <NameField label={labels.name} id="list-view-new-name" name="view_name" />
                <label className="flex min-h-11 items-center gap-2 text-sm">
                  <Checkbox name="view_shared" value="1" disabled={!context.canShare} />
                  {labels.sharedLabel}
                </label>
                <Button type="submit" className="min-h-11" disabled={busy}>
                  {labels.saveView}
                </Button>
              </form>
            ) : null}
          </>
        ) : null}
      </div>
      ) : null}
    </div>
    </>
  )
}
