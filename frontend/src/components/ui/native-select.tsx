import * as React from 'react'
import { cn } from '../../lib/utils'
import { controlClass, disabledClass, focusRingClass } from './class-names'

function NativeSelect({ className, ...props }: React.ComponentProps<'select'>) {
  return <select data-slot="native-select" className={cn(`min-h-11 w-full min-w-0 ${controlClass} ${focusRingClass} ${disabledClass} md:text-sm`, className)} {...props} />
}

export { NativeSelect }
