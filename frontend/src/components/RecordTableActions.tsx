import type { ReactNode } from 'react'
import { MoreHorizontal, Sparkles } from 'lucide-react'
import { Button } from './ui/button'
import { Menu, type MenuItemDef } from './ui/menu'
import { useAssistantLauncher } from '../lib/assistant-launcher'
import { createLabels, useLabels } from '../lib/locale'
import type { AssistantReferenceInput } from '../lib/assistant-references'
import type { RecordActionItem } from '../lib/record-actions'
import { cn } from '../lib/utils'

const LABELS = createLabels({
  moreActions: 'More actions: {label}',
  askAI: 'Ask AI',
  askAIAbout: 'Ask AI about {label}',
  selected: '{count} selected',
  clearSelection: 'Clear selection',
  askAISelected: 'Ask AI about selected',
}, {
  moreActions: 'Más acciones: {label}',
  askAI: 'Preguntar a IA',
  askAIAbout: 'Preguntar a IA sobre {label}',
  selected: '{count} seleccionados',
  clearSelection: 'Limpiar selección',
  askAISelected: 'Preguntar a IA sobre seleccionados',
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
  askAI,
}: {
  label: string
  items: Array<RecordActionItem & { render?: React.ReactElement }>
  askAI?: RecordAskAI
}) {
  const launcher = useAssistantLauncher()
  const copy = useLabels(LABELS)
  const menuItems: MenuItemDef[] = items.map((item) => ({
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
      icon: <Sparkles size={16} strokeWidth={2} aria-hidden="true" />,
      onSelect: () => launcher.openWithReference(askAI.reference, askAI.label, askAI.summary),
    })
  }
  if (menuItems.length === 0) return null
  return (
    <Menu
      align="end"
      triggerLabel={copy.moreActions.replace('{label}', label)}
      trigger={<MoreHorizontal size={16} aria-hidden="true" />}
      triggerClassName="hover:bg-surface-raised hover:text-foreground"
      items={menuItems}
    />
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
  if (count === 0) return null
  return (
    <div className={cn('flex flex-wrap items-center gap-2 rounded-md border border-border bg-surface px-3 py-2 text-sm', className)}>
      <span role="status" aria-live="polite" className="font-medium">
        {summary ?? copy.selected.replace('{count}', String(count))}
      </span>
      <Button type="button" variant="ghost" size="sm" className="min-h-9" disabled={disabled} onClick={(event) => {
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
          className="min-h-9"
          disabled={disabled}
          onClick={() => {
            for (const item of askAI) launcher.openWithReference(item.reference, item.label, item.summary)
          }}
        >
          <Sparkles size={14} aria-hidden="true" />
          {copy.askAISelected}
        </Button>
      ) : null}
      {actions}
    </div>
  )
}
