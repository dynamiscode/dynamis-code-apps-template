import * as React from 'react'
import { TimeInput as TimeInputPrimitive, TimeInputSegment } from '@ui-sdk/react/time-input'
import { cn } from '../../lib/utils'
import { controlClass, disabledClass, errorClass, focusRingClass } from './class-names'

// SDK parts stay internal — callers use this API. Value is a 24-hour
// "HH:MM" string (or null while partly typed) whatever clock the locale
// shows; `hourCycle` overrides it. `locale` defaults to the page
// language after mount, so SSR renders English order. Form bridge: the
// SDK renders a hidden input submitting the time under `name`;
// `required` blocks submission.
type TimeInputProps = Omit<React.ComponentProps<typeof TimeInputPrimitive>, 'className' | 'children'> & {
  /** Primitive error layer: sets aria-invalid + error border unless caller overrides aria-invalid. */
  error?: boolean
  className?: string
}

function TimeInput({ className, error, 'aria-invalid': ariaInvalid, ...props }: TimeInputProps) {
  return (
    <TimeInputPrimitive
      data-slot="time-input"
      aria-invalid={ariaInvalid ?? (error || undefined)}
      className={cn(
        `flex min-h-10 w-full min-w-0 items-center gap-0.5 px-3 py-2 pointer-coarse:min-h-11 ${controlClass} ${focusRingClass} ${disabledClass} data-[disabled]:cursor-not-allowed data-[disabled]:bg-muted data-[disabled]:text-muted-foreground data-[invalid]:border-destructive md:text-sm`,
        error && errorClass,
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
