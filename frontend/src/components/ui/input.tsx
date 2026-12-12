import * as React from 'react'
import { cn } from '../../lib/utils'
import { controlClass, disabledClass, focusRingClass } from './class-names'

function Input({ className, type, ...props }: React.ComponentProps<'input'>) {
  return <input type={type} data-slot="input" className={cn(`min-h-11 w-full min-w-0 ${controlClass} placeholder:text-muted-foreground ${focusRingClass} ${disabledClass} md:text-sm`, className)} {...props} />
}

export { Input }
