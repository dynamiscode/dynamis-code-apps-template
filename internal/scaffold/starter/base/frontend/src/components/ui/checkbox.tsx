import type { ChangeEvent, ComponentProps, Ref } from 'react'
import { Checkbox as CheckboxPrimitive, CheckboxIndicator, type CheckboxChangeOptions, type CheckedState } from '@ui-sdk/react/checkbox'
import { cn } from '../../lib/utils'

// Local API stays the native-input props callers already use; SDK state is
// bridged here once (SDK-034: SDK renders a real hidden input carrier, so
// name/value/required submit natively). `onChange` keeps its native
// ChangeEvent<HTMLInputElement> shape via a synthesized target.
type CheckboxProps = Omit<ComponentProps<'input'>, 'type' | 'defaultValue' | 'checked' | 'defaultChecked' | 'value' | 'ref'> & {
  checked?: CheckedState
  defaultChecked?: CheckedState
  value?: string
  ref?: Ref<HTMLButtonElement>
  onCheckedChange?: (checked: CheckedState, details: CheckboxChangeOptions) => void
}

function Checkbox({ className, checked, defaultChecked, value, name, onChange, onCheckedChange, ref, ...props }: CheckboxProps) {
  return (
    <CheckboxPrimitive
      {...(props as ComponentProps<'button'>)}
      ref={ref}
      data-slot="checkbox"
      checked={checked}
      defaultChecked={defaultChecked}
      name={name}
      value={value}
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
