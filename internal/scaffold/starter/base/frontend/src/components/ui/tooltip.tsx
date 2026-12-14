import {
  Tooltip as TooltipPrimitive,
  TooltipContent,
  TooltipShortcut,
  TooltipTrigger,
  type TooltipContentProps,
} from '@ui-sdk/react/tooltip'
import type { ReactElement, ReactNode } from 'react'
import { cn } from '../../lib/utils'

// Mirrors frontend ui/tooltip.tsx with starter tokens (shadow-lg for
// shadow-pop; starter theme has no shadow-pop token).
// SDK tooltip wrapper: the single trigger element (button, link, …) is
// passed as `children` and merged via the Trigger part's `render` prop, so
// callers never nest a <button> inside a <button>. `label` is plain text
// only — the content is not focusable, so anything interactive belongs in
// a Popover. A natively disabled trigger cannot show a tooltip; explain a
// blocked action with `aria-disabled` on the trigger instead (see
// `disabled` on the root, which turns the explanation off). SDK parts stay
// internal — callers use this API. No arrow: no sibling wrapper uses one,
// and the SDK ships no arrow styling to match.
type TooltipProps = Omit<
  Parameters<typeof TooltipPrimitive>[0],
  'className' | 'children'
> & {
  label: ReactNode
  contentClassName?: string
  side?: TooltipContentProps['side']
  align?: TooltipContentProps['align']
  sideOffset?: TooltipContentProps['sideOffset']
  alignOffset?: TooltipContentProps['alignOffset']
  collisionPadding?: TooltipContentProps['collisionPadding']
  arrowPadding?: TooltipContentProps['arrowPadding']
  children: ReactElement
}

function Tooltip({
  label,
  contentClassName,
  side,
  align,
  sideOffset,
  alignOffset,
  collisionPadding,
  arrowPadding,
  shortcut,
  children,
  ...props
}: TooltipProps) {
  return (
    <TooltipPrimitive shortcut={shortcut} {...props}>
      <TooltipTrigger render={children} />
      <TooltipContent
        side={side}
        align={align}
        sideOffset={sideOffset}
        alignOffset={alignOffset}
        collisionPadding={collisionPadding}
        arrowPadding={arrowPadding}
        className={cn(
          'z-50 max-w-xs rounded-md bg-foreground px-3 py-1.5 text-xs text-background shadow-lg',
          contentClassName,
        )}
      >
        {label}
        {shortcut ? (
          <TooltipShortcut className="ml-1.5 font-medium opacity-80" />
        ) : null}
      </TooltipContent>
    </TooltipPrimitive>
  )
}

export { Tooltip }
export type { TooltipProps }
