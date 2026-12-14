import { useEffect, useState, type ChangeEvent, type ComponentProps, type Ref } from 'react'
import { Checkbox as CheckboxPrimitive, CheckboxIndicator, type CheckboxChangeOptions, type CheckedState } from '@ui-sdk/react/checkbox'
import { cn } from '../../lib/utils'

// Local API stays the native-input props callers already use; SDK state is
// bridged here once (SDK-034: SDK renders a real hidden input carrier, so
// name/value/required submit natively). `onChange` keeps its native
// ChangeEvent<HTMLInputElement> shape via a synthesized target.
// Pre-hydration (incl. no-JS) the visible control is a button that cannot
// be toggled and `id` lands on it, so a named instance renders a real
// named `<input type="checkbox">` until mount, then swaps to the SDK
// control — clicks and required-validation work either way.
type CheckboxProps = Omit<ComponentProps<'input'>, 'type' | 'defaultValue' | 'checked' | 'defaultChecked' | 'value' | 'ref'> & {
  checked?: CheckedState
  defaultChecked?: CheckedState
  value?: string
  ref?: Ref<HTMLButtonElement>
  onCheckedChange?: (checked: CheckedState, details: CheckboxChangeOptions) => void
}

function Checkbox({ className, id, checked, defaultChecked, value, name, required, disabled, onChange, onCheckedChange, ref, ...props }: CheckboxProps) {
  const [hydrated, setHydrated] = useState(false)
  useEffect(() => { setHydrated(true) }, [])
  if (!hydrated && name !== undefined) {
    return (
      <input
        type="checkbox"
        id={id}
        name={name}
        value={value ?? 'on'}
        required={required}
        disabled={disabled}
        {...(checked !== undefined ? { checked: checked === true } : { defaultChecked: defaultChecked === true })}
        onChange={(event) => { onCheckedChange?.(event.target.checked, { reason: 'press' }); onChange?.(event) }}
        className={cn('size-4 shrink-0 rounded-sm border border-input accent-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-destructive', className)}
        {...props}
      />
    )
  }
  return (
    <CheckboxPrimitive
      {...(props as ComponentProps<'button'>)}
      id={id}
      ref={ref}
      data-slot="checkbox"
      checked={checked}
      defaultChecked={defaultChecked}
      name={name}
      value={value}
      required={required}
      disabled={disabled}
      onCheckedChange={(next, details) => {
        onCheckedChange?.(next, details)
        if (onChange) {
          const target = { checked: next === true, value: value ?? 'on', name }
          onChange({ target, currentTarget: target } as ChangeEvent<HTMLInputElement>)
        }
      }}
      className={cn('inline-grid size-4 shrink-0 place-items-center rounded-sm border border-input bg-background text-primary-foreground transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-50 data-[checked]:border-primary data-[checked]:bg-primary data-[indeterminate]:border-primary data-[indeterminate]:bg-primary aria-invalid:border-destructive', className)}
    >
      <CheckboxIndicator className="grid place-items-center">
        {(state) => (state.indeterminate
          ? <svg aria-hidden="true" className="size-3" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3" strokeLinecap="round"><path d="M5 12h14" /></svg>
          : <svg aria-hidden="true" className="size-3" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round"><path d="M20 6 9 17l-5-5" /></svg>)}
      </CheckboxIndicator>
    </CheckboxPrimitive>
  )
}

export { Checkbox }
