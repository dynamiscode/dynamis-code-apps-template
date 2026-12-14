import * as React from 'react'
import { Input as InputPrimitive, InputClear as InputClearPrimitive, InputGroup as InputGroupPrimitive } from '@ui-sdk/react/input'
import { X } from 'lucide-react'
import { cn } from '../../lib/utils'
import { controlClass, disabledClass, errorClass, focusRingClass } from './class-names'

// SDK Input renders a native <input> and, outside an SDK Field, preserves
// explicit id/name/value/aria props untouched (SDK-013 probe). Local API
// (incl. primitive `error?: boolean` layer) stays as callers already use it.
type InputProps = React.ComponentProps<'input'> & { error?: boolean }

function Input({ className, type, error, 'aria-invalid': ariaInvalid, ...props }: InputProps) {
  return (
    <InputPrimitive
      {...(props as unknown as React.ComponentProps<typeof InputPrimitive>)}
      type={type}
      data-slot="input"
      aria-invalid={ariaInvalid ?? (error || undefined)}
      className={cn(`min-h-10 w-full min-w-0 pointer-coarse:min-h-11 ${controlClass} placeholder:text-muted-foreground ${focusRingClass} ${disabledClass} md:text-sm`, error && errorClass, className)}
    />
  )
}

// SDK-014: group/clear for search-style fields. The group carries the
// control chrome (border, focus ring) and neutralizes the inner input's
// own chrome; the clear button renders only while the input has text,
// empties it and refocuses it (SDK behavior; also Escape-in-filled-input).
// Callers supply the clear button's accessible name via `aria-label`
// (locale copy stays at the call site, like Dialog's `closeLabel`).
type InputGroupProps = React.ComponentProps<'div'> & { error?: boolean }

function InputGroup({ className, error, ...props }: InputGroupProps) {
  return (
    <InputGroupPrimitive
      {...(props as unknown as React.ComponentProps<typeof InputGroupPrimitive>)}
      data-slot="input-group"
      className={cn(
        `flex min-h-10 w-full min-w-0 items-center gap-1 pointer-coarse:min-h-11 ${controlClass} px-1 py-0 focus-within:border-primary focus-within:ring-2 focus-within:ring-ring focus-within:ring-offset-2 data-[disabled]:bg-muted data-[disabled]:text-muted-foreground [&>[data-slot=input]]:min-w-0 [&>[data-slot=input]]:flex-1 [&>[data-slot=input]]:rounded-none [&>[data-slot=input]]:border-0 [&>[data-slot=input]]:bg-transparent [&>[data-slot=input]]:px-2 [&>[data-slot=input]]:focus-visible:ring-0 [&>[data-slot=input]]:focus-visible:ring-offset-0 md:text-sm`,
        error && errorClass,
        className,
      )}
    />
  )
}

type InputClearProps = Omit<React.ComponentProps<'button'>, 'type'>

function InputClear({ className, children, ...props }: InputClearProps) {
  return (
    <InputClearPrimitive
      {...(props as unknown as React.ComponentProps<typeof InputClearPrimitive>)}
      type="button"
      className={cn(
        'inline-flex size-9 shrink-0 items-center justify-center self-center rounded-sm text-muted-foreground outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring pointer-coarse:size-11',
        className,
      )}
    >
      {children ?? <X aria-hidden="true" className="size-4" />}
    </InputClearPrimitive>
  )
}

export { Input, InputGroup, InputClear }
export type { InputProps, InputGroupProps, InputClearProps }
