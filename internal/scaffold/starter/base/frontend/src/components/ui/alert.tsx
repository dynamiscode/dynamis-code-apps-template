import { cva, type VariantProps } from 'class-variance-authority'
import type { ComponentProps } from 'react'
import { cn } from '../../lib/utils'

const alertVariants = cva('relative flex w-full items-start gap-3 rounded-sm border p-4 text-sm', {
  variants: {
    variant: {
      default: 'border-border bg-background text-foreground',
      destructive: 'border-destructive bg-destructive/10 text-destructive',
      success: 'border-green-300 bg-green-100 text-green-900',
      warning: 'border-secondary bg-secondary/20 text-foreground',
    },
  },
  defaultVariants: { variant: 'default' },
})

function Alert({ className, variant, ...props }: ComponentProps<'div'> & VariantProps<typeof alertVariants>) {
  return <div data-slot="alert" className={cn(alertVariants({ variant }), className)} {...props} />
}

export { Alert, alertVariants }
