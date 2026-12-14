import * as React from 'react'
import {
  PasswordInput as PasswordInputPrimitive,
  PasswordInputControl,
  PasswordInputToggle,
} from '@ui-sdk/react/password-input'
import { Eye, EyeOff } from 'lucide-react'
import { cn } from '../../lib/utils'
import { controlClass, disabledClass, errorClass, focusRingClass } from './class-names'

// Local API mirrors Input (native input props; `type` is managed by the SDK
// root from visibility state). Form attrs (name/value/required/disabled/
// readOnly/autoComplete/form) go on the SDK root; id/aria/className/onBlur
// go on the control. `onChange` keeps its native ChangeEvent<HTMLInputElement>
// shape via a synthesized target from the SDK's onValueChange (same bridge
// pattern as ui/checkbox.tsx for onCheckedChange, per SDK-034).
// `error?: boolean` is the primitive error layer, as in ui/input.tsx.
// `toggleLabel` names the show/hide toggle; callers supply locale copy
// (no default in the SDK — the English default here only matches the
// currently hardcoded-English password sites; ES callers must pass it).
type PasswordInputProps = Omit<
  React.ComponentProps<'input'>,
  'type' | 'value' | 'defaultValue' | 'ref'
> & {
  value?: string
  defaultValue?: string
  error?: boolean
  toggleLabel?: string
  ref?: React.Ref<HTMLInputElement>
}

function PasswordInput({
  className,
  id,
  name,
  form,
  value,
  defaultValue,
  required,
  disabled,
  readOnly,
  autoComplete,
  onChange,
  onValueChange,
  error,
  toggleLabel,
  ref,
  'aria-invalid': ariaInvalid,
  'aria-describedby': ariaDescribedBy,
  ...props
}: PasswordInputProps & { onValueChange?: (value: string) => void }) {
  return (
    <PasswordInputPrimitive
      className="relative"
      name={name}
      form={form}
      value={value}
      defaultValue={defaultValue}
      required={required}
      disabled={disabled}
      readOnly={readOnly}
      autoComplete={autoComplete}
      onValueChange={(next) => {
        onValueChange?.(next)
        if (onChange) {
          const target = { value: next, name, id }
          onChange({ target, currentTarget: target } as React.ChangeEvent<HTMLInputElement>)
        }
      }}
    >
      <PasswordInputControl
        {...props}
        ref={ref}
        id={id}
        aria-invalid={ariaInvalid ?? (error || undefined)}
        aria-describedby={ariaDescribedBy}
        className={cn(
          `min-h-10 w-full min-w-0 pointer-coarse:min-h-11 ${controlClass} placeholder:text-muted-foreground ${focusRingClass} ${disabledClass} md:text-sm`,
          'pr-10',
          error && errorClass,
          className,
        )}
      />
      <PasswordInputToggle
        // SDK computes toggle aria-controls from its root instance id, ignoring an explicit control id; a render-element prop overrides managed attrs.
        render={<button type="button" aria-controls={id} />}
        aria-label={toggleLabel ?? 'Show password'}
        className={cn(
          `absolute right-1 top-1/2 inline-flex size-8 -translate-y-1/2 items-center justify-center rounded-md text-muted-foreground transition-colors hover:text-foreground ${focusRingClass} ${disabledClass}`,
        )}
      >
        {(state) =>
          state.visible ? (
            <EyeOff aria-hidden="true" className="size-4" />
          ) : (
            <Eye aria-hidden="true" className="size-4" />
          )
        }
      </PasswordInputToggle>
    </PasswordInputPrimitive>
  )
}

export { PasswordInput }
export type { PasswordInputProps }
