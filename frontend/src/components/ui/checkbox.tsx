import * as React from 'react'
import { Checkbox as CheckboxPrimitive, CheckboxIndicator, type CheckboxChangeOptions, type CheckedState } from '@ui-sdk/react/checkbox'
import { Check, Minus } from 'lucide-react'
import { cn } from '../../lib/utils'
import { disabledClass, focusRingClass } from './class-names'

// Local API stays the native-input props callers already use; SDK state is
// bridged here once (SDK-034: SDK renders a real hidden input carrier, so
// name/value/required submit natively). `onChange` keeps its native
// ChangeEvent<HTMLInputElement> shape via a synthesized target.
type CheckboxProps = Omit<React.ComponentProps<'input'>, 'type' | 'defaultValue' | 'checked' | 'defaultChecked' | 'value' | 'ref'> & {
  checked?: CheckedState
  defaultChecked?: CheckedState
  value?: string
  ref?: React.Ref<HTMLButtonElement>
  onCheckedChange?: (checked: CheckedState, details: CheckboxChangeOptions) => void
}

function Checkbox({ className, checked, defaultChecked, value, name, onChange, onCheckedChange, ref, ...props }: CheckboxProps) {
  return (
    <CheckboxPrimitive
      {...(props as React.ComponentProps<'button'>)}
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
          onChange({ target, currentTarget: target } as React.ChangeEvent<HTMLInputElement>)
        }
      }}
      className={cn(`inline-grid size-4.5 shrink-0 place-items-center rounded-xs border border-input bg-background text-primary-foreground transition-colors ${focusRingClass} ${disabledClass} data-[checked]:border-primary data-[checked]:bg-primary data-[indeterminate]:border-primary data-[indeterminate]:bg-primary aria-invalid:border-destructive`, className)}
    >
      <CheckboxIndicator className="grid place-items-center">
        {(state) => (state.indeterminate
          ? <Minus aria-hidden="true" className="size-3.5" />
          : <Check aria-hidden="true" className="size-3.5" />)}
      </CheckboxIndicator>
    </CheckboxPrimitive>
  )
}

export { Checkbox }
