import * as React from 'react'
import { cva, type VariantProps } from 'class-variance-authority'
import { cn } from '../../lib/utils'
import { successVariantClass, warningVariantClass } from './class-names'

const alertVariants = cva('relative w-full rounded-lg border px-4 py-3 text-sm', {
  variants: {
    variant: {
      default: 'border-border-strong bg-surface text-foreground',
      destructive: 'border-destructive bg-destructive/10 text-foreground',
      success: successVariantClass,
      warning: warningVariantClass,
    },
  },
  defaultVariants: { variant: 'default' },
})

function Alert({ className, variant, ...props }: React.ComponentProps<'div'> & VariantProps<typeof alertVariants>) {
  return <div data-slot="alert" className={cn(alertVariants({ variant, className }))} {...props} />
}

export { Alert, alertVariants }
