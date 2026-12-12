import type { ComponentProps } from 'react'
import { cn } from '../../lib/utils'

function NativeSelect({ className, ...props }: ComponentProps<'select'>) {
  return <select data-slot="native-select" className={cn('min-h-11 w-full rounded-sm border border-input bg-surface px-3 py-2 text-base text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-destructive', className)} {...props} />
}

export { NativeSelect }
