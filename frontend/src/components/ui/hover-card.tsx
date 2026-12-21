import {
  HoverCard as HoverCardPrimitive,
  HoverCardContent as HoverCardContentPrimitive,
  HoverCardTrigger as HoverCardTriggerPrimitive,
  type HoverCardContentProps,
  type HoverCardProps as HoverCardRootProps,
} from '@ui-sdk/react/hover-card'
import type { ReactNode } from 'react'
import { cn } from '../../lib/utils'
import { focusRingClass } from './class-names'

// Single-component wrapper (Tooltip precedent): the trigger is a real link,
// so navigation is available before JavaScript loads; the card is a hover/focus preview of
// where it goes. Everything in `content` must also be reachable on the
// target page — touch and screen-reader users may never see it. SDK parts
// stay internal. No arrow: no sibling wrapper uses one.
// shortcut: static per-link content only — the shared-controller/payload
// pattern (one card for many triggers, SDK docs) needs the parts exported;
// upgrade when a feed of author links is the first caller.

type HoverCardProps = Omit<HoverCardRootProps, 'children'> & {
  /** Link target; pressing the trigger follows it. */
  href: string
  /** Trigger (link text) content. */
  children: ReactNode
  /** Preview content shown on hover/focus. */
  content: ReactNode
  triggerClassName?: string
  contentClassName?: string
  side?: HoverCardContentProps['side']
  align?: HoverCardContentProps['align']
  sideOffset?: HoverCardContentProps['sideOffset']
  alignOffset?: HoverCardContentProps['alignOffset']
  collisionPadding?: HoverCardContentProps['collisionPadding']
  arrowPadding?: HoverCardContentProps['arrowPadding']
}

function HoverCard({
  href,
  children,
  content,
  triggerClassName,
  contentClassName,
  side,
  align,
  sideOffset,
  alignOffset,
  collisionPadding,
  arrowPadding,
  ...props
}: HoverCardProps) {
  return (
    <HoverCardPrimitive {...props}>
      <HoverCardTriggerPrimitive
        href={href}
        className={cn(
          `font-medium underline underline-offset-4 hover:text-primary focus-visible:outline-none ${focusRingClass}`,
          triggerClassName,
        )}
      >
        {children}
      </HoverCardTriggerPrimitive>
      <HoverCardContentPrimitive
        side={side}
        align={align}
        sideOffset={sideOffset}
        alignOffset={alignOffset}
        collisionPadding={collisionPadding}
        arrowPadding={arrowPadding}
        className={cn(
          'z-50 w-64 max-w-(--max-width-panel-viewport) rounded-lg border border-border bg-surface-raised p-3 text-sm text-foreground shadow-pop [transform-origin:var(--transform-origin)]',
          contentClassName,
        )}
      >
        {content}
      </HoverCardContentPrimitive>
    </HoverCardPrimitive>
  )
}

export { HoverCard }
export type { HoverCardProps }
