import { Separator as SeparatorPrimitive } from '@ui-sdk/react/separator'
import { cn } from '../../lib/utils'

// Mirrors frontend ui/separator.tsx verbatim — bg-border exists in the
// starter theme (--color-border), so no token translation needed.
type SeparatorProps = Omit<
  Parameters<typeof SeparatorPrimitive>[0],
  'className' | 'children'
> & {
  className?: string
}

function Separator({ className, orientation = 'horizontal', ...props }: SeparatorProps) {
  return (
    <SeparatorPrimitive
      orientation={orientation}
      className={cn(
        'shrink-0 bg-border',
        orientation === 'vertical' ? 'h-auto w-px self-stretch' : 'h-px w-full',
        className,
      )}
      {...props}
    />
  )
}

export { Separator }
export type { SeparatorProps }
