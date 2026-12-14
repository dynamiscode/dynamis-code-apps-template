import type { ButtonHTMLAttributes, ComponentProps, ReactNode, SVGProps } from 'react'
import { Button as ShadcnButton } from './button'
import { Input as ShadcnInput } from './input'
import { Progress as SDKProgress, ProgressIndicator, ProgressTrack } from '@ui-sdk/react/progress'

type ButtonVariant = 'primary' | 'secondary' | 'danger' | 'quiet'

const buttonVariants = {
  primary: 'default',
  secondary: 'outline',
  danger: 'destructive',
  quiet: 'ghost',
} as const satisfies Record<ButtonVariant, 'default' | 'outline' | 'destructive' | 'ghost'>

export function Button({ variant = 'primary', loading = false, className = '', disabled, children, ...props }: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: ButtonVariant; loading?: boolean }) {
  return <ShadcnButton {...props} variant={buttonVariants[variant]} className={`atom-button atom-button--${variant} ${className}`} disabled={disabled || loading} aria-busy={loading || undefined}>
    {loading && <Icon name="loader" aria-hidden="true" className="atom-spinner" />}{children}
  </ShadcnButton>
}

export function Link({ className = '', ...props }: ComponentProps<'a'>) {
  return <a {...props} className={`atom-link underline ${className}`} />
}

export function Label({ className = '', ...props }: ComponentProps<'label'>) {
  return <label {...props} className={`atom-label ${className}`} />
}

export function Input({ className = '', 'aria-invalid': invalid, ...props }: ComponentProps<'input'>) {
  return <ShadcnInput {...props} aria-invalid={invalid || undefined} className={`atom-control ${invalid ? 'atom-control--invalid' : ''} ${className}`} />
}

export function Checkbox({ className = '', ...props }: ComponentProps<'input'>) {
  return <input {...props} type="checkbox" className={`atom-check atom-checkbox ${className}`} />
}

export function Radio({ className = '', ...props }: ComponentProps<'input'>) {
  return <input {...props} type="radio" className={`atom-check atom-radio ${className}`} />
}

export function Switch({ className = '', ...props }: ComponentProps<'input'>) {
  return <input {...props} type="checkbox" role="switch" className={`atom-switch ${className}`} />
}

export function FieldError({ className = '', ...props }: ComponentProps<'p'>) {
  return <p {...props} role="alert" className={`atom-field-error ${className}`} />
}

type BadgeTone = 'neutral' | 'priority' | 'overdue' | 'success'

export function Badge({ tone = 'neutral', className = '', ...props }: ComponentProps<'span'> & { tone?: BadgeTone }) {
  return <span {...props} className={`inline-flex items-center atom-badge atom-badge--${tone} ${className}`} />
}

type AlertTone = 'info' | 'success' | 'warning' | 'error'

export function Alert({ tone = 'info', className = '', ...props }: ComponentProps<'div'> & { tone?: AlertTone }) {
  return <div {...props} role="alert" className={`atom-alert atom-alert--${tone} ${className}`} />
}

export function Skeleton({ className = '', ...props }: ComponentProps<'div'>) {
  return <div {...props} aria-hidden="true" className={`atom-skeleton ${className}`} />
}

type ProgressProps = Omit<Parameters<typeof SDKProgress>[0], 'className' | 'children' | 'value' | 'max' | 'min' | 'defaultValue' | 'format' | 'locale' | 'getValueLabel' | 'debug'> & { className?: string; value?: number | string | null; max?: number | string }

export function Progress({ className = '', value, max, ...props }: ProgressProps) {
  const numericValue = value == null ? null : Number(value)
  const numericMax = max == null ? NaN : Number(max)
  return <SDKProgress {...props} value={numericValue != null && Number.isFinite(numericValue) ? numericValue : null} max={Number.isFinite(numericMax) && numericMax > 0 ? numericMax : 1} className={`atom-progress ${className}`}>
    <ProgressTrack className="atom-progress-track"><ProgressIndicator className="atom-progress-indicator" /></ProgressTrack>
  </SDKProgress>
}

type IconName = 'check' | 'alert' | 'arrow' | 'loader' | 'calendar' | 'search'
const iconPaths: Record<IconName, ReactNode> = {
  check: <path d="m5 12 4 4L19 6" />,
  alert: <><path d="M12 9v4" /><path d="M12 17h.01" /><path d="M10.3 3.9 2.5 17.4A2 2 0 0 0 4.2 20h15.6a2 2 0 0 0 1.7-2.6L13.7 3.9a2 2 0 0 0-3.4 0Z" /></>,
  arrow: <><path d="M5 12h14" /><path d="m12 5 7 7-7 7" /></>,
  loader: <><path d="M12 2v4" /><path d="m16.2 7.8 2.8-2.8" /><path d="M18 12h4" /><path d="m16.2 16.2 2.8 2.8" /><path d="M12 18v4" /><path d="m4.9 19.1 2.8-2.8" /><path d="M2 12h4" /><path d="m4.9 4.9 2.8 2.8" /></>,
  calendar: <><rect width="18" height="18" x="3" y="4" rx="2" /><path d="M16 2v4M8 2v4M3 10h18" /></>,
  search: <><circle cx="11" cy="11" r="8" /><path d="m21 21-4.3-4.3" /></>,
}

export function Icon({ name, ...props }: SVGProps<SVGSVGElement> & { name: IconName }) {
  return <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" focusable="false" {...props}>{iconPaths[name]}</svg>
}
