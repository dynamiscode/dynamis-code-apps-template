import { useId, type ReactNode } from 'react'
import { MoreHorizontal, Bot } from 'lucide-react'
import { Button, buttonVariants } from './ui/button'
import { Menu, type MenuItemDef } from './ui/menu'
import { useAssistantLauncher } from '../lib/assistant-launcher'
import { createLabels, useLabels } from '../lib/locale'
import { MAX_ASSISTANT_REFERENCES, type AssistantReferenceInput } from '../lib/assistant-references'
import type { RecordActionItem } from '../lib/record-actions'
import { cn } from '../lib/utils'

const LABELS = createLabels({
  moreActions: 'More actions: {label}',
  askAI: 'Ask AI',
  askAIAbout: 'Ask AI about {label}',
  selected: '{count} selected',
  clearSelection: 'Clear selection',
  askAISelected: 'Ask AI about selected',
  selectionLimit: 'Select up to {count} for this AI draft.',
  draftFull: 'Remove references from your AI draft before adding more.',
}, {
  moreActions: 'Más acciones: {label}',
  askAI: 'Preguntar a IA',
  askAIAbout: 'Preguntar a IA sobre {label}',
  selected: '{count} seleccionados',
  clearSelection: 'Limpiar selección',
  askAISelected: 'Preguntar a IA sobre seleccionados',
  selectionLimit: 'Selecciona hasta {count} para este borrador de IA.',
  draftFull: 'Quita referencias del borrador de IA antes de añadir más.',
})

export type { RecordActionItem } from '../lib/record-actions'

export type RecordAskAI = {
  reference: AssistantReferenceInput
  label: string
  summary?: string
}

export function RecordActionsMenu({
  label,
  items,
  primary,
  askAI,
}: {
  label: string
  items: Array<RecordActionItem & { render?: React.ReactElement }>
  primary?: 'download' | 'rename'
  askAI?: RecordAskAI
}) {
  const launcher = useAssistantLauncher()
  const copy = useLabels(LABELS)
  const direct = items.find(item => item.value === primary && !item.destructive && !item.render && !item.disabled)
  const menuItems: MenuItemDef[] = items.filter(item => item !== direct).map((item) => ({
    value: item.value,
    label: item.label,
    icon: item.icon,
    href: item.href,
    render: item.render,
    onSelect: item.onSelect,
    disabled: item.disabled,
    destructive: item.destructive,
    dataOperation: item.operationId,
  }))
  if (askAI && launcher.available) {
    menuItems.push({
      value: 'ask-ai',
      label: copy.askAI,
      disabled: launcher.referenceCount >= MAX_ASSISTANT_REFERENCES,
      hint: launcher.referenceCount >= MAX_ASSISTANT_REFERENCES ? copy.draftFull : undefined,
      icon: <Bot size={16} strokeWidth={2} aria-hidden="true" />,
      onSelect: () => launcher.openWithReference(askAI.reference, askAI.label, askAI.summary),
    })
  }
  const overflow = menuItems.length > 0 && (
    <Menu
      align="end"
      triggerLabel={copy.moreActions.replace('{label}', label)}
      trigger={<MoreHorizontal size={16} aria-hidden="true" />}
      triggerClassName="hover:bg-surface-raised hover:text-foreground"
      items={menuItems}
    />
  )
  if (!direct) return overflow
  const props = {
    'aria-label': direct.label + ': ' + label,
    'data-private-ui-operation': direct.operationId,
    title: direct.label,
    className: buttonVariants({ variant: 'ghost', size: 'sm', className: 'min-h-11 min-w-11' }),
  }
  const content = <>{direct.icon}<span className="hidden @lg:inline">{direct.label}</span></>
  return (
    <div className="flex items-center justify-end gap-1">
      {direct.href
        ? <a {...props} href={direct.href}>{content}</a>
        : <button {...props} type="button" onClick={direct.onSelect}>{content}</button>}
      {overflow}
    </div>
  )
}

export function RecordSelectionBar({
  count,
  onClear,
  askAI = [],
  actions,
  className,
  disabled = false,
  summary,
}: {
  count: number
  onClear: () => void
  askAI?: RecordAskAI[]
  actions?: ReactNode
  className?: string
  disabled?: boolean
  summary?: string
}) {
  const launcher = useAssistantLauncher()
  const copy = useLabels(LABELS)
  const limitId = useId()
  if (count === 0) return null
  const remaining = MAX_ASSISTANT_REFERENCES - launcher.referenceCount
  const exceedsLimit = launcher.available && askAI.length > remaining
  return (
    <div className={cn('flex flex-wrap items-center gap-2 rounded-md border border-border bg-surface px-3 py-2 text-sm', className)}>
      <span role="status" aria-live="polite" className="font-medium">
        <span>{summary ?? copy.selected.replace('{count}', String(count))}</span>
        {exceedsLimit ? (
          <span id={limitId} className="block font-normal">
            {remaining > 0 ? copy.selectionLimit.replace('{count}', String(remaining)) : copy.draftFull}
          </span>
        ) : null}
      </span>
      <Button type="button" variant="ghost" size="sm" className="min-h-11" disabled={disabled} onClick={(event) => {
        const list = event.currentTarget.closest('[data-record-list]')
        onClear()
        // Conversations remounts its row controls when the selection changes.
        if (list) requestAnimationFrame(() => {
          if (document.activeElement !== document.body) return
          const rows = list.querySelectorAll<HTMLElement>('[data-record-select]:enabled')
          Array.from(rows).find(row => row.getClientRects().length > 0)?.focus()
        })
      }}>
        {copy.clearSelection}
      </Button>
      {askAI.length > 0 && launcher.available ? (
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="h-auto min-h-11 max-w-full whitespace-normal aria-disabled:cursor-not-allowed aria-disabled:text-muted-foreground"
          disabled={disabled}
          aria-disabled={exceedsLimit || undefined}
          aria-describedby={exceedsLimit ? limitId : undefined}
          onClick={() => {
            if (exceedsLimit) return
            for (const item of askAI) launcher.openWithReference(item.reference, item.label, item.summary)
          }}
        >
          <Bot size={14} aria-hidden="true" />
          {copy.askAISelected}
        </Button>
      ) : null}
      {actions}
    </div>
  )
}
