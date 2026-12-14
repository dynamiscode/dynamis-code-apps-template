import type { ComponentProps } from 'react'
import { DateInput as DateInputPrimitive, DateInputSegment } from '@ui-sdk/react/date-input'
import { cn } from '../../lib/utils'

// SDK parts stay internal — callers use this API. Value is an ISO date
// string (or null while partly typed); `locale` defaults to the page
// language after mount, so SSR renders English order. Form bridge: the
// SDK renders a hidden input submitting the ISO date under `name`;
// `required` blocks submission. Mirror of the frontend twin without
// its `error` prop — style via `aria-invalid`, like starter Input.
type DateInputProps = Omit<ComponentProps<typeof DateInputPrimitive>, 'className' | 'children'> & {
  className?: string
}

function DateInput({ className, ...props }: DateInputProps) {
  return (
    <DateInputPrimitive
      data-slot="date-input"
      className={cn(
        'flex min-h-11 w-full min-w-0 items-center gap-0.5 rounded-sm border border-input bg-surface px-3 py-2 text-base text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring data-[disabled]:cursor-not-allowed data-[disabled]:opacity-50 data-[invalid]:border-destructive aria-invalid:border-destructive',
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
