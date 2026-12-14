import {
  Accordion as AccordionPrimitive,
  AccordionHeader as AccordionHeaderPrimitive,
  AccordionItem as AccordionItemPrimitive,
  AccordionPanel as AccordionPanelPrimitive,
  AccordionTrigger as AccordionTriggerPrimitive,
} from '@ui-sdk/react/accordion'
import { createElement, type ReactNode } from 'react'
import { cn } from '../../lib/utils'

// SDK parts stay internal; callers compose the shadcn-style names above
// (Tabs/Avatar precedent: composition parts are the caller-facing API for
// collections). AccordionTrigger owns the SDK Header+Trigger pair and the
// chevron, so callers never nest trigger markup. Heading level defaults to
// the SDK's h3; pass headingLevel to match the surrounding document outline.

type AccordionProps = Omit<Parameters<typeof AccordionPrimitive>[0], 'className'> & {
  className?: string
}
type AccordionItemProps = Omit<Parameters<typeof AccordionItemPrimitive>[0], 'className'> & {
  className?: string
}
type AccordionTriggerProps = Omit<
  Parameters<typeof AccordionTriggerPrimitive>[0],
  'className' | 'children'
> & {
  className?: string
  headingLevel?: 2 | 3 | 4 | 5 | 6
  children: ReactNode
}
type AccordionContentProps = Omit<Parameters<typeof AccordionPanelPrimitive>[0], 'className'> & {
  className?: string
}

function Accordion({ className, ...props }: AccordionProps) {
  return <AccordionPrimitive {...props} className={cn(className)} />
}

function AccordionItem({ className, ...props }: AccordionItemProps) {
  return <AccordionItemPrimitive {...props} className={cn('border-b border-border', className)} />
}

function AccordionTrigger({
  className,
  headingLevel = 3,
  children,
  ...props
}: AccordionTriggerProps) {
  const headingTag = `h${headingLevel}` as 'h2' | 'h3' | 'h4' | 'h5' | 'h6'
  return (
    <AccordionHeaderPrimitive render={headingTag === 'h3' ? undefined : createElement(headingTag)}>
      <AccordionTriggerPrimitive
        {...props}
        className={cn(
          `group flex min-h-11 w-full items-center justify-between gap-2 rounded-sm px-3 py-2 text-left font-medium hover:bg-accent focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring data-[disabled]:cursor-not-allowed data-[disabled]:opacity-50`,
          className,
        )}
      >
        <span className="min-w-0 flex-1">{children}</span>
        <svg
          aria-hidden="true"
          className="size-4 shrink-0 transition-transform group-data-open:rotate-180"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
          strokeLinejoin="round"
        >
          <path d="m6 9 6 6 6-6" />
        </svg>
      </AccordionTriggerPrimitive>
    </AccordionHeaderPrimitive>
  )
}

function AccordionContent({ className, ...props }: AccordionContentProps) {
  return <AccordionPanelPrimitive {...props} className={cn('px-3 pb-4', className)} />
}

export { Accordion, AccordionContent, AccordionItem, AccordionTrigger }
export type { AccordionContentProps, AccordionItemProps, AccordionProps, AccordionTriggerProps }
