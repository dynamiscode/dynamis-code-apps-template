import * as React from 'react'
import { cn } from '../../lib/utils'
import { controlClass, disabledClass, errorClass, focusRingClass } from './class-names'

function NativeSelect({ className, error, ...props }: React.ComponentProps<'select'> & { error?: boolean }) {
  return <select data-slot="native-select" aria-invalid={error || undefined} className={cn(`min-h-10 w-full min-w-0 pointer-coarse:min-h-11 ${controlClass} ${focusRingClass} ${disabledClass} md:text-sm`, error && errorClass, className)} {...props} />
}

export { NativeSelect }
