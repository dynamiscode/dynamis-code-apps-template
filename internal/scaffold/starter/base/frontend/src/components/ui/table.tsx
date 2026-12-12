import type { ComponentProps } from 'react'
import { cn } from '../../lib/utils'

function Table({ className, ...props }: ComponentProps<'table'>) {
  return <table data-slot="table" className={cn('w-full text-sm [&_th]:p-3 [&_th]:text-left [&_th]:font-medium [&_td]:p-3 [&_tr]:border-b [&_tr]:border-border', className)} {...props} />
}

export { Table }
