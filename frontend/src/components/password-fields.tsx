import type { ComponentProps } from 'react'
import { PasswordField as SharedPasswordField } from '../lib/app-form'

export const passwordMismatchMessage = 'The passwords do not match.'

export function mismatchError(password: string, confirmation: string): string | undefined {
  return password && confirmation && password !== confirmation ? passwordMismatchMessage : undefined
}

type PasswordFieldProps = ComponentProps<typeof SharedPasswordField>

/**
 * Shared new-password input: the SDK-backed shared PasswordField from
 * lib/app-form (show/hide toggle; password type, `required`, and
 * `autoComplete="new-password"` by default); label/help/error/id/class and
 * HTML length attrs pass through. Length validation is NOT baked in —
 * each site passes its own validators to its AppField (pw-reset counts
 * characters, setup counts UTF-8 bytes), so this component only
 * guarantees the markup/attrs are identical. Pass `toggleLabel` for
 * non-English sites.
 */
export function PasswordField(props: PasswordFieldProps) {
  return <SharedPasswordField {...props} />
}

/** Confirmation counterpart of PasswordField; same baked attrs, site picks label/id/attrs. */
export function PasswordConfirmField(props: PasswordFieldProps) {
  return <PasswordField {...props} />
}
