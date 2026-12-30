import { useListPanel } from './use-list-panel'
import { useEffect, useId, useRef, useState, type KeyboardEvent } from 'react'
import { Button } from './ui/button'
import { Checkbox } from './ui/checkbox'
import { cn } from '../lib/utils'
import { createLabels, type Locale } from '../lib/locale'
import { loadWorkspaceListColumns, mutateWorkspaceListView, type ListViewAction } from '../server/list-views'
import type { ListViewsContext } from '../server/private-ui-types'

const LABELS = createLabels({
  columns: 'Columns',
  reset: 'Reset',
  moveUp: 'Move up',
  moveDown: 'Move down',
  saveFailed: 'Those column preferences could not be saved.',
  loadFailed: 'Column preferences could not be loaded.',
}, {
  columns: 'Columnas',
  reset: 'Restablecer',
  moveUp: 'Subir',
  moveDown: 'Bajar',
  saveFailed: 'No se pudieron guardar esas preferencias de columnas.',
  loadFailed: 'No se pudieron cargar las preferencias de columnas.',
})

export type ColumnOption = { key: string; label: string }
export type ColumnPrefs = { visible?: Record<string, boolean> | null; order?: readonly string[] | null }
export type ListColumnsState = Pick<ListViewsContext, 'visible' | 'order'> & { fixed?: string[] }

/** Loads server-backed columns for one list and fails loudly for the route error boundary. */
export async function loadRouteListColumns(workspaceId: number, listKey: string): Promise<ListColumnsState> {
  const result = await loadWorkspaceListColumns({ data: { workspaceId, list: listKey } })
  if (result.status !== 'ok') throw new Error(`Unable to load column preferences for ${listKey} (${result.status})`)
  return result.columns
}

/** Loads server-backed columns for one list; `columns` stays null until a load succeeds. */
export function useListColumns(workspaceId: number, listKey: string) {
  const [columns, setColumns] = useState<ListColumnsState | null>(null)
  const [ready, setReady] = useState(false)
  const [error, setError] = useState<string | null>(null)
  useEffect(() => {
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) {
      setColumns(null)
      setError(null)
      setReady(true)
      return
    }
    let active = true
    setColumns(null)
    setError(null)
    setReady(false)
    void loadRouteListColumns(workspaceId, listKey)
      .then((result) => { if (active) setColumns(result) })
      .catch((reason: unknown) => {
        if (active) setError(reason instanceof Error ? reason.message : `Unable to load column preferences for ${listKey}`)
      })
      .finally(() => { if (active) setReady(true) })
    return () => { active = false }
  }, [workspaceId, listKey])
  return [columns, setColumns, ready, error] as const
}

/** Declared order with any saved order applied; saved keys that no longer exist are ignored. */
export function normalizeColumnPrefs(options: readonly ColumnOption[], prefs: ColumnPrefs | null): ColumnOption[] {
  const byKey = new Map(options.map((option) => [option.key, option]))
  const ordered: ColumnOption[] = []
  for (const key of prefs?.order ?? []) {
    const option = byKey.get(key)
    if (option && !ordered.includes(option)) {
      ordered.push(option)
      byKey.delete(key)
    }
  }
  return [...ordered, ...options.filter((option) => byKey.has(option.key))]
}

/** Visible columns in declared/saved order, with fixed columns always present in declared order first. */
export function visibleColumnPrefs(options: readonly ColumnOption[], prefs: ColumnPrefs | null, fixedKeys: readonly string[] = []): ColumnOption[] {
  const fixed = new Set(fixedKeys)
  const pinned = options.filter((option) => fixed.has(option.key))
  const selectable = options.filter((option) => !fixed.has(option.key))
  const ordered = normalizeColumnPrefs(selectable, prefs)
  return [
    ...pinned,
    ...ordered.filter((option) => prefs?.visible?.[option.key] ?? true),
  ]
}

type Labels = (typeof LABELS)[Locale]

export function ColumnSelector({
  options,
  visible,
  order,
  fixedKeys = [],
  busy = false,
  error = null,
  locale = 'en',
  ariaLabel,
  className,
  panelId,
  onChange,
  onReset,
}: {
  options: readonly ColumnOption[]
  visible: Record<string, boolean>
  order: readonly string[]
  fixedKeys?: readonly string[]
  busy?: boolean
  error?: string | null
  locale?: Locale
  ariaLabel?: string
  className?: string
  panelId?: string
  onChange: (next: { visible: Record<string, boolean>; order: string[] }) => void
  onReset?: () => void
}) {
  const labels: Labels = LABELS[locale]
  const generatedId = useId()
  const id = panelId ?? `column-selector-${generatedId.replace(/[^a-zA-Z0-9_-]/g, '')}`
  const [open, setOpen] = useState(false)
  const triggerRef = useRef<HTMLButtonElement>(null)
  const panelRoot = useListPanel(open)
  const fixed = new Set(fixedKeys)
  const selectable = normalizeColumnPrefs(options.filter((option) => !fixed.has(option.key)), { visible, order })
  if (selectable.length === 0) return null
  const visibleCount = options.filter((option) => fixed.has(option.key) || (visible[option.key] ?? true)).length

  function onKeyDown(event: KeyboardEvent<HTMLDivElement>) {
    if (event.key !== 'Escape' || !open) return
    event.stopPropagation()
    setOpen(false)
    triggerRef.current?.focus()
  }

  function setVisible(key: string, checked: boolean) {
    if (!checked && (visible[key] ?? true) && visibleCount <= 1) return
    onChange({ visible: { ...visible, [key]: checked }, order: [...order] })
  }

  function move(index: number, step: -1 | 1) {
    const next = selectable.map((option) => option.key)
    const target = index + step
    if (target < 0 || target >= next.length) return
    ;[next[index], next[target]] = [next[target]!, next[index]!]
    onChange({ visible: { ...visible }, order: next })
  }

  return (
    <div ref={panelRoot} className={cn('relative inline-block', className)} onKeyDown={onKeyDown}>
      <Button
        ref={triggerRef}
        type="button"
        variant="outline"
        className="h-auto min-h-11"
        disabled={busy}
        aria-label={ariaLabel ?? labels.columns}
        aria-expanded={open}
        aria-controls={open ? id : undefined}
        onClick={() => setOpen((value) => !value)}
      >
        {labels.columns}
      </Button>
      {open ? (
        <div
          id={id}
          role="region"
          aria-label={ariaLabel ?? labels.columns}
          className="list-popover absolute left-0 z-30 max-h-[75vh] w-72 max-w-[90vw] overflow-y-auto rounded-sm border border-border bg-background p-3 shadow-pop"
        >
          {error ? <p role="alert" className="mb-2 text-sm text-destructive">{error}</p> : null}
          <ul className="flex flex-col gap-2">
            {selectable.map((option, index) => {
              const checked = visible[option.key] ?? true
              const checkboxId = `${id}-${index}`
              return (
                <li key={option.key} className="flex items-center gap-2">
                  <label htmlFor={checkboxId} className="flex min-h-11 flex-1 items-center gap-2">
                    <Checkbox
                      id={checkboxId}
                      checked={checked}
                      disabled={busy || (checked && visibleCount <= 1)}
                      onChange={(event) => setVisible(option.key, event.target.checked)}
                    />
                    {option.label}
                  </label>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    className="min-h-11"
                    disabled={busy || index === 0}
                    aria-label={`${labels.moveUp}: ${option.label}`}
                    onClick={() => move(index, -1)}
                  >
                    ↑
                  </Button>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    className="min-h-11"
                    disabled={busy || index === selectable.length - 1}
                    aria-label={`${labels.moveDown}: ${option.label}`}
                    onClick={() => move(index, 1)}
                  >
                    ↓
                  </Button>
                </li>
              )
            })}
          </ul>
          {onReset ? (
            <Button type="button" variant="outline" size="sm" className="mt-3 min-h-11" disabled={busy} onClick={onReset}>
              {labels.reset}
            </Button>
          ) : null}
        </div>
      ) : null}
    </div>
  )
}

export function ServerColumnSelector({
  workspaceId,
  listKey,
  csrf,
  columns,
  options,
  fixedKeys = [],
  locale = 'en',
  ariaLabel,
  className,
  panelId,
  onColumnsChange,
}: {
  workspaceId: number
  listKey: string
  csrf: string | null
  columns: ListColumnsState | null
  options: readonly ColumnOption[]
  fixedKeys?: readonly string[]
  locale?: Locale
  ariaLabel?: string
  className?: string
  panelId?: string
  onColumnsChange?: (columns: ListColumnsState) => void
}) {
  const labels = LABELS[locale]
  const [hydrated, setHydrated] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  useEffect(() => { setHydrated(true) }, [])
  const visible = columns?.visible ?? {}
  const order = columns?.order ?? []
  const fixed = columns?.fixed ?? fixedKeys
  const disabled = !hydrated || !csrf || busy || columns == null

  async function persist(input: { reset?: boolean; visible?: Record<string, boolean>; order?: string[] }) {
    if (!csrf || columns == null || busy) return
    setBusy(true)
    setError(null)
    try {
      const action: ListViewAction = input.reset ? 'reset-columns' : 'columns'
      const result = await mutateWorkspaceListView({
        data: {
          workspaceId,
          list: listKey,
          csrf,
          action,
          visible: input.reset ? {} : (input.visible ?? {}),
          order: input.reset ? [] : (input.order ?? []),
        },
      })
      if (result.status === 'ok') {
        const context = result.context as typeof result.context & { fixed?: string[] }
        onColumnsChange?.({
          visible: context.visible ?? {},
          order: context.order ?? [],
          fixed: context.fixed ?? [...fixed],
        })
        return
      }
      setError(result.status === 'error' ? (result.problem?.detail ?? labels.saveFailed) : labels.saveFailed)
    } catch {
      setError(labels.saveFailed)
    } finally {
      setBusy(false)
    }
  }

  if (columns == null) {
    return <p role="alert" className={cn('text-sm text-destructive', className)}>{labels.loadFailed}</p>
  }

  return (
    <ColumnSelector
      options={options}
      visible={visible}
      order={order}
      fixedKeys={fixed}
      busy={disabled}
      error={error}
      locale={locale}
      ariaLabel={ariaLabel}
      className={className}
      panelId={panelId}
      onChange={(next) => void persist({ visible: next.visible, order: next.order })}
      onReset={() => void persist({ reset: true })}
    />
  )
}
