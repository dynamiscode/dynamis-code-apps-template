import { cva, type VariantProps } from 'class-variance-authority'
import { cloneElement, isValidElement, type ComponentProps, type CSSProperties, type ReactElement, type ReactNode } from 'react'
import { cn } from '../../lib/utils'

// Minimal local Slot (replaces the Radix Slot package, SDK-032): clones the single
// child, merging className/style, composing on* handlers child-first (parent
// skipped when the event is defaultPrevented), and merging refs.
function Slot({ children, className, style, ...slotProps }: ComponentProps<'button'> & { children?: ReactNode }) {
  const childCount = children == null ? 0 : Array.isArray(children) ? children.length : 1
  if (childCount !== 1 || !isValidElement(children)) {
    if (import.meta.env.DEV) console.error('Button: asChild expects a single React element child.')
    return null
  }
  const childProps = children.props as Record<string, unknown>
  const merged: Record<string, unknown> = { ...slotProps, ...childProps }
  if (className != null || childProps.className != null) merged.className = cn(className, childProps.className as string | undefined)
  if (style != null || childProps.style != null) merged.style = { ...style, ...(childProps.style as CSSProperties | undefined) }
  const slotRecord = slotProps as Record<string, unknown>
  for (const key of Object.keys(slotRecord)) {
    if (!/^on[A-Z]/.test(key)) continue
    const slotHandler = slotRecord[key]
    const childHandler = childProps[key]
    if (typeof slotHandler === 'function' && typeof childHandler === 'function') {
      merged[key] = (...args: unknown[]) => {
        const result = (childHandler as (...a: unknown[]) => unknown)(...args)
        const event = args[0] as { defaultPrevented?: boolean } | undefined
        if (!event || event.defaultPrevented !== true) (slotHandler as (...a: unknown[]) => unknown)(...args)
        return result
      }
    }
  }
  const childRef = childProps.ref ?? ('ref' in children ? children.ref : undefined)
  const slotRef = slotRecord.ref
  if ((slotRef != null || childRef != null) && typeof children.type !== 'symbol') {
    merged.ref = (node: unknown) => {
      for (const ref of [slotRef, childRef]) {
        if (typeof ref === 'function') (ref as (n: unknown) => void)(node)
        else if (ref != null && typeof ref === 'object' && 'current' in ref) ref.current = node
      }
    }
  }
  return cloneElement(children as ReactElement<Record<string, unknown>>, merged)
}

const buttonVariants = cva(
  'inline-flex items-center justify-center gap-2 rounded-sm text-sm font-semibold transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:pointer-events-none disabled:opacity-50',
  {
    variants: {
      variant: {
        default: 'bg-primary text-primary-foreground hover:brightness-90',
        destructive: 'bg-destructive text-destructive-foreground hover:brightness-90',
        outline: 'border border-primary bg-surface text-primary hover:bg-muted',
        secondary: 'bg-secondary text-secondary-foreground hover:brightness-90',
        ghost: 'text-primary hover:bg-muted',
      },
      size: {
        default: 'min-h-11 px-4 py-2',
        sm: 'min-h-9 px-3',
        lg: 'min-h-11 px-8 py-2',
        icon: 'size-11',
      },
    },
    defaultVariants: { variant: 'default', size: 'default' },
  },
)

function Button({ className, variant, size, asChild = false, ...props }: ComponentProps<'button'> & VariantProps<typeof buttonVariants> & { asChild?: boolean }) {
  const mergedClassName = cn(buttonVariants({ variant, size, className }))
  if (asChild) return <Slot data-slot="button" className={mergedClassName} {...props} />
  return <button data-slot="button" className={mergedClassName} {...props} />
}

export { Button, buttonVariants }
