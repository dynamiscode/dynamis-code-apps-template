import {
  Timeline as TimelinePrimitive,
  TimelineConnector as TimelineConnectorPrimitive,
  TimelineDescription as TimelineDescriptionPrimitive,
  TimelineItem as TimelineItemPrimitive,
  TimelineMarker as TimelineMarkerPrimitive,
  TimelineTime as TimelineTimePrimitive,
  TimelineTitle as TimelineTitlePrimitive,
  type TimelineOrientation,
  type TimelineStatus,
} from '@ui-sdk/react/timeline'
import { cn } from '../../lib/utils'
import { focusRingClass } from './class-names'

// Composition parts are caller-facing here (Avatar precedent): a timeline
// is a caller-shaped list of events, and every part is optional per the SDK
// docs. Vertical layout is the styled default (marker column + connector
// line, title/time/description stacked beside it); a horizontal caller
// overrides part classes via className (caller className wins via cn).
// Marker and connector are aria-hidden in the SDK — the connector also
// hides itself on the last event. Status colors come from the item's
// data-complete/current/upcoming attributes, which every part carries.

type TimelineProps = Omit<Parameters<typeof TimelinePrimitive>[0], 'className'> & {
  className?: string
}
type TimelineItemProps = Omit<Parameters<typeof TimelineItemPrimitive>[0], 'className'> & {
  className?: string
}
type TimelineMarkerProps = Omit<Parameters<typeof TimelineMarkerPrimitive>[0], 'className'> & {
  className?: string
}
type TimelineConnectorProps = Omit<Parameters<typeof TimelineConnectorPrimitive>[0], 'className'> & {
  className?: string
}
type TimelineTitleProps = Omit<Parameters<typeof TimelineTitlePrimitive>[0], 'className'> & {
  className?: string
}
type TimelineTimeProps = Omit<Parameters<typeof TimelineTimePrimitive>[0], 'className'> & {
  className?: string
}
type TimelineDescriptionProps = Omit<
  Parameters<typeof TimelineDescriptionPrimitive>[0],
  'className'
> & { className?: string }

function Timeline({ className, ...props }: TimelineProps) {
  return <TimelinePrimitive {...props} className={cn(className)} />
}

function TimelineItem({ className, ...props }: TimelineItemProps) {
  return (
    <TimelineItemPrimitive
      {...props}
      className={cn(
        `grid grid-cols-[1rem_1fr] gap-x-3 rounded-md pb-6 last:[&>[data-slot="timeline-connector"]]:hidden last:pb-0 focus-visible:outline-none ${focusRingClass}`,
        className,
      )}
    />
  )
}

function TimelineMarker({ className, ...props }: TimelineMarkerProps) {
  return (
    <TimelineMarkerPrimitive
      {...props}
      className={cn(
        'col-start-1 row-start-1 mt-1.5 size-2.5 justify-self-center rounded-full bg-muted-foreground/40 data-[complete]:bg-primary data-[current]:bg-primary data-[current]:ring-4 data-[current]:ring-primary/20',
        className,
      )}
    />
  )
}

function TimelineConnector({ className, ...props }: TimelineConnectorProps) {
  return (
    <TimelineConnectorPrimitive
      {...props}
      className={cn(
        'col-start-1 row-span-full row-start-1 w-px justify-self-center bg-border',
        className,
      )}
    />
  )
}

function TimelineTitle({ className, ...props }: TimelineTitleProps) {
  return (
    <TimelineTitlePrimitive
      {...props}
      className={cn('col-start-2 font-medium data-[upcoming]:text-muted-foreground', className)}
    />
  )
}

function TimelineTime({ className, ...props }: TimelineTimeProps) {
  return (
    <TimelineTimePrimitive
      {...props}
      className={cn('col-start-2 text-sm text-muted-foreground', className)}
    />
  )
}

function TimelineDescription({ className, ...props }: TimelineDescriptionProps) {
  return (
    <TimelineDescriptionPrimitive
      {...props}
      className={cn('col-start-2 text-sm text-muted-foreground', className)}
    />
  )
}

export {
  Timeline,
  TimelineConnector,
  TimelineDescription,
  TimelineItem,
  TimelineMarker,
  TimelineTime,
  TimelineTitle,
}
export type {
  TimelineConnectorProps,
  TimelineDescriptionProps,
  TimelineItemProps,
  TimelineMarkerProps,
  TimelineOrientation,
  TimelineProps,
  TimelineStatus,
  TimelineTimeProps,
  TimelineTitleProps,
}
