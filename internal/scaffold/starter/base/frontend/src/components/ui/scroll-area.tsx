import {
  ScrollArea as ScrollAreaPrimitive,
  ScrollAreaContent,
  ScrollAreaCorner,
  ScrollAreaScrollbar,
  ScrollAreaThumb,
  ScrollAreaViewport,
} from '@ui-sdk/react/scroll-area'
import type { ReactNode } from 'react'
import { cn } from '../../lib/utils'

// Mirrors frontend ui/scroll-area.tsx with starter tokens: bg-input for
// border-border-strong on the scrollbar thumbs.
type ScrollAreaProps = Omit<
  Parameters<typeof ScrollAreaPrimitive>[0],
  'className' | 'children'
> & {
  className?: string
  viewportClassName?: string
  children: ReactNode
}

function ScrollArea({ className, viewportClassName, children, ...props }: ScrollAreaProps) {
  return (
    <ScrollAreaPrimitive className={cn('relative', className)} {...props}>
      <ScrollAreaViewport className={cn('h-full w-full', viewportClassName)}>
        <ScrollAreaContent>{children}</ScrollAreaContent>
      </ScrollAreaViewport>
      <ScrollAreaScrollbar
        orientation="vertical"
        className="flex w-2.5 touch-none p-px opacity-0 transition-opacity select-none data-[visible]:opacity-100"
      >
        <ScrollAreaThumb className="relative flex-1 rounded-full bg-input" />
      </ScrollAreaScrollbar>
      <ScrollAreaScrollbar
        orientation="horizontal"
        className="flex h-2.5 touch-none flex-col p-px opacity-0 transition-opacity select-none data-[visible]:opacity-100"
      >
        <ScrollAreaThumb className="relative flex-1 rounded-full bg-input" />
      </ScrollAreaScrollbar>
      <ScrollAreaCorner />
    </ScrollAreaPrimitive>
  )
}

export { ScrollArea }
export type { ScrollAreaProps }
