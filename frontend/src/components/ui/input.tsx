import * as React from 'react'
import { cn } from '../../lib/utils'
import { controlClass, disabledClass, errorClass, focusRingClass } from './class-names'

function Input({ className, type, error, ...props }: React.ComponentProps<'input'> & { error?: boolean }) {
  return <input type={type} data-slot="input" aria-invalid={error || undefined} className={cn(`min-h-10 w-full min-w-0 pointer-coarse:min-h-11 ${controlClass} placeholder:text-muted-foreground ${focusRingClass} ${disabledClass} md:text-sm`, error && errorClass, className)} {...props} />
}

export { Input }
