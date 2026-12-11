import * as React from 'react'
import { cva, type VariantProps } from 'class-variance-authority'
import { cn } from '../../lib/utils'

const alertVariants = cva('relative w-full rounded-lg border px-4 py-3 text-sm', {
  variants: {
    variant: {
      default: 'border-input bg-background text-foreground',
      destructive: 'border-destructive bg-destructive/10 text-foreground',
      success: 'border-success bg-success/10 text-foreground',
      warning: 'border-warning bg-warning/10 text-foreground',
    },
  },
  defaultVariants: { variant: 'default' },
})

function Alert({ className, variant, ...props }: React.ComponentProps<'div'> & VariantProps<typeof alertVariants>) {
  return <div data-slot="alert" className={cn(alertVariants({ variant, className }))} {...props} />
}

export { Alert, alertVariants }
