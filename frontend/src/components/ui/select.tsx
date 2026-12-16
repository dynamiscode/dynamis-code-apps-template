import * as React from 'react'
import {
  Select as SelectPrimitive,
  SelectContent,
  SelectGroup,
  SelectGroupLabel,
  SelectItem,
  SelectItemIndicator,
  SelectSeparator,
  SelectTrigger,
  SelectValue,
  type ListData,
  type SelectProps as SDKSelectProps,
} from '@ui-sdk/react/select'
import { Check, ChevronDown } from 'lucide-react'
import { cn } from '../../lib/utils'
import { controlClass, disabledClass, errorClass, focusRingClass } from './class-names'

export type { ListData }

// ComponentProps<typeof SelectPrimitive> collapses the generic SDK component to {};
// name the single-select SDK props directly so value/name/onValueChange type-check.
type SelectProps = Omit<
  // SDKSelectProps unions the multiple/single value shapes; Extract keeps
  // only the single-select branch so value/onValueChange stay scalar (and
  // give call-site handlers a contextual type).
  Extract<SDKSelectProps<string, false>, { multiple?: false }>,
  'children' | 'items' | 'multiple'
> & {
  /** Options as data; kept on the SDK root so the trigger label renders before the list opens (incl. SSR). */
  items: ListData
  /** Primitive error layer: sets aria-invalid + error border unless caller overrides aria-invalid. */
  error?: boolean
  /** Trigger props (the visible control, like a native select's root element). */
  id?: string
  className?: string
  contentClassName?: string
  'aria-label'?: string
  'aria-labelledby'?: string
  'aria-describedby'?: string
  'aria-invalid'?: React.AriaAttributes['aria-invalid']
  onBlur?: React.FocusEventHandler<HTMLButtonElement>
  ref?: React.Ref<HTMLButtonElement>
}

function itemContent(valueLabel: { value: string; label: string; disabled?: boolean }) {
  return (
    <SelectItem
      key={valueLabel.value}
      value={valueLabel.value}
      disabled={valueLabel.disabled}
      className="flex cursor-pointer items-center gap-2 rounded-sm px-2 py-2 text-base outline-none data-[highlighted]:bg-accent data-[highlighted]:text-accent-foreground data-[selected]:font-medium data-[disabled]:pointer-events-none data-[disabled]:opacity-50 md:text-sm"
    >
      <span className="min-w-0 flex-1 truncate">{valueLabel.label}</span>
      <SelectItemIndicator>
        <Check size={16} aria-hidden="true" className="shrink-0" />
      </SelectItemIndicator>
    </SelectItem>
  )
}

function renderItems(items: ListData): React.ReactNode {
  return items.map((entry, index) => {
    if (typeof entry === 'string') return itemContent({ value: entry, label: entry })
    if ('value' in entry) return itemContent(entry)
    if (entry.type === 'separator') {
      return <SelectSeparator key={`separator-${index}`} className="my-1 h-px bg-border" />
    }
    return (
      <SelectGroup key={`group-${entry.label ?? index}`}>
        {entry.label ? (
          <SelectGroupLabel className="px-2 py-1.5 text-sm font-medium text-muted-foreground">
            {entry.label}
          </SelectGroupLabel>
        ) : null}
        {entry.items.map((item) =>
          typeof item === 'string' ? itemContent({ value: item, label: item }) : itemContent(item),
        )}
      </SelectGroup>
    )
  })
}

function Select({
  items,
  error,
  id,
  className,
  contentClassName,
  'aria-label': ariaLabel,
  'aria-labelledby': ariaLabelledBy,
  'aria-describedby': ariaDescribedBy,
  'aria-invalid': ariaInvalid,
  onBlur,
  ref,
  ...props
}: SelectProps) {
  return (
    <SelectPrimitive {...(props as unknown as SDKSelectProps<string, false>)} items={items}>
      <SelectTrigger
        ref={ref}
        id={id}
        onBlur={onBlur}
        aria-label={ariaLabel}
        aria-labelledby={ariaLabelledBy}
        aria-describedby={ariaDescribedBy}
        aria-invalid={ariaInvalid ?? (error || undefined)}
        className={cn(
          `flex min-h-10 w-full min-w-0 items-center justify-between gap-2 pointer-coarse:min-h-11 ${controlClass} ${focusRingClass} ${disabledClass} text-left md:text-sm`,
          error && errorClass,
          className,
        )}
      >
        <SelectValue className="min-w-0 truncate" />
        <ChevronDown size={16} aria-hidden="true" className="shrink-0 opacity-60" />
      </SelectTrigger>
      <SelectContent
        className={cn(
          'z-50 max-h-[min(20rem,var(--available-height,20rem))] min-w-[min(100%,var(--anchor-width,10rem))] overflow-y-auto rounded-md border border-border bg-surface-raised p-1 text-foreground shadow-pop',
          contentClassName,
        )}
      >
        {renderItems(items)}
      </SelectContent>
    </SelectPrimitive>
  )
}

export { Select }
export type { SelectProps }
