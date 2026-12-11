import { Switch as SwitchPrimitive, SwitchThumb } from '@ui-sdk/react/switch'
import { cn } from '../../lib/utils'

type SwitchProps = Omit<Parameters<typeof SwitchPrimitive>[0], 'className' | 'children'> & { className?: string }

function Switch({ className, ...props }: SwitchProps) {
  return <SwitchPrimitive {...props} className={cn('inline-flex h-7 w-12 shrink-0 items-center rounded-full border border-input bg-muted p-1 transition-colors data-[checked]:border-primary data-[checked]:bg-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-50', className)}>
    <SwitchThumb className="size-5 rounded-full bg-white shadow-sm transition-transform data-[checked]:translate-x-5" />
  </SwitchPrimitive>
}

export { Switch }
