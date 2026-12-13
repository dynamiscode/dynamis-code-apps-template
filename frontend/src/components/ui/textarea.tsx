import * as React from 'react'
import { cn } from '../../lib/utils'
import { controlClass, disabledClass, errorClass, focusRingClass } from './class-names'

function Textarea({ className, error, ...props }: React.ComponentProps<'textarea'> & { error?: boolean }) {
  return <textarea data-slot="textarea" aria-invalid={error || undefined} className={cn(`flex min-h-16 w-full ${controlClass} placeholder:text-muted-foreground ${focusRingClass} ${disabledClass} md:text-sm`, error && errorClass, className, props.hidden && 'hidden')} {...props} />
}

export { Textarea }
