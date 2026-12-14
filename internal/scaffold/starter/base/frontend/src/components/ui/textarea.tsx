import type { ComponentProps } from 'react'
import { Textarea as TextareaPrimitive } from '@ui-sdk/react/textarea'
import { cn } from '../../lib/utils'

// Mirrors frontend ui/textarea.tsx (SDK Textarea behind native props; no
// `error` prop in starter, per SDK-036 §2). Native `onSubmit` omitted:
// SDK Textarea's onSubmit is a value-change shortcut hook (SDK-013).
type TextareaProps = Omit<ComponentProps<'textarea'>, 'onSubmit'>

function Textarea({ className, ...props }: TextareaProps) {
  return (
    <TextareaPrimitive
      {...(props as unknown as ComponentProps<typeof TextareaPrimitive>)}
      data-slot="textarea"
      className={cn('flex min-h-16 w-full rounded-sm border border-input bg-surface px-3 py-2 text-base text-foreground placeholder:text-muted-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-destructive', className)}
    />
  )
}

export { Textarea }
export type { TextareaProps }
