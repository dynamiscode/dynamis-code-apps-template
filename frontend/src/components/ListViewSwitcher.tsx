import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from 'react'
import { useMutation } from '@tanstack/react-query'
import { useHydrated } from '@tanstack/react-router'
import { useServerFn } from '@tanstack/react-start'
import { mutateWorkspaceListView, savedFilterQuery, type ListViewAction, type MutateListViewInput } from '../server/list-views'
import type { ListViewsContext } from '../server/private-ui-types'
import { Button, buttonVariants } from './ui/button'
import { Input } from './ui/input'
import { Badge } from './ui/badge'
import { Checkbox } from './ui/checkbox'
import { SegmentedControl, SegmentedControlItem } from './ui/segmented-control'
import { Menu } from './ui/menu'
import { AlertDialog } from './ui/alert-dialog'
import { cn } from '../lib/utils'
import { createLabels, type Locale } from '../lib/locale'

const LABELS = createLabels({
    title: 'Saved filters',
    intro: 'Apply saved filters, or save the current filters.',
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
    saveView: 'Save filter',
    updateView: 'Update saved filter',
    deleteView: 'Delete saved filter',
    applyFailed: 'Those saved filters could not be applied.',
    saveFailed: 'Those filters could not be saved.',
    loading: 'Loading saved filters…',
    unavailable: 'Saved filters are not available here.',
    deleteConfirm: 'Delete these saved filters?',
    cancel: 'Cancel',
    close: 'Close',
    columns: 'Columns',
    moveUp: 'Move up',
    moveDown: 'Move down',
  }, {
    title: 'Filtros guardados',
    intro: 'Aplica filtros guardados o guarda los filtros actuales.',
    all: 'Todos',
    applied: 'Aplicados',
    apply: 'Aplicar',
    default: 'Predeterminado',
    shared: 'Compartido',
    manage: 'Administrar',
    makeDefault: 'Hacer predeterminado',
    clearDefault: 'Quitar predeterminado',
    rename: 'Renombrar',
    name: 'Nombre',
    sharedLabel: 'Compartir con el espacio de trabajo',
    saveView: 'Guardar filtro',
    updateView: 'Actualizar filtro guardado',
    deleteView: 'Eliminar filtro guardado',
    applyFailed: 'No se pudieron aplicar esos filtros guardados.',
    saveFailed: 'No se pudieron guardar esos filtros.',
    loading: 'Cargando filtros guardados…',
    unavailable: 'Los filtros guardados no están disponibles aquí.',
    deleteConfirm: '¿Eliminar estos filtros guardados?',
    cancel: 'Cancelar',
    close: 'Cerrar',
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
  /** Navigate to the selected filters with current sorting and search. */
  onApplied: (query: string) => void
  onColumns?: (columns: Pick<ListViewsContext, 'visible' | 'order'>) => void
}

function sameQuery(a: string, b: string): boolean {
  const norm = (value: string) => {
    const params = new URLSearchParams(savedFilterQuery(value))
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


/** SegmentedControl value for the "All" (no saved view) option; view ids are numbers as strings. */
const ALL_VIEWS_VALUE = '__all__'

function defaultToggle(isDefault: boolean, labels: Labels): { action: ListViewAction; label: string } {
  return isDefault
    ? { action: 'clear-default', label: labels.clearDefault }
    : { action: 'default', label: labels.makeDefault }
}

const COLUMN_MOVES = [
  { step: -1, direction: 'up', glyph: '↑', labelKey: 'moveUp' },
  { step: 1, direction: 'down', glyph: '↓', labelKey: 'moveDown' },
] as const

function ColumnMoveButton({
  move,
  labels,
  columnLabelText,
  disabled,
  onClick,
}: {
  move: (typeof COLUMN_MOVES)[number]
  labels: Labels
  columnLabelText: string
  disabled: boolean
  onClick?: () => void
}) {
  const ariaLabel = `${labels[move.labelKey]}: ${columnLabelText}`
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
  id: string
  defaultValue?: string
}) {
  return (
    <>
      <label htmlFor={id} className="text-sm font-medium">
        {label}
      </label>
      <Input
        id={id}
        name={name}
        type="text"
        className="min-h-11 w-full"
        required
        maxLength={60}
        defaultValue={defaultValue}
      />
    </>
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
  // QUERY-21/START-06: mutation status layer over the server fn.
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
  // focusable.
  const [viewsOpen, setViewsOpen] = useState(false)
  const [columnsOpen, setColumnsOpen] = useState(false)
  const [deleteViewId, setDeleteViewId] = useState<number | null>(null)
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
      void mutate('apply', fallback.id)
    }
  }, [state, context, currentQuery, currentQ, onApplied])

  if (!csrf || !context) return null

  async function mutate(action: Parameters<typeof mutateWorkspaceListView>[0]['data']['action'], viewId?: number, extra: { name?: string; shared?: boolean; visible?: Record<string, boolean>; order?: string[] } = {}) {
    if (!csrf) return
    mutation.reset()
    setResultError(null)
    try {
      const result = await mutation.mutateAsync({
        workspaceId, list: listKey, csrf, action, viewId, query: savedFilterQuery(currentQuery), q: currentQ, ...extra,
      })
      if (result.status === 'ok') {
        setContext(result.context)
      } else if (result.status === 'applied' && result.applied) {
        applyFilters(result.applied.query)
      } else if (result.status === 'error') {
        setResultError(result.problem?.detail ?? labels.saveFailed)
      } else {
        setResultError(labels.applyFailed)
      }
    } catch {
      // Thrown failures surface via mutation.isError as labels.saveFailed.
    }
  }

  function applyFilters(query: string) {
    const params = new URLSearchParams(savedFilterQuery(query))
    const current = new URLSearchParams(currentQuery)
    for (const key of ['sort', 'order']) {
      for (const value of current.getAll(key)) params.append(key, value)
    }
    if (currentQ) params.set('q', currentQ)
    if (!query) params.set('all', '1')
    onApplied(params.toString())
  }

  function onSwitcherKeyDown(event: KeyboardEvent<HTMLDivElement>) {
    if (event.key !== 'Escape') return
    // Layered dismissal: Escape inside the manage menu or delete dialog
    // closes only that layer (their own handlers); the panel stays open.
    if (deleteViewId != null || (event.target instanceof HTMLElement && event.target.closest('[data-slot="menu-content"], [role="alertdialog"]'))) return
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
    void mutate('create', undefined, { name, shared: form.get('view_shared') === '1' })
  }

  const noneApplied = savedFilterQuery(currentQuery) === '' && !(context?.views.some((view) => sameQuery(view.query, currentQuery)) ?? false)
  const appliedViewId = context?.views.find((view) => sameQuery(view.query, currentQuery))?.id
  return (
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
      <div id="list-view-panel" className="fixed inset-x-4 top-4 z-40 max-h-(--max-height-list-panel) overflow-y-auto rounded-lg border bg-background p-3 shadow-pop sm:absolute sm:inset-x-auto sm:top-auto sm:right-0 sm:z-20 sm:w-80 sm:max-w-(--max-width-list-panel)">
        <button type="button" className={buttonVariants({ variant: 'outline', className: 'mb-2 min-h-11 sm:hidden' })} onClick={() => { setViewsOpen(false); viewsTriggerRef.current?.focus() }}>{labels.close}</button>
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
                              onChange={(event) => void mutate('columns', undefined, {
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
                                void mutate('columns', undefined, { visible: {}, order: next })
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
            <SegmentedControl
              aria-label={labels.title}
              orientation="vertical"
              className="mt-3 w-full"
              disabled={busy}
              value={appliedViewId != null ? String(appliedViewId) : noneApplied ? ALL_VIEWS_VALUE : null}
              onValueChange={(next) => {
                if (!next) return
                if (next === ALL_VIEWS_VALUE) {
                  applyFilters('')
                  return
                }
                const view = context.views.find((candidate) => String(candidate.id) === next)
                if (view) void mutate('apply', view.id)
              }}
            >
              <SegmentedControlItem value={ALL_VIEWS_VALUE} className="min-h-11 w-full justify-start" onClick={() => { if (noneApplied) applyFilters('') }}>
                {labels.all}
                {noneApplied ? <Badge variant="secondary">{labels.applied}</Badge> : null}
              </SegmentedControlItem>
              {context.views.map((view) => {
                const applied = sameQuery(view.query, currentQuery)
                const toggle = defaultToggle(view.default, labels)
                return (
                  <div key={view.id} className="flex flex-wrap items-center gap-1">
                      <SegmentedControlItem
                        value={String(view.id)}
                        className="h-auto min-h-11 min-w-0 flex-1 flex-wrap justify-start text-left pointer-coarse:h-auto"
                        onClick={() => { if (view.id === appliedViewId) void mutate('apply', view.id) }}
                      >
                        <span className="min-w-0 [overflow-wrap:anywhere]">{view.name}</span>
                        {applied ? <Badge>{labels.applied}</Badge> : null}
                        {view.default ? <Badge variant="outline">{labels.default}</Badge> : null}
                        {view.shared ? <Badge variant="outline">{labels.shared}</Badge> : null}
                      </SegmentedControlItem>
                        <div className="w-full" data-verify="view-manage-menu">
                          <Menu
                            trigger={labels.manage}
                            triggerLabel={`${labels.manage}: ${view.name}`}
                            triggerClassName={buttonVariants({ variant: 'outline', size: 'sm', className: 'min-h-11' })}
                            align="end"
                            contentClassName="w-72 max-w-(--max-width-viewport-inset) p-2"
                            items={[
                              {
                                value: `default-${view.id}`,
                                label: toggle.label,
                                disabled: busy,
                                onSelect: () => void mutate(toggle.action, view.id),
                              },
                              ...(view.editable
                                ? [{
                                    value: `rename-${view.id}`,
                                    label: labels.rename,
                                    disabled: busy,
                                    closeOnSelect: false,
                                    // Menu items own keyboard focus; move it into the
                                    // rename form (children below) which is not an item.
                                    onSelect: () => document.getElementById(`list-view-rename-${view.id}`)?.focus(),
                                  }]
                                : []),
                              ...(view.editable && canSave
                                ? [{
                                    value: `update-${view.id}`,
                                    label: labels.updateView,
                                    disabled: busy,
                                    onSelect: () => void mutate('update', view.id),
                                  }]
                                : []),
                              ...(view.deletable
                                ? [{
                                    value: `delete-${view.id}`,
                                    label: labels.deleteView,
                                    disabled: busy,
                                    destructive: true,
                                    onSelect: () => setDeleteViewId(view.id),
                                  }]
                                : []),
                            ]}
                          >
                            {view.editable ? (
                              <form
                                className="mt-2 flex flex-col gap-2 border-t px-1 pt-3"
                                onSubmit={(event) => {
                                  event.preventDefault()
                                  const name = String(new FormData(event.currentTarget).get('view_rename') ?? '').trim()
                                  if (name) void mutate('rename', view.id, { name })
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
                          </Menu>
                        </div>
                  </div>
                )
              })}
            </SegmentedControl>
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
      <AlertDialog
        open={deleteViewId != null}
        title={labels.deleteView}
        description={labels.deleteConfirm}
        confirmLabel={labels.deleteView}
        cancelLabel={labels.cancel}
        confirmVariant="destructive"
        onConfirm={() => (deleteViewId != null ? mutate('delete', deleteViewId) : undefined)}
        onOpenChange={(open) => {
          if (!open) setDeleteViewId(null)
        }}
      />
    </div>
  )
}
