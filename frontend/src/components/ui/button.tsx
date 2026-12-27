import * as React from 'react'
import { cva, type VariantProps } from 'class-variance-authority'
import { cn } from '../../lib/utils'
import { focusRingClass } from './class-names'

const buttonVariants = cva(
  `inline-flex shrink-0 cursor-pointer items-center justify-center gap-2 rounded-md text-sm font-medium transition duration-instant ease-standard active:scale-[.98] focus-visible:outline-none ${focusRingClass} disabled:cursor-not-allowed disabled:saturate-50 aria-busy:cursor-wait`,
  {
    variants: {
      variant: {
        default: 'bg-primary text-primary-foreground hover:bg-primary/90',
        destructive: 'bg-destructive text-destructive-foreground hover:bg-destructive/90',
        outline: 'border border-border-strong bg-surface hover:bg-accent hover:text-accent-foreground',
        secondary: 'bg-accent text-accent-foreground hover:bg-accent/80',
        ghost: 'hover:bg-accent hover:text-accent-foreground',
        link: 'text-primary underline-offset-4 hover:underline',
      },
      size: {
        default: 'h-10 min-h-10 px-4 py-2 pointer-coarse:h-11 pointer-coarse:min-h-11',
        touch: 'h-11 min-h-11 px-4 py-2',
        sm: 'h-9 min-h-9 rounded-md px-3 pointer-coarse:h-11 pointer-coarse:min-h-11',
        lg: 'h-12 min-h-12 rounded-md px-8',
        icon: 'size-9 pointer-coarse:size-11',
      },
    },
    defaultVariants: { variant: 'default', size: 'default' },
  },
)

function Button({ className, variant, size, ...props }: React.ComponentProps<'button'> & VariantProps<typeof buttonVariants>) {
  return <button data-slot="button" className={cn(buttonVariants({ variant, size, className }))} {...props} />
}

export { Button, buttonVariants }
