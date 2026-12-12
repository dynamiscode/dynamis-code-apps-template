import type { ComponentProps } from 'react'
import { TextField } from '../lib/app-form'

export const passwordMismatchMessage = 'The passwords do not match.'

export function mismatchError(password: string, confirmation: string): string | undefined {
  return password && confirmation && password !== confirmation ? passwordMismatchMessage : undefined
}

type PasswordFieldProps = Omit<ComponentProps<typeof TextField>, 'type' | 'required' | 'autoComplete'>

/**
 * Shared new-password input: `type="password"`, `required`, and
 * `autoComplete="new-password"` are baked in (identical at every site);
 * label/help/error/id/class and HTML length attrs pass through. Length
 * validation is NOT baked in — each site passes its own validators to its
 * AppField (pw-reset counts characters, setup counts UTF-8 bytes), so
 * this component only guarantees the markup/attrs are identical.
 */
export function PasswordField(props: PasswordFieldProps) {
  return <TextField type="password" required autoComplete="new-password" {...props} />
}

/** Confirmation counterpart of PasswordField; same baked attrs, site picks label/id/attrs. */
export function PasswordConfirmField(props: PasswordFieldProps) {
  return <PasswordField {...props} />
}
