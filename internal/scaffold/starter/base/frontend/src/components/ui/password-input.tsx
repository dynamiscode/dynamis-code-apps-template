import * as React from 'react'
import {
  PasswordInput as PasswordInputPrimitive,
  PasswordInputControl,
  PasswordInputToggle,
} from '@ui-sdk/react/password-input'
import { cn } from '../../lib/utils'

// Mirror of frontend ui/password-input.tsx (SDK-013) with starter tokens
// and inline SVG icons (starter has no lucide-react dep). No `error` prop
// here (starter styling layer is aria-invalid only, per SDK-036 §2); the
// caller-supplied `aria-invalid` passes through to the control.
//
// Local API mirrors starter Input (native input props; `type` is managed
// by the SDK root from visibility state). Form attrs (name/value/required/
// disabled/readOnly/autoComplete/form) go on the SDK root; id/aria/className/
// onBlur go on the control. `onChange` keeps its native
// ChangeEvent<HTMLInputElement> shape via a synthesized target from the
// SDK's onValueChange (same bridge pattern as ui/checkbox.tsx for
// onCheckedChange, per SDK-034). `toggleLabel` names the show/hide toggle;
// callers supply locale copy (no default in the SDK — the English default
// here only matches the currently hardcoded-English password sites; ES
// callers must pass it).
type PasswordInputProps = Omit<
  React.ComponentProps<'input'>,
  'type' | 'value' | 'defaultValue' | 'ref'
> & {
  value?: string
  defaultValue?: string
  toggleLabel?: string
  ref?: React.Ref<HTMLInputElement>
}

function EyeIcon() {
  return (
    <svg aria-hidden="true" className="size-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <path d="M2.062 12.348a1 1 0 0 1 0-.696 10.75 10.75 0 0 1 19.876 0 1 1 0 0 1 0 .696 10.75 10.75 0 0 1-19.876 0" />
      <circle cx="12" cy="12" r="3" />
    </svg>
  )
}

function EyeOffIcon() {
  return (
    <svg aria-hidden="true" className="size-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <path d="M10.733 5.076a10.744 10.744 0 0 1 11.205 6.575 1 1 0 0 1 0 .772 10.747 10.747 0 0 1-1.444 2.49" />
      <path d="M14.084 14.158a3 3 0 0 1-4.242-4.242" />
      <path d="M17.479 17.499a10.75 10.75 0 0 1-15.417-5.151 1 1 0 0 1 0-.772 10.67 10.67 0 0 1 5.217-5.212" />
      <path d="m2 2 20 20" />
    </svg>
  )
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
        aria-invalid={ariaInvalid}
        aria-describedby={ariaDescribedBy}
        className={cn(
          'min-h-11 w-full min-w-0 rounded-sm border border-input bg-surface px-3 py-2 pr-11 text-base text-foreground placeholder:text-muted-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-destructive',
          className,
        )}
      />
      <PasswordInputToggle
        // SDK computes toggle aria-controls from its root instance id, ignoring an explicit control id; a render-element prop overrides managed attrs.
        render={<button type="button" aria-controls={id} />}
        aria-label={toggleLabel ?? 'Show password'}
        className="absolute right-0.5 top-1/2 inline-flex size-11 -translate-y-1/2 items-center justify-center rounded-sm text-muted-foreground transition-colors hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      >
        {(state) => (state.visible ? <EyeOffIcon /> : <EyeIcon />)}
      </PasswordInputToggle>
    </PasswordInputPrimitive>
  )
}

export { PasswordInput }
export type { PasswordInputProps }
