import { Toggle as UIToggle } from '@ui-sdk/react/toggle'
import { cn } from '../../lib/utils'
import { focusRingClass } from './class-names'

type ToggleProps = Parameters<typeof UIToggle>[0]

function Toggle({ className, ...props }: ToggleProps) {
  return <UIToggle data-slot="toggle" className={cn(`inline-flex min-h-11 shrink-0 items-center justify-center gap-2 rounded-md border border-border-strong bg-surface px-4 py-2 text-sm font-medium transition-colors ${focusRingClass} disabled:cursor-not-allowed disabled:opacity-50 data-[pressed]:border-primary data-[pressed]:bg-primary data-[pressed]:text-primary-foreground`, className)} {...props} />
}

export { Toggle }
