import { Button } from './ui/button'
import { Bot } from 'lucide-react'
import { createLabels, useLabels } from '../lib/locale'
import { cn } from '../lib/utils'
import { useAssistantLauncher } from '../lib/assistant-launcher'
import type { AssistantReferenceInput } from '../lib/assistant-references'

const LABELS = createLabels({
  askAI: 'Ask AI',
  askAIAgainstList: 'Ask AI about this list',
  askAIAbout: 'Ask AI about {label}',
}, {
  askAI: 'Preguntar a IA',
  askAIAgainstList: 'Preguntar a IA sobre esta lista',
  askAIAbout: 'Preguntar a IA sobre {label}',
})

export type AskAIButtonProps = {
  reference: AssistantReferenceInput
  label: string
  summary?: string
  className?: string
}

// Shared entry point for record and list references. It only adds a chip to
// the unsent assistant composer and never sends a message.
export function AskAIButton({ reference, label, summary, className }: AskAIButtonProps) {
  const launcher = useAssistantLauncher()
  const labels = useLabels(LABELS)
  if (!launcher.available) return null
  const text = reference.kind === 'list' ? labels.askAIAgainstList : labels.askAI
  const ariaLabel = reference.kind === 'list'
    ? `${labels.askAIAgainstList}${label ? `: ${label}` : ''}`
    : labels.askAIAbout.replace('{label}', label)
  return (
    <Button
      type="button"
      variant="outline"
      className={cn('min-h-11 text-foreground', className)}
      aria-label={ariaLabel}
      onClick={() => launcher.openWithReference(reference, label, summary)}
    >
      <Bot size={16} strokeWidth={2} aria-hidden="true" />
      {reference.kind === 'list' && <span className="sm:hidden">{labels.askAI}</span>}
      <span className={reference.kind === 'list' ? 'hidden sm:inline' : undefined}>{text}</span>
    </Button>
  )
}
