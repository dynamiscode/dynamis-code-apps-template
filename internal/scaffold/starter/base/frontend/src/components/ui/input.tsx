import type { ComponentProps } from 'react'
import { Input as InputPrimitive, InputClear as InputClearPrimitive, InputGroup as InputGroupPrimitive } from '@ui-sdk/react/input'
import { cn } from '../../lib/utils'

// Mirrors frontend ui/input.tsx (SDK-014) with starter tokens; no `error`
// prop here (starter styling layer is aria-invalid only, per SDK-036 §2).
// Group carries the control chrome and neutralizes the inner input's;
// clear shows only while the input has text (SDK behavior). Callers
// supply the clear accessible name via `aria-label`.
function Input({ className, type, ...props }: ComponentProps<'input'>) {
  return (
    <InputPrimitive
      {...(props as unknown as ComponentProps<typeof InputPrimitive>)}
      type={type}
      data-slot="input"
      className={cn('flex min-h-11 w-full rounded-sm border border-input bg-surface px-3 py-2 text-base text-foreground placeholder:text-muted-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-destructive', className)}
    />
  )
}

function InputGroup({ className, ...props }: ComponentProps<'div'>) {
  return (
    <InputGroupPrimitive
      {...(props as unknown as ComponentProps<typeof InputGroupPrimitive>)}
      data-slot="input-group"
      className={cn('flex min-h-11 w-full min-w-0 items-center gap-1 rounded-sm border border-input bg-surface px-1 py-0 text-foreground focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-ring aria-invalid:border-destructive data-[disabled]:opacity-50 [&>[data-slot=input]]:min-w-0 [&>[data-slot=input]]:flex-1 [&>[data-slot=input]]:rounded-none [&>[data-slot=input]]:border-0 [&>[data-slot=input]]:bg-transparent [&>[data-slot=input]]:px-2 [&>[data-slot=input]]:focus-visible:outline-none', className)}
    />
  )
}

function InputClear({ className, children, ...props }: Omit<ComponentProps<'button'>, 'type'>) {
  return (
    <InputClearPrimitive
      {...(props as unknown as ComponentProps<typeof InputClearPrimitive>)}
      type="button"
      className={cn('inline-flex size-11 shrink-0 items-center justify-center self-center rounded-sm text-muted-foreground outline-none transition-colors hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring', className)}
    >
      {children ?? (
        <svg aria-hidden="true" className="size-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
          <path d="M18 6 6 18M6 6l12 12" />
        </svg>
      )}
    </InputClearPrimitive>
  )
}

export { Input, InputGroup, InputClear }
