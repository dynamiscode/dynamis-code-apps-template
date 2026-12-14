import * as React from 'react'
import {
  NumberInput as NumberInputPrimitive,
  NumberInputControl,
  NumberInputDecrement,
  NumberInputGroup,
  NumberInputIncrement,
} from '@ui-sdk/react/number-input'
import { cn } from '../../lib/utils'

// Mirror of frontend ui/number-input.tsx (SDK-021) with starter tokens
// and inline SVG icons (starter has no lucide-react dep). No `error` prop
// here (starter styling layer is aria-invalid only, per SDK-036 §2); the
// group box mirrors an invalid control's border via has-[aria-invalid].
//
// Caller-facing name for the SDK number input; the SDK sub-parts stay
// internal. `value`/`defaultValue` are numbers (null = empty) and
// `format`/`locale` pass through to the SDK root, which formats with
// `Intl.NumberFormat` in the given locale (page `lang` when omitted).
// `name`/`required` also pass through: after hydration the SDK root
// renders a hidden native input submitting the raw number (never the
// formatted text). Pre-hydration (incl. no-JS) that carrier would submit
// only the SSR value while the visible control is plain text, so a named
// instance renders a real named `<input type="number">` until mount, then
// swaps to the SDK control — the entered value posts either way.
// `incrementLabel`/`decrementLabel` are required with no default, like
// Dialog's `closeLabel`: the consumer supplies its locale text for the
// icon-only steppers. `id` lands on the text control (the labelled
// control), so `<label htmlFor>` focuses it. `className` styles the
// group (the visible field box).
type NumberInputProps = Omit<Parameters<typeof NumberInputPrimitive>[0], 'className' | 'children' | 'id'> & {
  id?: string
  className?: string
  placeholder?: string
  incrementLabel: string
  decrementLabel: string
  'aria-label'?: string
  'aria-labelledby'?: string
  'aria-describedby'?: string
  'aria-invalid'?: React.AriaAttributes['aria-invalid']
  ref?: React.Ref<HTMLInputElement>
}

const stepperClass =
  'inline-flex size-11 shrink-0 items-center justify-center self-center rounded-sm text-muted-foreground outline-none transition-colors hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-50 data-[disabled]:opacity-50'

function MinusIcon() {
  return (
    <svg aria-hidden="true" className="size-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
      <path d="M5 12h14" />
    </svg>
  )
}

function PlusIcon() {
  return (
    <svg aria-hidden="true" className="size-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
      <path d="M5 12h14" />
      <path d="M12 5v14" />
    </svg>
  )
}

function NumberInput({
  id,
  className,
  placeholder,
  incrementLabel,
  decrementLabel,
  name,
  value,
  defaultValue,
  onValueChange,
  form,
  required,
  disabled,
  readOnly,
  min,
  max,
  step,
  'aria-label': ariaLabel,
  'aria-labelledby': ariaLabelledBy,
  'aria-describedby': ariaDescribedBy,
  'aria-invalid': ariaInvalid,
  ref,
  ...props
}: NumberInputProps) {
  const [hydrated, setHydrated] = React.useState(false)
  React.useEffect(() => { setHydrated(true) }, [])
  if (!hydrated && name !== undefined) {
    return (
      <input
        type="number"
        id={id}
        name={name}
        form={form}
        required={required}
        disabled={disabled}
        readOnly={readOnly}
        min={min}
        max={max}
        step={step}
        placeholder={placeholder}
        aria-label={ariaLabel}
        aria-labelledby={ariaLabelledBy}
        aria-describedby={ariaDescribedBy}
        aria-invalid={ariaInvalid}
        {...(value !== undefined ? { value: value ?? '' } : { defaultValue: defaultValue ?? '' })}
        onChange={onValueChange ? (event) => onValueChange(event.target.value === '' ? null : Number(event.target.value), { reason: 'input-change', source: 'keyboard', cancel: () => {}, canceled: false }) : undefined}
        className={cn(
          'min-h-11 w-full min-w-0 rounded-sm border border-input bg-surface px-2 py-2 text-foreground outline-none placeholder:text-muted-foreground disabled:cursor-not-allowed disabled:opacity-50 focus:outline-2 focus:outline-offset-2 focus:outline-ring [aria-invalid="true"]:border-destructive',
          className,
        )}
      />
    )
  }
  return (
    <NumberInputPrimitive data-slot="number-input" name={name} value={value} defaultValue={defaultValue} onValueChange={onValueChange} form={form} required={required} disabled={disabled} readOnly={readOnly} min={min} max={max} step={step} {...props}>
      <NumberInputGroup
        className={cn(
          'flex min-h-11 w-full min-w-0 items-center gap-1 rounded-sm border border-input bg-surface px-1 py-0 text-foreground focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-ring has-[[aria-invalid="true"]]:border-destructive data-[disabled]:bg-muted data-[disabled]:opacity-50',
          className,
        )}
      >
        <NumberInputDecrement
          // SDK computes stepper aria-controls from its root instance id, ignoring an explicit control id; a render-element prop overrides managed attrs.
          render={<button type="button" aria-controls={id} />}
          aria-label={decrementLabel}
          className={stepperClass}
        >
          <MinusIcon />
        </NumberInputDecrement>
        <NumberInputControl
          ref={ref}
          id={id}
          placeholder={placeholder}
          aria-label={ariaLabel}
          aria-labelledby={ariaLabelledBy}
          aria-describedby={ariaDescribedBy}
          aria-invalid={ariaInvalid}
          className="min-w-0 flex-1 bg-transparent px-2 py-2 text-base outline-none placeholder:text-muted-foreground disabled:cursor-not-allowed disabled:opacity-50"
        />
        <NumberInputIncrement
          render={<button type="button" aria-controls={id} />}
          aria-label={incrementLabel}
          className={stepperClass}
        >
          <PlusIcon />
        </NumberInputIncrement>
      </NumberInputGroup>
    </NumberInputPrimitive>
  )
}

export { NumberInput }
export type { NumberInputProps }
