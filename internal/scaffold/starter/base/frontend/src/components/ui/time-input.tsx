import type { ComponentProps } from 'react'
import { TimeInput as TimeInputPrimitive, TimeInputSegment } from '@ui-sdk/react/time-input'
import { cn } from '../../lib/utils'

// SDK parts stay internal — callers use this API. Value is a 24-hour
// "HH:MM" string (or null while partly typed) whatever clock the locale
// shows; `hourCycle` overrides it. `locale` defaults to the page
// language after mount, so SSR renders English order. Form bridge: the
// SDK renders a hidden input submitting the time under `name`;
// `required` blocks submission. Mirror of the frontend twin without
// its `error` prop — style via `aria-invalid`, like starter Input.
type TimeInputProps = Omit<ComponentProps<typeof TimeInputPrimitive>, 'className' | 'children'> & {
  className?: string
}

function TimeInput({ className, ...props }: TimeInputProps) {
  return (
    <TimeInputPrimitive
      data-slot="time-input"
      className={cn(
        'flex min-h-11 w-full min-w-0 items-center gap-0.5 rounded-sm border border-input bg-surface px-3 py-2 text-base text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring data-[disabled]:cursor-not-allowed data-[disabled]:opacity-50 data-[invalid]:border-destructive aria-invalid:border-destructive',
        className,
      )}
      {...props}
    >
      {({ segments }) =>
        segments.map((segment) =>
          segment.editable ? (
            <TimeInputSegment
              key={segment.key}
              segment={segment}
              className="min-w-6 rounded-sm px-0.5 text-center outline-none focus-visible:bg-accent data-[empty]:text-muted-foreground data-[type=dayPeriod]:min-w-9"
            />
          ) : (
            <TimeInputSegment key={segment.key} segment={segment} className="pointer-events-none text-muted-foreground select-none" />
          ),
        )
      }
    </TimeInputPrimitive>
  )
}

export { TimeInput }
export type { TimeInputProps }
