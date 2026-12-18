import { Checkbox } from './ui/checkbox'
import { badgeVariants } from './ui/badge'
import { Input as ShadcnInput } from './ui/input'
import { buttonVariants } from './ui/button'
import { Menu } from './ui/menu'
import { AlertDialog } from './ui/alert-dialog'
import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from 'react'
import { mutateWorkspaceListView, savedFilterQuery } from '../server/list-views'
import type { ListViewsContext } from '../server/private-ui-types'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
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
  },
  es: {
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
  },
}

export type ListViewSwitcherProps = {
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
  const [context, setContext] = useState<ListViewsContext | null>(initialViews)
  const state = context ? 'ok' : 'unavailable'
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const openedDefault = useRef(false)
  // Panels are closed by default and render only when opened (SDK-105:
  // was native disclosures): closed controls stay out of the DOM.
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
    setBusy(true)
    setError(null)
    try {
      const result = await mutateWorkspaceListView({
        data: { workspaceId, list: listKey, csrf, action, viewId, query: savedFilterQuery(currentQuery), q: currentQ, ...extra },
      })
      if (result.status === 'ok') {
        setContext(result.context)
      } else if (result.status === 'applied' && result.applied) {
        applyFilters(result.applied.query)
      } else if (result.status === 'error') {
        setError(result.problem?.detail ?? labels.saveFailed)
      } else {
        setError(labels.applyFailed)
      }
    } catch {
      setError(labels.saveFailed)
    } finally {
      setBusy(false)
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
  return (
    <div className="relative inline-block saved-views-enhanced" onKeyDown={onSwitcherKeyDown}>
      <button ref={viewsTriggerRef} type="button" className={buttonVariants({ variant: 'outline', className: 'h-auto min-h-11 max-w-full text-left pointer-coarse:h-auto' })} aria-label={labels.title} aria-expanded={viewsOpen} aria-controls="list-view-panel" onClick={() => setViewsOpen((open) => !open)}>
        {labels.title}
        {context?.views.some((view) => sameQuery(view.query, currentQuery)) ? (
          <span className={badgeVariants({ variant: 'default', className: 'min-w-0 whitespace-normal [overflow-wrap:anywhere]' })}>
            {context.views.find((view) => sameQuery(view.query, currentQuery))?.name}
          </span>
        ) : null}
      </button>
      {viewsOpen ? (
      <div id="list-view-panel" className="fixed inset-x-4 top-4 z-40 max-h-[75vh] overflow-y-auto rounded-sm border border-border bg-background p-3 shadow-lg sm:absolute sm:inset-x-auto sm:top-auto sm:right-0 sm:z-10 sm:w-80 sm:max-w-[90vw]">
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
              <div className="mt-3 border-b border-border pb-3">
                <button ref={columnsTriggerRef} type="button" className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-full' })} aria-expanded={columnsOpen} aria-controls="list-view-columns" onClick={() => setColumnsOpen((open) => !open)}>{labels.columns}</button>
                {columnsOpen ? (() => {
                  const visible = context.visible ?? {}
                  const order = [...(context.order ?? []).filter((key) => key in visible)]
                  for (const key of Object.keys(visible)) if (!order.includes(key)) order.push(key)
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
                            {columnLabels[key] ?? key}
                          </label>
                          {[-1, 1].map((step) => (
                            <button
                              key={step}
                              type="button"
                              className={buttonVariants({ variant: 'outline', size: 'sm', className: 'min-h-11' })}
                              disabled={busy || index + step < 0 || index + step >= order.length}
                              aria-label={`${step < 0 ? labels.moveUp : labels.moveDown}: ${columnLabels[key] ?? key}`}
                              onClick={() => {
                                const next = [...order]
                                ;[next[index], next[index + step]] = [next[index + step], next[index]]
                                void mutate('columns', undefined, { visible: {}, order: next })
                              }}
                            >
                              {step < 0 ? '↑' : '↓'}
                            </button>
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
                <button
                  type="button"
                  className={buttonVariants({ variant: 'ghost', className: `min-h-11 w-full justify-start ${noneApplied ? 'bg-muted font-bold' : ''}` })}
                  onClick={() => applyFilters('')}
                >
                  {labels.all}
                  {noneApplied ? <span className={badgeVariants({ variant: 'secondary' })}>{labels.applied}</span> : null}
                </button>
              </li>
              {context.views.map((view) => {
                const applied = sameQuery(view.query, currentQuery)
                return (
                  <li key={view.id} className="flex flex-col gap-1">
                    <div className="flex flex-wrap items-center gap-1">
                      <button
                        type="button"
                        className={buttonVariants({ variant: 'ghost', className: `h-auto min-h-11 min-w-0 flex-1 flex-wrap justify-start text-left pointer-coarse:h-auto ${applied ? 'bg-muted font-bold' : ''}` })}
                        disabled={busy}
                        onClick={() => void mutate('apply', view.id)}
                      >
                        <span className="min-w-0 [overflow-wrap:anywhere]">{view.name}</span>
                        {applied ? <span className={badgeVariants({ variant: 'default' })}>{labels.applied}</span> : null}
                        {view.default ? <span className={badgeVariants({ variant: 'outline' })}>{labels.default}</span> : null}
                        {view.shared ? <span className={badgeVariants({ variant: 'outline' })}>{labels.shared}</span> : null}
                      </button>
                        <div className="w-full">
                          <Menu
                            trigger={labels.manage}
                            triggerLabel={`${labels.manage}: ${view.name}`}
                            triggerClassName={buttonVariants({ variant: 'outline', size: 'sm', className: 'min-h-11' })}
                            align="end"
                            contentClassName="w-72 max-w-[calc(100vw-1.5rem)] p-2"
                            items={[
                              {
                                value: `default-${view.id}`,
                                label: view.default ? labels.clearDefault : labels.makeDefault,
                                disabled: busy,
                                onSelect: () => void mutate(view.default ? 'clear-default' : 'default', view.id),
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
                                className="mt-2 flex flex-col gap-2 border-t border-border px-1 pt-3"
                                onSubmit={(event) => {
                                  event.preventDefault()
                                  const name = String(new FormData(event.currentTarget).get('view_rename') ?? '').trim()
                                  if (name) void mutate('rename', view.id, { name })
                                }}
                              >
                                <label htmlFor={`list-view-rename-${view.id}`} className="text-sm font-medium">
                                  {labels.name}
                                </label>
                                <ShadcnInput
                                  id={`list-view-rename-${view.id}`}
                                  name="view_rename"
                                  type="text"
                                  required
                                  maxLength={60}
                                  defaultValue={view.name}
                                  className="min-h-11 w-full"
                                />
                                <button type="submit" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} disabled={busy}>
                                  {labels.rename}
                                </button>
                              </form>
                            ) : null}
                          </Menu>
                        </div>
                    </div>
                  </li>
                )
              })}
            </ul>
            {canSave ? (
              <form onSubmit={onCreate} className="mt-4 flex flex-col gap-2 border-t border-border pt-3">
                <label htmlFor="list-view-new-name" className="text-sm font-medium">
                  {labels.name}
                </label>
                <ShadcnInput
                  id="list-view-new-name"
                  name="view_name"
                  type="text"
                  required
                  maxLength={60}
                  className="min-h-11 w-full"
                />
                <label className="flex min-h-11 items-center gap-2 text-sm">
                  <Checkbox name="view_shared" value="1" disabled={!context.canShare} />
                  {labels.sharedLabel}
                </label>
                <button type="submit" className={buttonVariants({ variant: 'default', className: 'min-h-11' })} disabled={busy}>
                  {labels.saveView}
                </button>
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
