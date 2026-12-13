import { Checkbox } from './ui/checkbox'
import { badgeVariants } from './ui/badge'
import { Input as ShadcnInput } from './ui/input'
import { buttonVariants } from './ui/button'
import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from 'react'
import { mutateWorkspaceListView } from '../server/list-views'
import type { ListViewsContext } from '../server/private-ui-types'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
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
  },
  es: {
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
        data: { workspaceId, list: listKey, csrf, action, viewId, query: currentQuery, q: currentQ, ...extra },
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

  function onSwitcherKeyDown(event: KeyboardEvent<HTMLDetailsElement>) {
    if (event.key !== 'Escape' || !(event.target instanceof Element)) return
    const panel = event.target.closest('details[open]')
    if (!(panel instanceof HTMLDetailsElement) || !event.currentTarget.contains(panel)) return
    event.preventDefault()
    event.stopPropagation()
    panel.open = false
    panel.querySelector('summary')?.focus()
  }

  function onCreate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    const name = String(form.get('view_name') ?? '').trim()
    if (!name) return
    void mutate('create', undefined, { name, shared: form.get('view_shared') === '1' })
  }

  const noneApplied = currentQuery === '' && !(context?.views.some((view) => sameQuery(view.query, currentQuery)) ?? false)
  const pageSegments: Record<string, string> = {
    clients: 'clients', files: 'files', members: 'settings/members', transactions: 'transactions',
  }
  const pagePath = `/workspaces/${workspaceId}/${pageSegments[listKey]}`
  const actionPath = `/workspaces/${workspaceId}/lists/${listKey}/views`
  const returnParams = new URLSearchParams(currentQuery)
  if (currentQ) returnParams.set('q', currentQ)
  const common = (
    <>
      <input type="hidden" name="csrf" value={csrf} />
      <input type="hidden" name="locale" value={locale} />
      <input type="hidden" name="query" value={currentQuery} />
      <input type="hidden" name="q" value={currentQ ?? ''} />
      <input type="hidden" name="returnQuery" value={returnParams.toString()} />
    </>
  )
  const nativeVisible = context?.visible ?? {}
  const nativeOrder = [...(context?.order ?? []).filter((key) => key in nativeVisible)]
  for (const key of Object.keys(nativeVisible)) if (!nativeOrder.includes(key)) nativeOrder.push(key)

  return (
    <>
    <noscript>
      <style>{'.saved-views-enhanced{display:none}'}</style>
      <details className="rounded-sm border border-border p-3">
        <summary className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}>{labels.title}</summary>
        <p>{labels.intro}</p>
        <p><a className="underline underline-offset-4" href={`${pagePath}?all=1`}>{labels.all}</a></p>
        {context?.views.map((view) => (
          <section key={view.id} className="my-3 border-t border-border pt-3">
            <h3 className="font-semibold">{view.name}{view.default ? ` · ${labels.default}` : ''}</h3>
            <form method="post" action={actionPath}>
              {common}<input type="hidden" name="action" value="apply" /><input type="hidden" name="viewId" value={view.id} />
              <button className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} type="submit">{labels.apply}</button>
            </form>
            <form method="post" action={actionPath}>
              {common}<input type="hidden" name="action" value={view.default ? 'clear-default' : 'default'} /><input type="hidden" name="viewId" value={view.id} />
              <button className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} type="submit">{view.default ? labels.clearDefault : labels.makeDefault}</button>
            </form>
            {view.editable ? (
              <>
                <form method="post" action={actionPath}>
                  {common}<input type="hidden" name="action" value="rename" /><input type="hidden" name="viewId" value={view.id} />
                  <label>{labels.name}<ShadcnInput  name="name" defaultValue={view.name} required maxLength={60} /></label>
                  <button className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} type="submit">{labels.rename}</button>
                </form>
                {canSave ? <form method="post" action={actionPath}>
                  {common}<input type="hidden" name="action" value="update" /><input type="hidden" name="viewId" value={view.id} />
                  <button className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} type="submit">{labels.updateView}</button>
                </form> : null}
              </>
            ) : null}
            {view.deletable ? <form method="post" action={actionPath}>
              {common}<input type="hidden" name="action" value="confirm-delete" /><input type="hidden" name="viewId" value={view.id} />
              <input type="hidden" name="viewName" value={view.name} />
              <button className={buttonVariants({ variant: 'outline', className: 'min-h-11 border-destructive text-destructive' })} type="submit">{labels.deleteView}</button>
            </form> : null}
          </section>
        ))}
        <form method="post" action={actionPath} className="my-3 border-t border-border pt-3">
          {common}<input type="hidden" name="action" value="columns" />
          <fieldset><legend>{labels.columns}</legend>
            {nativeOrder.map((key, index) => (
              <div key={key} className="flex flex-wrap items-center gap-2">
                <input type="hidden" name="column" value={key} />
                <label className="flex min-h-11 items-center gap-2">
                  <Checkbox name="visible" value={key} defaultChecked={nativeVisible[key]} />{columnLabels[key] ?? key}
                </label>
                <button className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} type="submit" name="move" value={`up:${key}`} disabled={index === 0} aria-label={`${labels.moveUp}: ${columnLabels[key] ?? key}`}>↑</button>
                <button className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} type="submit" name="move" value={`down:${key}`} disabled={index === nativeOrder.length - 1} aria-label={`${labels.moveDown}: ${columnLabels[key] ?? key}`}>↓</button>
              </div>
            ))}
          </fieldset>
          <button className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} type="submit">{labels.columns}</button>
        </form>
        {canSave ? <form method="post" action={actionPath} className="my-3 border-t border-border pt-3">
          {common}<input type="hidden" name="action" value="create" />
          <label>{labels.name}<ShadcnInput  name="name" required maxLength={60} /></label>
          {context?.canShare ? <label><Checkbox name="shared" value="1" />{labels.sharedLabel}</label> : null}
          <button className={buttonVariants({ variant: 'default', className: 'min-h-11' })} type="submit">{labels.saveView}</button>
        </form> : null}
      </details>
    </noscript>
    <details className="relative inline-block saved-views-enhanced" onKeyDown={onSwitcherKeyDown}>
      <summary className={buttonVariants({ variant: 'outline', className: 'h-auto min-h-11 max-w-full text-left pointer-coarse:h-auto' })} aria-label={labels.title}>
        {labels.title}
        {context?.views.some((view) => sameQuery(view.query, currentQuery)) ? (
          <span className={badgeVariants({ variant: 'default', className: 'min-w-0 whitespace-normal [overflow-wrap:anywhere]' })}>
            {context.views.find((view) => sameQuery(view.query, currentQuery))?.name}
          </span>
        ) : null}
      </summary>
      <div className="fixed inset-x-4 z-10 max-h-[75vh] overflow-y-auto rounded-sm border border-border bg-background p-3 shadow-lg sm:absolute sm:inset-x-auto sm:right-0 sm:w-80 sm:max-w-[90vw]">
        <p className="text-sm">{labels.intro}</p>
        {error ? (
          <p role="alert" className="mt-2 text-sm text-destructive">
            {error}
          </p>
        ) : null}
        {context ? (
          <>
            {context.visible ? (
              <details className="mt-3 border-b border-border pb-3">
                <summary className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-full' })}>{labels.columns}</summary>
                {(() => {
                  const visible = context.visible ?? {}
                  const order = [...(context.order ?? []).filter((key) => key in visible)]
                  for (const key of Object.keys(visible)) if (!order.includes(key)) order.push(key)
                  return (
                    <ul className="mt-2 flex flex-col gap-2">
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
                })()}
              </details>
            ) : null}
            <ul className="mt-3 flex flex-col gap-2">
              <li>
                <button
                  type="button"
                  className={buttonVariants({ variant: 'ghost', className: `min-h-11 w-full justify-start ${noneApplied ? 'bg-muted font-bold' : ''}` })}
                  onClick={() => onApplied('')}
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
                        <details className="w-full">
                          <summary className={buttonVariants({ variant: 'outline', size: 'sm', className: 'min-h-11' })} aria-label={`${labels.manage}: ${view.name}`}>
                            {labels.manage}
                          </summary>
                          <div className="mt-2 flex w-full flex-col gap-3 rounded-sm border border-border bg-background p-3">
                            <button
                              type="button"
                              className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}
                              disabled={busy}
                              onClick={() => void mutate(view.default ? 'clear-default' : 'default', view.id)}
                            >
                              {view.default ? labels.clearDefault : labels.makeDefault}
                            </button>
                            {view.editable ? (
                              <form
                                className="flex flex-col gap-2"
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
                            {view.editable && canSave ? (
                              <button
                                type="button"
                                className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}
                                disabled={busy}
                                onClick={() => void mutate('update', view.id)}
                              >
                                {labels.updateView}
                              </button>
                            ) : null}
                            {view.deletable ? (
                              <button
                                type="button"
                                className={buttonVariants({ variant: 'outline', className: 'min-h-11 border-destructive text-destructive' })}
                                disabled={busy}
                                onClick={() => {
                                  if (window.confirm(labels.deleteConfirm)) void mutate('delete', view.id)
                                }}
                              >
                                {labels.deleteView}
                              </button>
                            ) : null}
                          </div>
                        </details>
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
    </details>
    </>
  )
}
