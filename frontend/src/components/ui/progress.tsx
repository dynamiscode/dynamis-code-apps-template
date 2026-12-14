import {
  Progress as ProgressPrimitive,
  ProgressIndicator as ProgressIndicatorPrimitive,
  ProgressTrack as ProgressTrackPrimitive,
} from '@ui-sdk/react/progress'
import { cn } from '../../lib/utils'

// Frontend equivalent of the starter atoms Progress (SDK-023): SDK parts
// composed here so callers pass only value/max. No Label/Value parts —
// the caller names the bar (visible text or aria-label) as with the
// native element this replaces. Omitted/null value stays indeterminate
// (SDK default max 100; there is no native-<progress> legacy API here).
type ProgressProps = Omit<
  Parameters<typeof ProgressPrimitive>[0],
  'className' | 'children' | 'value' | 'max' | 'min' | 'defaultValue' | 'format' | 'locale' | 'getValueLabel' | 'debug'
> & {
  className?: string
  value?: number | null
  max?: number
}

function Progress({ className, value, max, ...props }: ProgressProps) {
  return (
    <ProgressPrimitive
      {...props}
      value={value ?? null}
      max={max}
      data-slot="progress"
      className={cn('block w-full', className)}
    >
      <ProgressTrackPrimitive
        data-slot="progress-track"
        className="h-2.5 overflow-hidden rounded-full bg-muted"
      >
        <ProgressIndicatorPrimitive
          data-slot="progress-indicator"
          className="h-full rounded-full bg-primary transition-[width] duration-fast ease-standard"
        />
      </ProgressTrackPrimitive>
    </ProgressPrimitive>
  )
}

export { Progress }
export type { ProgressProps }
