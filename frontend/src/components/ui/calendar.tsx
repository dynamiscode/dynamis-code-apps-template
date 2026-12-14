import * as React from 'react'
import {
  Calendar as CalendarPrimitive,
  CalendarDay,
  CalendarGrid,
  CalendarHeading,
  CalendarNext,
  CalendarPrevious,
  CalendarWeekday,
  CalendarWeekdays,
  CalendarWeeks,
  type CalendarMode,
  type CalendarValue,
} from '@ui-sdk/react/calendar'
import { ChevronLeft, ChevronRight } from 'lucide-react'
import { cn } from '../../lib/utils'
import { buttonVariants } from './button'

// SDK parts stay internal — callers use this API. Standalone month grid(s)
// for booking/schedule surfaces; text-field popups use DatePicker instead.
// Value is an ISO date string (single), a sorted list (multiple), or
// `[start, end]` (range), or null; `mode`/`months`/`min`/`max`/
// `unavailable`/`locale` pass through to the SDK root. One grid renders per
// month in `months` (default 1). Form bridge: the SDK Calendar has no
// `name`/hidden-input support — it is JS-controlled state, so a form caller
// mirrors `onValueChange` into its own hidden field. No field/error layer
// (SDK-036 §0.6): validation lives on the caller's field, not the grid.
type CalendarProps = Omit<React.ComponentProps<typeof CalendarPrimitive>, 'className' | 'children'> & {
  /** Root classes, merged last. */
  className?: string
  /** Previous-month aria-label (translate for ES; SDK default is English). */
  previousLabel?: string
  /** Next-month aria-label (translate for ES). */
  nextLabel?: string
}

function calendarGrid(offset: number) {
  return (
    <CalendarGrid key={offset} offset={offset} className="border-collapse">
      <CalendarWeekdays>
        {(index) => <CalendarWeekday index={index} className="pb-1 text-xs font-normal text-muted-foreground" />}
      </CalendarWeekdays>
      <CalendarWeeks>
        {(cell) => (
          <CalendarDay
            value={cell.date}
            className="size-9 rounded-md p-0 text-center align-middle text-base outline-none hover:bg-accent focus-visible:bg-accent data-[disabled]:pointer-events-none data-[disabled]:opacity-50 data-[inRange]:rounded-none data-[inRange]:bg-accent data-[outside]:text-muted-foreground data-[selected]:bg-primary data-[selected]:font-medium data-[selected]:text-primary-foreground data-[today]:font-semibold data-[unavailable]:text-muted-foreground md:text-sm"
          />
        )}
      </CalendarWeeks>
    </CalendarGrid>
  )
}

function Calendar({ months, previousLabel, nextLabel, className, ...props }: CalendarProps) {
  const monthCount = months ?? 1
  return (
    <CalendarPrimitive months={months} data-slot="calendar" className={cn('text-foreground', className)} {...props}>
      <div className="mb-1 flex items-center gap-1">
        <CalendarPrevious aria-label={previousLabel} className={buttonVariants({ variant: 'ghost', size: 'icon' })}>
          <ChevronLeft size={16} aria-hidden="true" />
        </CalendarPrevious>
        <CalendarHeading className="flex-1 text-center text-sm font-medium" />
        <CalendarNext aria-label={nextLabel} className={buttonVariants({ variant: 'ghost', size: 'icon' })}>
          <ChevronRight size={16} aria-hidden="true" />
        </CalendarNext>
      </div>
      {monthCount > 1 ? (
        <div className="flex flex-wrap gap-4">
          {Array.from({ length: monthCount }, (_, offset) => calendarGrid(offset))}
        </div>
      ) : (
        calendarGrid(0)
      )}
    </CalendarPrimitive>
  )
}

export { Calendar }
export type { CalendarMode, CalendarProps, CalendarValue }
