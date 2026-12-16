import * as React from 'react'
import { cva, type VariantProps } from 'class-variance-authority'
import { cn } from '../../lib/utils'

const panelVariants = cva('flex flex-col rounded-lg border border-border bg-card shadow-card', {
  variants: {
    padding: {
      p5: 'p-5',
      p6: 'p-6',
    },
  },
  defaultVariants: { padding: 'p5' },
})

function Panel({ className, padding, ...props }: React.ComponentProps<'section'> & VariantProps<typeof panelVariants>) {
  return <section data-slot="panel" className={cn(panelVariants({ padding, className }))} {...props} />
}

export { Panel, panelVariants }
