import type { AriaAttributes, ComponentProps } from 'react'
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
import { cn } from '../../lib/utils'
import { buttonVariants } from './button'

// SDK parts stay internal — callers use this API. Value is an ISO date
// string, `[start, end]` in range mode, or null. `locale` defaults to
// the page language after mount, so SSR renders English dates. Form
// bridge: the SDK renders hidden inputs submitting ISO dates under
// `name` (range: `startName`/`endName`, else both under `name`);
// `required` blocks submission. `className` styles the visible input
// box; the root keeps SDK props (value, mode, min/max, unavailable,
// onOpenChange, …). Mirror of the frontend twin without its `error`
// prop — style via `aria-invalid`, like starter Input.
type DatePickerProps = Omit<ComponentProps<typeof DatePickerPrimitive>, 'className' | 'children'> & {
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
  'aria-invalid'?: AriaAttributes['aria-invalid']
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
            className="size-9 rounded-md p-0 text-center align-middle text-base outline-none hover:bg-accent focus-visible:bg-accent data-[disabled]:pointer-events-none data-[disabled]:opacity-50 data-[inRange]:rounded-none data-[inRange]:bg-accent data-[outside]:text-muted-foreground data-[selected]:bg-primary data-[selected]:font-medium data-[selected]:text-primary-foreground data-[today]:font-semibold data-[unavailable]:text-muted-foreground"
          />
        )}
      </CalendarWeeks>
    </CalendarGrid>
  )
}

function DatePicker({
  mode,
  months,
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
    'min-h-11 w-full min-w-0 flex-1 rounded-sm border border-input bg-surface px-3 py-2 text-base text-foreground placeholder:text-muted-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-destructive',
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
          aria-invalid={ariaInvalid}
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
              aria-invalid={ariaInvalid}
              placeholder={endPlaceholder}
              className={inputClass}
            />
          </>
        ) : null}
        <DatePickerTrigger aria-label={triggerLabel} className={cn(buttonVariants({ variant: 'ghost', size: 'icon' }), 'shrink-0')}>
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
            <rect x="3" y="4" width="18" height="18" rx="2" />
            <path d="M16 2v4M8 2v4M3 10h18" />
          </svg>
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
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <path d="m15 18-6-6 6-6" />
            </svg>
          </CalendarPrevious>
          <CalendarHeading className="flex-1 text-center text-sm font-medium" />
          <CalendarNext aria-label={nextLabel} className={buttonVariants({ variant: 'ghost', size: 'icon' })}>
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <path d="m9 18 6-6-6-6" />
            </svg>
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
