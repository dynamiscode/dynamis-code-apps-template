import {
  Radio as RadioPrimitive,
  RadioGroup as RadioGroupPrimitive,
  RadioIndicator,
} from '@ui-sdk/react/radio'
import { cn } from '../../lib/utils'
import { disabledClass, focusRingClass } from './class-names'

type RadioGroupProps = Omit<Parameters<typeof RadioGroupPrimitive>[0], 'className'> & { className?: string }
type RadioItemProps = Omit<Parameters<typeof RadioPrimitive>[0], 'className' | 'children'> & { className?: string }

function RadioGroup({ className, ...props }: RadioGroupProps) {
  return <RadioGroupPrimitive data-slot="radio-group" {...props} className={cn(className)} />
}

function Radio({ className, ...props }: RadioItemProps) {
  return (
    <RadioPrimitive data-slot="radio" {...props} className={cn(`inline-flex size-4.5 shrink-0 items-center justify-center rounded-full border border-input bg-surface text-primary transition-colors data-[checked]:border-primary ${focusRingClass} ${disabledClass}`, className)}>
      <RadioIndicator className="size-2 rounded-full bg-current" />
    </RadioPrimitive>
  )
}

export { Radio, RadioGroup }
