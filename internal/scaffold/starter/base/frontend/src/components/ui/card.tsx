import type { ComponentProps } from 'react'
import { cn } from '../../lib/utils'

const cardClass = 'rounded-sm border border-border bg-background text-foreground shadow-sm'

function Card({ className, ...props }: ComponentProps<'div'>) {
  return <div data-slot="card" className={cn(cardClass, className)} {...props} />
}

function CardContent({ className, ...props }: ComponentProps<'div'>) {
  return <div data-slot="card-content" className={cn('p-6', className)} {...props} />
}

export { Card, CardContent, cardClass }
