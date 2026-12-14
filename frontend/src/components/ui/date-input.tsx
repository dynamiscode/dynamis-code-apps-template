import * as React from 'react'
import { DateInput as DateInputPrimitive, DateInputSegment } from '@ui-sdk/react/date-input'
import { cn } from '../../lib/utils'
import { controlClass, disabledClass, errorClass, focusRingClass } from './class-names'

// SDK parts stay internal — callers use this API. Value is an ISO date
// string (or null while partly typed); `locale` defaults to the page
// language after mount, so SSR renders English order. Form bridge: the
// SDK renders a hidden input submitting the ISO date under `name`
// (empty string while partly typed); `required` blocks submission.
type DateInputProps = Omit<React.ComponentProps<typeof DateInputPrimitive>, 'className' | 'children'> & {
  /** Primitive error layer: sets aria-invalid + error border unless caller overrides aria-invalid. */
  error?: boolean
  className?: string
}

function DateInput({ className, error, 'aria-invalid': ariaInvalid, ...props }: DateInputProps) {
  return (
    <DateInputPrimitive
      data-slot="date-input"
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
            <DateInputSegment
              key={segment.key}
              segment={segment}
              className="min-w-6 rounded-sm px-0.5 text-center outline-none focus-visible:bg-accent data-[empty]:text-muted-foreground data-[type=year]:min-w-11"
            />
          ) : (
            <DateInputSegment key={segment.key} segment={segment} className="pointer-events-none text-muted-foreground select-none" />
          ),
        )
      }
    </DateInputPrimitive>
  )
}

export { DateInput }
export type { DateInputProps }
