import * as React from 'react'
import { Textarea as TextareaPrimitive } from '@ui-sdk/react/textarea'
import { cn } from '../../lib/utils'
import { controlClass, disabledClass, errorClass, focusRingClass } from './class-names'

// SDK Textarea renders a native <textarea> and, outside an SDK Field,
// preserves explicit id/name/value/aria props untouched (SDK-013 probe).
// Native `onSubmit` is omitted: SDK Textarea's onSubmit is a value-change
// shortcut hook with an incompatible signature, and no caller passes it.
type TextareaProps = Omit<React.ComponentProps<'textarea'>, 'onSubmit'> & { error?: boolean }

function Textarea({ className, error, 'aria-invalid': ariaInvalid, ...props }: TextareaProps) {
  return (
    <TextareaPrimitive
      {...(props as unknown as React.ComponentProps<typeof TextareaPrimitive>)}
      data-slot="textarea"
      aria-invalid={ariaInvalid ?? (error || undefined)}
      className={cn(`flex min-h-16 w-full ${controlClass} placeholder:text-muted-foreground ${focusRingClass} ${disabledClass} md:text-sm`, error && errorClass, className, props.hidden && 'hidden')}
    />
  )
}

export { Textarea }
export type { TextareaProps }
