import {
  useEffect,
  useId,
  useImperativeHandle,
  useMemo,
  useRef,
  useState,
  type ReactNode,
  type Ref,
  type KeyboardEvent as ReactKeyboardEvent,
  type PointerEvent as ReactPointerEvent,
} from 'react'
import { ArrowDown, ArrowUp, GripVertical, MoreHorizontal, Plus, Trash2, X } from 'lucide-react'
import { Alert } from './ui/alert'
import { Badge } from './ui/badge'
import { Button } from './ui/button'
import { Input } from './ui/input'
import { Menu, type MenuItemDef } from './ui/menu'
import { cn } from '../lib/utils'
import { formatStageCopy, type StageEditorCopy, type StageKind } from './stage-editor-copy'
import { applyStageMove, type StageEditorStage, type StageMove } from './stage-editor-model'

export type { StageEditorCopy, StageKind, StageEditorStage, StageMove }
export { STAGE_EDITOR_COPY, formatStageCopy } from './stage-editor-copy'
export { applyStageMove } from './stage-editor-model'

export const STAGE_KINDS: readonly StageKind[] = ['open', 'won', 'lost']

export type StageEditorHandle = {
  focusFirstInvalid: () => boolean
  focusStageName: (stageId: string) => void
  focusMoveTrigger: (stageId: string) => void
}

export type StageEditorProps = {
  mode: 'setup' | 'manage'
  stages: StageEditorStage[]
  archivedStages?: StageEditorStage[]
  labels: StageEditorCopy
  readOnly?: boolean
  locked?: boolean
  busy?: boolean
  onRename?: (stageId: string, name: string) => void
  onRenameCommit?: (stageId: string, name: string, trigger: 'enter' | 'blur') => void
  canEditRow?: (stage: StageEditorStage) => boolean
  onMove: (move: StageMove) => void
  canMove?: boolean
  onAdd?: (kind: StageKind) => void
  onCancelAdd?: (kind: StageKind) => void
  onRemove?: (stageId: string) => void
  onArchive?: (stageId: string) => void
  rowErrors?: Record<string, string>
  groupErrors?: Partial<Record<StageKind, string>>
  feedback?: ReactNode
  footer?: ReactNode
  showHelp?: boolean
  showGroups?: boolean
  ref?: Ref<StageEditorHandle>
}

function cloneStages(stages: StageEditorStage[]): StageEditorStage[] {
  return stages.map((stage) => ({ ...stage }))
}

function sameStageOrder(left: StageEditorStage[], right: StageEditorStage[]): boolean {
  if (left.length !== right.length) return false
  return left.every((stage, index) => stage.id === right[index]?.id && stage.kind === right[index]?.kind)
}

function isStageKind(value: string): value is StageKind {
  return value === 'open' || value === 'won' || value === 'lost'
}

function stageDisplayName(stage: StageEditorStage | undefined, labels: StageEditorCopy): string {
  const name = stage?.name.trim()
  return name ? name : labels.unnamedStage
}

function moveAnnouncement(
  labels: StageEditorCopy,
  move: StageMove,
  stageName: string,
  next: StageEditorStage[],
): string {
  const group = next.filter((stage) => !stage.archived && stage.kind === move.kind)
  const position = group.findIndex((stage) => stage.id === move.stageId) + 1
  const values = {
    name: stageName,
    position,
    count: group.length,
    group: labels.groups[move.kind],
    from: labels.groups[move.fromKind],
    to: labels.groups[move.kind],
  }
  return formatStageCopy(
    move.fromKind === move.kind ? labels.movedPosition : labels.movedGroupPosition,
    values,
  )
}

type DragRecord = {
  stageId: string
  pointerId: number
  fromKind: StageKind
  startStages: StageEditorStage[]
  preview: StageEditorStage[]
  target: StageMove | null
  x: number
  y: number
  offsetX: number
  offsetY: number
  width: number
  handle: HTMLElement | null
}

type DragView = {
  stageId: string
  fromKind: StageKind
  preview: StageEditorStage[]
  targetKind: StageKind
  x: number
  y: number
  offsetX: number
  offsetY: number
  width: number
}

const KIND_CHIP_CLASS: Record<StageKind, string> = {
  open: 'border-primary/40 bg-primary/10 text-foreground',
  won: 'border-success/50 bg-success/15 text-success-content dark:text-success',
  lost: 'border-destructive/40 bg-destructive/10 text-foreground',
}

export type StageSequenceProps = {
  stages: Array<Pick<StageEditorStage, 'id' | 'name' | 'kind'>>
  labels: Pick<StageEditorCopy, 'groups' | 'unnamedStage'>
  ariaLabel?: string
  emptyLabel?: string
  className?: string
}

export function StageSequence({ stages, labels, ariaLabel, emptyLabel, className }: StageSequenceProps) {
  if (stages.length === 0) {
    return emptyLabel ? <p className="text-xs text-muted-foreground">{emptyLabel}</p> : null
  }
  return (
    <ol aria-label={ariaLabel} className={cn('flex flex-wrap items-center gap-1.5', className)}>
      {stages.map((stage) => (
        <li
          key={stage.id}
          className={cn(
            'inline-flex min-w-0 max-w-full items-center rounded-full border px-2.5 py-1 text-xs',
            KIND_CHIP_CLASS[stage.kind],
          )}
        >
          <span className="min-w-0 break-words">{stage.name.trim() || labels.unnamedStage}</span>
          <span className="sr-only"> ({labels.groups[stage.kind]})</span>
        </li>
      ))}
    </ol>
  )
}

export type StageEditorNoticeProps = {
  variant?: 'default' | 'success' | 'warning' | 'destructive'
  children: ReactNode
  action?: ReactNode
  id?: string
}

export function StageEditorNotice({ variant = 'default', children, action, id }: StageEditorNoticeProps) {
  return (
    <Alert
      id={id}
      variant={variant}
      role={variant === 'destructive' ? 'alert' : 'status'}
      tabIndex={variant === 'destructive' ? -1 : undefined}
      className="flex flex-wrap items-center justify-between gap-2 outline-none"
    >
      <div className="min-w-0 flex-1 break-words">{children}</div>
      {action ? <div className="shrink-0">{action}</div> : null}
    </Alert>
  )
}

export type StageSaveBarProps = {
  statusText: string
  saveLabel: string
  savingLabel: string
  saving?: boolean
  locked?: boolean
  canSave?: boolean
  disabledReason?: string
  onSave: () => void
  secondaryActions?: ReactNode
}

export function StageSaveBar({
  statusText,
  saveLabel,
  savingLabel,
  saving = false,
  locked = false,
  canSave = true,
  disabledReason,
  onSave,
  secondaryActions,
}: StageSaveBarProps) {
  const reasonId = useId().replaceAll(':', '')
  return (
    <div className="sticky bottom-0 z-20 mt-2 flex flex-col gap-2 rounded-b-lg border-t border-border bg-surface px-3 py-2 sm:px-0 sm:pb-0">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="text-xs text-muted-foreground">{statusText}</span>
        <div className="flex flex-wrap items-center gap-2">
          {secondaryActions}
          <Button
            type="button"
            className="min-h-11 aria-disabled:cursor-not-allowed aria-disabled:saturate-50"
            disabled={locked || saving}
            aria-disabled={!canSave || undefined}
            aria-busy={saving || undefined}
            aria-describedby={disabledReason ? reasonId : undefined}
            onClick={() => {
              if (locked || saving) return
              onSave()
            }}
          >
            {saving ? savingLabel : saveLabel}
          </Button>
        </div>
      </div>
      {disabledReason ? (
        <p id={reasonId} className="text-xs text-destructive">{disabledReason}</p>
      ) : null}
    </div>
  )
}

export function StageEditor({
  mode,
  stages,
  archivedStages,
  labels,
  readOnly = false,
  locked = false,
  busy = false,
  onRename,
  onRenameCommit,
  canEditRow,
  onMove,
  canMove = true,
  onAdd,
  onCancelAdd,
  onRemove,
  onArchive,
  rowErrors = {},
  groupErrors = {},
  feedback,
  footer,
  showHelp = true,
  showGroups = true,
  ref,
}: StageEditorProps) {
  const idBase = useId().replaceAll(':', '')
  const containerRef = useRef<HTMLDivElement>(null)
  const activeStages = useMemo(() => stages.filter((stage) => !stage.archived), [stages])
  const archivedList = archivedStages ?? stages.filter((stage) => stage.archived)
  const disabled = locked || readOnly
  const canRename = Boolean(onRename) && !readOnly
  const canMoveStages = canMove && !disabled
  const [announcement, setAnnouncement] = useState('')
  const [dragView, setDragView] = useState<DragView | null>(null)
  const dragRef = useRef<DragRecord | null>(null)
  const dragging = dragView !== null

  const pendingAddRef = useRef<Set<string> | null>(null)
  const pendingRemoveRef = useRef<{ id: string; neighborId: string | null; kind: StageKind } | null>(null)
  const pendingFocusRef = useRef<{ id: string; part: 'name' | 'handle' } | null>(null)
  const moveTriggerRef = useRef<'menu' | 'handle'>('handle')

  const findRowControl = (stageId: string, part: 'name' | 'handle'): HTMLElement | null => {
    const root = containerRef.current
    if (!root) return null
    const attribute = part === 'name' ? 'data-stage-name' : 'data-stage-handle'
    return Array.from(root.querySelectorAll<HTMLElement>(`[${attribute}]`)).find(
      (element) => element.getAttribute(attribute) === stageId,
    ) ?? null
  }

  const findAddControl = (kind: StageKind): HTMLElement | null => {
    return containerRef.current?.querySelector<HTMLElement>(`[data-stage-add="${kind}"]`) ?? null
  }

  useImperativeHandle(ref, () => ({
    focusFirstInvalid() {
      const root = containerRef.current
      if (!root) return false
      const invalidRow = Array.from(root.querySelectorAll<HTMLElement>('[data-stage-invalid="true"]')).find(
        (row) => row.getAttribute('data-stage-invalid') === 'true',
      )
      const field = invalidRow?.querySelector<HTMLElement>('[data-stage-name]') ?? invalidRow?.querySelector<HTMLElement>('input, [role="combobox"], select, button')
      if (field) {
        field.focus()
        return true
      }
      if (groupErrors.open) {
        const addOpen = findAddControl('open')
        if (addOpen) {
          addOpen.focus()
          return true
        }
      }
      return false
    },
    focusMoveTrigger(stageId) {
      const handle = findRowControl(stageId, 'handle')
      const trigger = moveTriggerRef.current === 'handle'
        ? handle
        : handle?.closest('[data-stage-row]')?.querySelector<HTMLElement>('[aria-haspopup="menu"]')
      const target = trigger && !trigger.matches(':disabled') ? trigger : findRowControl(stageId, 'name')
      target?.focus()
    },
    focusStageName(stageId) {
      const control = findRowControl(stageId, 'name')
      if (!control) return
      control.focus()
    },
  }), [groupErrors])

  useEffect(() => {
    const ids = new Set(activeStages.map((stage) => stage.id))
    const addKnown = pendingAddRef.current
    if (addKnown) {
      const created = activeStages.find((stage) => !addKnown.has(stage.id))
      if (created) {
        pendingAddRef.current = null
        findRowControl(created.id, 'name')?.focus()
      }
    }
    const removePending = pendingRemoveRef.current
    if (removePending && !ids.has(removePending.id)) {
      pendingRemoveRef.current = null
      if (removePending.neighborId && ids.has(removePending.neighborId)) {
        findRowControl(removePending.neighborId, 'name')?.focus()
      } else {
        findAddControl(removePending.kind)?.focus()
      }
    }
    const focusPending = pendingFocusRef.current
    if (focusPending && ids.has(focusPending.id)) {
      pendingFocusRef.current = null
      findRowControl(focusPending.id, focusPending.part)?.focus()
    } else if (focusPending && !ids.has(focusPending.id)) {
      pendingFocusRef.current = null
    }
  }, [activeStages, dragging])

  const finishDragRef = useRef<(canceled: boolean) => void>(() => undefined)
  finishDragRef.current = (canceled: boolean) => {
    const drag = dragRef.current
    if (!drag) return
    dragRef.current = null
    pendingFocusRef.current = { id: drag.stageId, part: 'handle' }
    try {
      if (drag.handle?.hasPointerCapture(drag.pointerId)) drag.handle.releasePointerCapture(drag.pointerId)
    } catch {
      // Pointer capture can already be released when the handle leaves the DOM.
    }
    setDragView(null)
    if (canceled) {
      setAnnouncement(labels.canceled)
      return
    }
    const changed = !sameStageOrder(drag.startStages, drag.preview)
    if (!changed || !drag.target) return
    commitMove(drag.target, 'handle')
  }

  useEffect(() => {
    if (!dragging) return
    function findTarget(x: number, y: number, drag: DragRecord): StageMove | null {
      const element = document.elementFromPoint(x, y)
      if (!element) return null
      const row = element.closest<HTMLElement>('[data-stage-row]')
      if (row) {
        const targetId = row.getAttribute('data-stage-row')
        if (!targetId || targetId === drag.stageId) return null
        const target = drag.preview.find((stage) => stage.id === targetId)
        if (!target) return null
        const siblings = drag.preview.filter(
          (stage) => !stage.archived && stage.kind === target.kind && stage.id !== drag.stageId,
        )
        const targetIndex = siblings.findIndex((stage) => stage.id === targetId)
        if (targetIndex < 0) return null
        const rect = row.getBoundingClientRect()
        const after = y > rect.top + rect.height / 2
        const beforeId = after ? (siblings[targetIndex + 1]?.id ?? '') : target.id
        return { stageId: drag.stageId, kind: target.kind, beforeId, fromKind: drag.fromKind }
      }
      const groupElement = element.closest<HTMLElement>('[data-stage-group]')
      const groupKind = groupElement?.getAttribute('data-stage-group')
      if (groupKind && isStageKind(groupKind)) {
        return { stageId: drag.stageId, kind: groupKind, beforeId: '', fromKind: drag.fromKind }
      }
      return null
    }
    const onPointerMove = (event: PointerEvent) => {
      const drag = dragRef.current
      if (!drag || event.pointerId !== drag.pointerId) return
      event.preventDefault()
      const target = findTarget(event.clientX, event.clientY, drag)
      if (target) {
        drag.target = target
        drag.preview = applyStageMove(drag.preview, target)
      }
      drag.x = event.clientX
      drag.y = event.clientY
      setDragView((current) => current ? {
        ...current,
        x: event.clientX,
        y: event.clientY,
        preview: drag.preview,
        targetKind: target?.kind ?? current.targetKind,
      } : current)
    }
    const onPointerUp = (event: PointerEvent) => {
      const drag = dragRef.current
      if (!drag || event.pointerId !== drag.pointerId) return
      event.preventDefault()
      finishDragRef.current(false)
    }
    const onPointerCancel = (event: PointerEvent) => {
      const drag = dragRef.current
      if (!drag || event.pointerId !== drag.pointerId) return
      finishDragRef.current(true)
    }
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return
      event.preventDefault()
      finishDragRef.current(true)
    }
    const onBlur = () => finishDragRef.current(true)
    window.addEventListener('pointermove', onPointerMove, { passive: false })
    window.addEventListener('pointerup', onPointerUp)
    window.addEventListener('pointercancel', onPointerCancel)
    window.addEventListener('keydown', onKeyDown)
    window.addEventListener('blur', onBlur)
    return () => {
      window.removeEventListener('pointermove', onPointerMove)
      window.removeEventListener('pointerup', onPointerUp)
      window.removeEventListener('pointercancel', onPointerCancel)
      window.removeEventListener('keydown', onKeyDown)
      window.removeEventListener('blur', onBlur)
    }
  }, [dragging])

  function commitMove(move: StageMove, trigger: 'handle' | 'menu') {
    const next = applyStageMove(activeStages, move)
    if (sameStageOrder(activeStages, next)) return
    moveTriggerRef.current = trigger
    if (trigger === 'handle') pendingFocusRef.current = { id: move.stageId, part: 'handle' }
    onMove(move)
    // Settings announces success only after confirmation and persistence.
    if (mode !== 'setup') return
    const source = activeStages.find((stage) => stage.id === move.stageId)
    setAnnouncement(moveAnnouncement(labels, move, stageDisplayName(source, labels), next))
  }

  function handleAdd(kind: StageKind) {
    if (disabled || !onAdd) return
    pendingAddRef.current = new Set(activeStages.map((stage) => stage.id))
    setAnnouncement('')
    onAdd(kind)
  }

  function handleRemove(stage: StageEditorStage) {
    if (disabled || !onRemove) return
    const group = activeStages.filter((item) => item.kind === stage.kind)
    const index = group.findIndex((item) => item.id === stage.id)
    const neighbor = group[index + 1]?.id ?? group[index - 1]?.id ?? null
    pendingRemoveRef.current = { id: stage.id, neighborId: neighbor, kind: stage.kind }
    setAnnouncement('')
    onRemove(stage.id)
  }

  function startDrag(event: ReactPointerEvent<HTMLButtonElement>, stage: StageEditorStage) {
    if (event.button !== 0 || !canMoveStages || dragRef.current) return
    const row = event.currentTarget.closest<HTMLElement>('[data-stage-row]')
    const rect = row?.getBoundingClientRect()
    if (!rect) return
    event.preventDefault()
    const handle = event.currentTarget
    try {
      handle.setPointerCapture(event.pointerId)
    } catch {
      // Pointer capture is unavailable in some embedded browsers; window listeners still track the drag.
    }
    const preview = cloneStages(activeStages)
    const record: DragRecord = {
      stageId: stage.id,
      pointerId: event.pointerId,
      fromKind: stage.kind,
      startStages: cloneStages(activeStages),
      preview,
      target: null,
      x: event.clientX,
      y: event.clientY,
      offsetX: event.clientX - rect.left,
      offsetY: event.clientY - rect.top,
      width: rect.width,
      handle,
    }
    dragRef.current = record
    setAnnouncement('')
    setDragView({
      stageId: stage.id,
      fromKind: stage.kind,
      preview,
      targetKind: stage.kind,
      x: event.clientX,
      y: event.clientY,
      offsetX: record.offsetX,
      offsetY: record.offsetY,
      width: rect.width,
    })
  }

  function moveWithinGroup(stage: StageEditorStage, group: StageEditorStage[], direction: -1 | 1) {
    if (!canMoveStages) return
    const index = group.findIndex((item) => item.id === stage.id)
    const target = group[index + direction]
    if (index < 0 || !target) return
    const beforeId = direction === 1 ? (group[index + 2]?.id ?? '') : target.id
    commitMove(
      { stageId: stage.id, kind: stage.kind, beforeId, fromKind: stage.kind },
      'handle',
    )
  }

  function handleRowKeyDown(event: ReactKeyboardEvent<HTMLButtonElement>, stage: StageEditorStage, group: StageEditorStage[]) {
    if (!canMoveStages || !event.altKey || (event.key !== 'ArrowUp' && event.key !== 'ArrowDown')) return
    event.preventDefault()
    moveWithinGroup(stage, group, event.key === 'ArrowUp' ? -1 : 1)
  }

  const previewStages = dragView?.preview ?? activeStages
  const draggedStage = dragView ? (previewStages.find((stage) => stage.id === dragView.stageId) ?? activeStages.find((stage) => stage.id === dragView.stageId)) : undefined
  const dragName = stageDisplayName(draggedStage, labels)
  const liveMessage = dragView
    ? (dragView.targetKind !== dragView.fromKind
      ? formatStageCopy(labels.groupChangeHint, { name: dragName, from: labels.groups[dragView.fromKind], to: labels.groups[dragView.targetKind] })
      : formatStageCopy(labels.dragging, { name: dragName }))
    : announcement
  const viewportWidth = typeof window !== 'undefined' ? window.innerWidth : 1024
  const previewLeft = dragView ? Math.max(4, Math.min(viewportWidth - dragView.width - 4, dragView.x - dragView.offsetX)) : 0
  const previewTop = dragView ? Math.max(4, dragView.y - dragView.offsetY) : 0

  return (
    <div
      ref={containerRef}
      data-stage-editor-mode={mode}
      aria-busy={busy || undefined}
      className="flex flex-col gap-4"
    >
      {showHelp ? <p className="text-xs text-muted-foreground">{labels.keyboardHelp}</p> : null}
      {showGroups ? STAGE_KINDS.map((kind) => {
        const originalGroup = activeStages.filter((stage) => stage.kind === kind)
        const group = previewStages.filter((stage) => stage.kind === kind)
        const groupError = groupErrors[kind]
        const savedCount = group.filter((stage) => !stage.pending).length
        const pendingCount = group.length - savedCount
        const hasPending = pendingCount > 0
        const placeholderAt = dragView && dragView.targetKind === kind
          ? (() => {
              const sourceIndex = group.findIndex((stage) => stage.id === dragView.stageId)
              if (sourceIndex < 0) return group.length
              return group.slice(0, sourceIndex).filter((stage) => stage.id !== dragView.stageId).length
            })()
          : -1
        const ordered: Array<StageEditorStage | null> = []
        let visibleIndex = 0
        for (const stage of originalGroup) {
          if (dragView && stage.id === dragView.stageId) continue
          if (dragView && placeholderAt === visibleIndex) ordered.push(null)
          ordered.push(stage)
          visibleIndex++
        }
        if (dragView && placeholderAt >= 0 && placeholderAt === visibleIndex) ordered.push(null)
        return (
          <section
            key={kind}
            data-stage-group={kind}
            aria-labelledby={`${idBase}-group-${kind}`}
            aria-describedby={groupError ? `${idBase}-group-error-${kind}` : undefined}
            className="flex flex-col gap-2"
          >
            <div className="flex items-center gap-2">
              <h3 id={`${idBase}-group-${kind}`} className="text-base font-semibold">{labels.groups[kind]}</h3>
              <span className="text-xs tabular-nums text-muted-foreground">{pendingCount > 0 ? `${savedCount} + ${formatStageCopy(labels.newStageCount, { count: pendingCount })}` : savedCount}</span>
            </div>
            {groupError ? (
              <p id={`${idBase}-group-error-${kind}`} role="alert" className="text-xs text-destructive">{groupError}</p>
            ) : null}
            {ordered.length === 0 && !dragView ? (
              <p className="rounded-md border border-dashed border-border px-3 py-2 text-xs text-muted-foreground">{labels.groupEmpty}</p>
            ) : null}
            {ordered.length > 0 ? (
              <ul className="flex list-none flex-col gap-2 p-0">
                {ordered.map((stage) => {
                  if (stage === null) {
                    if (!dragView) return null
                    return (
                      <li
                        key={`placeholder-${dragView.stageId}`}
                        data-stage-row={dragView.stageId}
                        aria-hidden="true"
                        className="min-h-11 rounded-md border border-dashed border-border bg-muted/25"
                      />
                    )
                  }
                  const position = group.findIndex((item) => item.id === stage.id) + 1
                  const rowError = rowErrors[stage.id]
                  const errorId = `${idBase}-error-${stage.id}`
                  const hintId = `${idBase}-hint-${stage.id}`
                  const isPending = Boolean(stage.pending)
                  const rowCanRename = canRename && (canEditRow?.(stage) ?? true)
                  const isSource = dragView?.stageId === stage.id
                  const controlsDisabled = disabled || Boolean(dragView)
                  const moveDisabled = controlsDisabled || !canMoveStages
                  const menuItems: MenuItemDef[] = [
                    {
                      value: `up-${stage.id}`,
                      label: labels.moveUp,
                      icon: <ArrowUp size={14} aria-hidden="true" />,
                      disabled: moveDisabled || position <= 1,
                      onSelect: () => moveWithinGroup(stage, group, -1),
                    },
                    {
                      value: `down-${stage.id}`,
                      label: labels.moveDown,
                      icon: <ArrowDown size={14} aria-hidden="true" />,
                      disabled: moveDisabled || position >= group.length,
                      onSelect: () => moveWithinGroup(stage, group, 1),
                    },
                    ...STAGE_KINDS.filter((targetKind) => targetKind !== stage.kind).map((targetKind) => ({
                      value: `move-${targetKind}-${stage.id}`,
                      label: formatStageCopy(labels.moveTo, { group: labels.groups[targetKind] }),
                      disabled: moveDisabled,
                      onSelect: () => commitMove({ stageId: stage.id, kind: targetKind, beforeId: '', fromKind: stage.kind }, 'menu'),
                    })),
                  ]
                  if (onArchive) {
                    menuItems.push(
                      { type: 'separator' },
                      {
                        value: `archive-${stage.id}`,
                        label: formatStageCopy(labels.archiveStage, { name: stageDisplayName(stage, labels) }),
                        icon: <Trash2 size={14} aria-hidden="true" />,
                        destructive: true,
                        disabled: controlsDisabled,
                        onSelect: () => onArchive?.(stage.id),
                      },
                    )
                  }
                  return (
                    <li
                      key={stage.id}
                      data-stage-row={stage.id}
                      data-stage-invalid={rowError ? 'true' : undefined}
                      aria-hidden={isSource || undefined}
                      className={cn(
                        'rounded-md border bg-background focus-within:outline-2 focus-within:outline-ring',
                        isSource ? 'sr-only' : rowError ? 'border-destructive' : 'border-border',
                      )}
                    >
                      <div className="flex min-w-0 items-stretch">
                        {isPending ? (
                          <span className="grid min-h-11 w-11 shrink-0 place-items-center border-r border-border text-muted-foreground" aria-hidden="true">
                            <Plus size={16} />
                          </span>
                        ) : (
                          <button
                            type="button"
                            data-stage-handle={stage.id}
                            title={labels.dragToReorder}
                            aria-label={formatStageCopy(labels.reorderLabel, { name: stageDisplayName(stage, labels) })}
                            disabled={disabled || !canMoveStages}
                            className="grid min-h-11 w-11 shrink-0 touch-none cursor-grab place-items-center border-r border-border text-muted-foreground hover:bg-accent hover:text-foreground active:cursor-grabbing disabled:cursor-not-allowed disabled:bg-muted disabled:text-muted-foreground"
                            onPointerDown={(event) => startDrag(event, stage)}
                            onKeyDown={(event) => handleRowKeyDown(event, stage, group)}
                          >
                            <GripVertical size={16} aria-hidden="true" />
                          </button>
                        )}
                        <div className="flex min-w-0 flex-1 flex-wrap items-center">
                        {rowCanRename ? (
                          <Input
                            data-stage-name={stage.id}
                            aria-label={isPending
                              ? formatStageCopy(labels.newStageNameLabel, { group: labels.groups[kind] })
                              : formatStageCopy(labels.stageNameLabel, { position, group: labels.groups[kind] })}
                            aria-invalid={rowError ? true : undefined}
                            aria-describedby={rowError ? errorId : isPending ? hintId : undefined}
                            value={stage.name}
                            disabled={controlsDisabled}
                            maxLength={200}
                            placeholder={isPending ? labels.newStageNamePlaceholder : labels.stageNamePlaceholder}
                            onChange={(event) => onRename?.(stage.id, event.target.value)}
                            onBlur={onRenameCommit ? (event) => onRenameCommit(stage.id, event.target.value, 'blur') : undefined}
                            onKeyDown={onRenameCommit ? (event) => {
                              if (isPending && event.key === 'Escape' && onCancelAdd) {
                                event.preventDefault()
                                onCancelAdd(kind)
                                return
                              }
                              if (event.key !== 'Enter') return
                              event.preventDefault()
                              onRenameCommit(stage.id, event.currentTarget.value, 'enter')
                            } : undefined}
                            className="order-1 min-h-11 min-w-0 flex-1 border-0 bg-transparent px-2.5 py-0 text-sm shadow-none focus-visible:ring-0 focus-visible:ring-offset-0"
                          />
                        ) : (
                          <span
                            data-stage-name={stage.id}
                            className="order-1 min-w-0 flex-1 break-words px-2.5 py-2 text-sm"
                          >
                            {stageDisplayName(stage, labels)}
                          </span>
                        )}
                        <div className="order-3 flex w-full min-w-0 items-center sm:contents">
                          {isPending ? (
                            <Badge variant="secondary" className="order-3 shrink-0 sm:order-3">{labels.newStageBadge}</Badge>
                          ) : typeof stage.count === 'number' ? (
                            <span className="order-3 shrink-0 px-2.5 text-xs tabular-nums text-muted-foreground sm:order-3 sm:px-0">
                              {formatStageCopy(labels.engagementCount, { count: stage.count })}
                            </span>
                          ) : null}
                        </div>
                        <div className="order-2 flex shrink-0 items-center justify-end sm:order-4">
                          {!isPending && (canMove || onArchive) ? (
                            <Menu
                              trigger={<MoreHorizontal size={16} aria-hidden="true" />}
                              triggerLabel={formatStageCopy(labels.rowMenu, { name: stageDisplayName(stage, labels) })}
                              triggerClassName="min-h-11 w-11 px-0"
                              align="end"
                              items={menuItems}
                            />
                          ) : null}
                          {isPending && onCancelAdd ? (
                            <button
                              type="button"
                              aria-label={formatStageCopy(labels.cancelNewStage, { group: labels.groups[kind] })}
                              disabled={controlsDisabled}
                              className="grid min-h-11 w-11 shrink-0 place-items-center text-muted-foreground hover:bg-accent hover:text-foreground disabled:cursor-not-allowed disabled:bg-muted disabled:text-muted-foreground"
                              onClick={() => onCancelAdd(kind)}
                            >
                              <X size={16} aria-hidden="true" />
                            </button>
                          ) : onRemove ? (
                            <button
                              type="button"
                              aria-label={formatStageCopy(labels.removeStage, { name: stageDisplayName(stage, labels) })}
                              disabled={controlsDisabled}
                              className="grid min-h-11 w-11 shrink-0 place-items-center text-muted-foreground hover:bg-accent hover:text-foreground disabled:cursor-not-allowed disabled:bg-muted disabled:text-muted-foreground"
                              onClick={() => handleRemove(stage)}
                            >
                              <Trash2 size={16} aria-hidden="true" />
                            </button>
                          ) : null}
                        </div>
                        </div>
                      </div>
                      {rowError && !isSource ? (
                        <p id={errorId} className="px-2.5 pb-2 text-xs text-destructive">{rowError}</p>
                      ) : isPending ? (
                        <p id={hintId} className="px-2.5 pb-2 text-xs text-muted-foreground">{labels.newStageHint}</p>
                      ) : null}
                    </li>
                  )
                })}
              </ul>
            ) : null}
            {onAdd && !hasPending ? (
              <div>
                <Button
                  type="button"
                  variant="outline"
                  className="min-h-11"
                  data-stage-add={kind}
                  disabled={disabled || Boolean(dragView)}
                  onClick={() => handleAdd(kind)}
                >
                  <Plus size={16} aria-hidden="true" />
                  {labels.addStage[kind]}
                </Button>
              </div>
            ) : null}
          </section>
        )
      }) : null}

      {archivedList.length > 0 ? (
        <section aria-labelledby={`${idBase}-archived`} className="flex flex-col gap-2">
          <div>
            <h3 id={`${idBase}-archived`} className="text-base font-semibold">{labels.archivedTitle}</h3>
            <p className="text-xs text-muted-foreground">{labels.archivedNote}</p>
          </div>
          <ul className="flex list-none flex-col gap-1.5 p-0">
            {archivedList.map((stage) => (
              <li
                key={stage.id}
                className="flex min-w-0 flex-wrap items-center justify-between gap-2 rounded-md border border-border bg-muted/40 px-3 py-2 text-sm"
              >
                <span className="min-w-0 grow basis-40 break-words">{stageDisplayName(stage, labels)}</span>
                <span className="flex shrink-0 flex-wrap items-center justify-end gap-1.5">
                  {typeof stage.count === 'number' ? (
                    <span className="text-xs text-muted-foreground">{formatStageCopy(labels.engagementCount, { count: stage.count })}</span>
                  ) : null}
                  <Badge variant="outline">{labels.groups[stage.kind]}</Badge>
                  <Badge variant="secondary">{labels.archivedBadge}</Badge>
                </span>
              </li>
            ))}
          </ul>
        </section>
      ) : null}

      {feedback ? <div className="flex flex-col gap-2">{feedback}</div> : null}
      <p role="status" aria-live="polite" className="min-h-5 text-xs text-muted-foreground [overflow-wrap:anywhere]">{liveMessage}</p>
      {footer ?? null}

      {dragView && draggedStage ? (
        <div
          aria-hidden="true"
          className="pointer-events-none fixed z-50 flex min-h-11 items-center overflow-hidden rounded-md border border-border bg-surface shadow-pop"
          style={{ left: previewLeft, top: previewTop, width: dragView.width }}
        >
          <span className="grid min-h-11 w-11 shrink-0 place-items-center text-muted-foreground">
            <GripVertical size={16} aria-hidden="true" />
          </span>
          <span className="min-w-0 flex-1 truncate px-2 text-sm">{stageDisplayName(draggedStage, labels)}</span>
          <span className="shrink-0 pr-2 text-xs text-muted-foreground">{labels.groups[draggedStage.kind]}</span>
        </div>
      ) : null}
    </div>
  )
}
