import * as React from 'react'
import {
  CalendarDay,
  CalendarGrid,
  CalendarHeading,
  CalendarNext,
  CalendarPrevious,
  CalendarWeekday,
  CalendarWeekdays,
  CalendarWeeks,
  DatePicker as DatePickerPrimitive,
  DatePickerContent,
  DatePickerHint,
  DatePickerInput,
  DatePickerTrigger,
  type DatePickerValue,
} from '@ui-sdk/react/date-picker'
import { Calendar, ChevronLeft, ChevronRight } from 'lucide-react'
import { cn } from '../../lib/utils'
import { buttonVariants } from './button'
import { controlClass, disabledClass, errorClass, focusRingClass } from './class-names'

// SDK parts stay internal — callers use this API. Value is an ISO date
// string, `[start, end]` in range mode, or null. `locale` defaults to
// the page language after mount, so SSR renders English dates. Form
// bridge: the SDK renders hidden inputs submitting ISO dates under
// `name` (range: `startName`/`endName`, else both under `name`);
// `required` blocks submission. `className` styles the visible input
// box, like Select's trigger; the root keeps SDK props (value, mode,
// min/max, unavailable, onOpenChange, …).
type DatePickerProps = Omit<React.ComponentProps<typeof DatePickerPrimitive>, 'className' | 'children'> & {
  /** Primitive error layer: sets aria-invalid + error border on the input unless caller overrides aria-invalid. */
  error?: boolean
  /** Input box classes (the visible control). */
  className?: string
  /** Popup content classes. */
  contentClassName?: string
  id?: string
  /** Range end input id. */
  endId?: string
  'aria-label'?: string
  'aria-labelledby'?: string
  'aria-describedby'?: string
  'aria-invalid'?: React.AriaAttributes['aria-invalid']
  /** Range end input label. */
  endAriaLabel?: string
  placeholder?: string
  endPlaceholder?: string
  /** Trigger aria-label (translate for ES; SDK default is English). */
  triggerLabel?: string
  /** Previous-month aria-label (translate for ES). */
  previousLabel?: string
  /** Next-month aria-label (translate for ES). */
  nextLabel?: string
  /** Hide the "MM/DD/YYYY"-style format hint under the input. */
  hideHint?: boolean
}

function calendarGrid(offset?: number) {
  return (
    <CalendarGrid offset={offset} className="border-collapse">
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

function DatePicker({
  mode,
  months,
  error,
  className,
  contentClassName,
  id,
  endId,
  'aria-label': ariaLabel,
  'aria-labelledby': ariaLabelledBy,
  'aria-describedby': ariaDescribedBy,
  'aria-invalid': ariaInvalid,
  endAriaLabel,
  placeholder,
  endPlaceholder,
  triggerLabel,
  previousLabel,
  nextLabel,
  hideHint,
  ...props
}: DatePickerProps) {
  const inputClass = cn(
    `min-h-10 w-full min-w-0 flex-1 pointer-coarse:min-h-11 ${controlClass} ${focusRingClass} ${disabledClass} disabled:bg-muted md:text-sm`,
    error && errorClass,
    className,
  )
  return (
    <DatePickerPrimitive mode={mode} months={months} data-slot="date-picker" {...props}>
      <div className="flex min-w-0 items-center gap-2">
        <DatePickerInput
          id={id}
          aria-label={ariaLabel}
          aria-labelledby={ariaLabelledBy}
          aria-describedby={ariaDescribedBy}
          aria-invalid={ariaInvalid ?? (error || undefined)}
          placeholder={placeholder}
          className={inputClass}
        />
        {mode === 'range' ? (
          <>
            <span aria-hidden="true" className="shrink-0 text-muted-foreground">–</span>
            <DatePickerInput
              end
              id={endId}
              aria-label={endAriaLabel}
              aria-labelledby={ariaLabelledBy}
              aria-describedby={ariaDescribedBy}
              aria-invalid={ariaInvalid ?? (error || undefined)}
              placeholder={endPlaceholder}
              className={inputClass}
            />
          </>
        ) : null}
        <DatePickerTrigger aria-label={triggerLabel} className={cn(buttonVariants({ variant: 'ghost', size: 'icon' }), 'shrink-0')}>
          <Calendar size={16} aria-hidden="true" />
        </DatePickerTrigger>
      </div>
      {hideHint ? null : <DatePickerHint className="mt-1 block text-sm text-muted-foreground" />}
      <DatePickerContent
        className={cn(
          'z-50 rounded-md border border-border bg-surface-raised p-3 text-foreground shadow-pop data-[presentation=sheet]:rounded-t-xl',
          contentClassName,
        )}
      >
        <div className="mb-1 flex items-center gap-1">
          <CalendarPrevious aria-label={previousLabel} className={buttonVariants({ variant: 'ghost', size: 'icon' })}>
            <ChevronLeft size={16} aria-hidden="true" />
          </CalendarPrevious>
          <CalendarHeading className="flex-1 text-center text-sm font-medium" />
          <CalendarNext aria-label={nextLabel} className={buttonVariants({ variant: 'ghost', size: 'icon' })}>
            <ChevronRight size={16} aria-hidden="true" />
          </CalendarNext>
        </div>
        {months === 2 ? (
          <div className="flex gap-4">
            {calendarGrid(0)}
            {calendarGrid(1)}
          </div>
        ) : (
          calendarGrid(0)
        )}
      </DatePickerContent>
    </DatePickerPrimitive>
  )
}

export { DatePicker }
export type { DatePickerProps, DatePickerValue }
