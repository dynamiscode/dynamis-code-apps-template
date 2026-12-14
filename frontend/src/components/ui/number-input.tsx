import * as React from 'react'
import {
  NumberInput as NumberInputPrimitive,
  NumberInputControl,
  NumberInputDecrement,
  NumberInputGroup,
  NumberInputIncrement,
} from '@ui-sdk/react/number-input'
import { Minus, Plus } from 'lucide-react'
import { cn } from '../../lib/utils'
import { controlClass, errorClass } from './class-names'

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
// group (the visible field box). `error` is the primitive layer only
// (aria-invalid + error border); field-level messages stay with
// app-form's FieldChrome.
type NumberInputProps = Omit<Parameters<typeof NumberInputPrimitive>[0], 'className' | 'children' | 'id'> & {
  id?: string
  className?: string
  error?: boolean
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
  'inline-flex size-9 shrink-0 items-center justify-center self-center rounded-sm text-muted-foreground outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-not-allowed disabled:opacity-40 data-[disabled]:opacity-40 pointer-coarse:size-11'

function NumberInput({
  id,
  className,
  error,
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
        aria-invalid={ariaInvalid ?? (error || undefined)}
        {...(value !== undefined ? { value: value ?? '' } : { defaultValue: defaultValue ?? '' })}
        onChange={onValueChange ? (event) => onValueChange(event.target.value === '' ? null : Number(event.target.value), { reason: 'input-change', source: 'keyboard', cancel: () => {}, canceled: false }) : undefined}
        className={cn(
          `min-h-10 w-full min-w-0 pointer-coarse:min-h-11 ${controlClass} px-2 py-2 text-base outline-none placeholder:text-muted-foreground disabled:cursor-not-allowed disabled:text-muted-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 md:text-sm`,
          error && errorClass,
          className,
        )}
      />
    )
  }
  return (
    <NumberInputPrimitive data-slot="number-input" name={name} value={value} defaultValue={defaultValue} onValueChange={onValueChange} form={form} required={required} disabled={disabled} readOnly={readOnly} min={min} max={max} step={step} {...props}>
      <NumberInputGroup
        className={cn(
          `flex min-h-10 w-full min-w-0 items-center gap-1 pointer-coarse:min-h-11 ${controlClass} px-1 py-0 focus-within:border-primary focus-within:ring-2 focus-within:ring-ring focus-within:ring-offset-2 data-[disabled]:bg-muted data-[disabled]:text-muted-foreground md:text-sm`,
          error && errorClass,
          className,
        )}
      >
        <NumberInputDecrement
          // SDK computes stepper aria-controls from its root instance id, ignoring an explicit control id; a render-element prop overrides managed attrs.
          render={<button type="button" aria-controls={id} />}
          aria-label={decrementLabel}
          className={stepperClass}
        >
          <Minus aria-hidden="true" className="size-4" />
        </NumberInputDecrement>
        <NumberInputControl
          ref={ref}
          id={id}
          placeholder={placeholder}
          aria-label={ariaLabel}
          aria-labelledby={ariaLabelledBy}
          aria-describedby={ariaDescribedBy}
          aria-invalid={ariaInvalid ?? (error || undefined)}
          className="min-w-0 flex-1 bg-transparent px-2 py-2 text-base outline-none placeholder:text-muted-foreground disabled:cursor-not-allowed disabled:text-muted-foreground md:text-sm"
        />
        <NumberInputIncrement
          render={<button type="button" aria-controls={id} />}
          aria-label={incrementLabel}
          className={stepperClass}
        >
          <Plus aria-hidden="true" className="size-4" />
        </NumberInputIncrement>
      </NumberInputGroup>
    </NumberInputPrimitive>
  )
}

export { NumberInput }
export type { NumberInputProps }
