import * as React from 'react'
import { cn } from '../../lib/utils'
import { controlClass, disabledClass, focusRingClass } from './class-names'

function Textarea({ className, ...props }: React.ComponentProps<'textarea'>) {
  return <textarea data-slot="textarea" className={cn(`flex min-h-16 w-full ${controlClass} placeholder:text-muted-foreground ${focusRingClass} ${disabledClass} md:text-sm`, className, props.hidden && 'hidden')} {...props} />
}

export { Textarea }
