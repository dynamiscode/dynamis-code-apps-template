import type { ComponentProps, ReactNode } from 'react'
import { createFormHook, createFormHookContexts, formOptions, useSelector } from '@tanstack/react-form'
import { Button } from '../components/ui/button'
import { Checkbox } from '../components/ui/checkbox'
import { Input } from '../components/ui/input'
import { NativeSelect } from '../components/ui/native-select'
import { Textarea } from '../components/ui/textarea'

const { fieldContext, useFieldContext, formContext, useFormContext } = createFormHookContexts()

/** Shared chrome class strings (DC-X14/X15/X16): exact bundles already used by raw sites. */
export const FIELD_CLASS = 'mt-1 min-h-11 w-full max-w-md'
export const LABEL_CLASS = 'block font-medium'
export const HELP_CLASS = 'text-sm opacity-80'
export const ERROR_CLASS = 'mt-1 text-sm text-destructive'

export function Label({ className, ...props }: React.ComponentProps<'label'>) {
  return <label className={className ?? LABEL_CLASS} {...props} />
}

function firstError(field: { state: { meta: { errors: readonly unknown[] } } }, external?: string | null): string | null {
  if (external) return external
  const meta = field.state.meta.errors?.[0]
  if (meta == null || meta === '') return null
  if (typeof meta === 'string') return meta
  if (typeof meta === 'object' && 'message' in meta && typeof meta.message === 'string' && meta.message !== '') return meta.message
  return String(meta)
}

function describedBy(helpId: string | undefined, errorId: string | null, extra?: string): string | undefined {
  const parts = [helpId, errorId, ...(extra?.split(/\s+/).filter(Boolean) ?? [])].filter(Boolean)
  const unique = [...new Set(parts)]
  return unique.length > 0 ? unique.join(' ') : undefined
}

interface FieldChromeProps {
  label?: ReactNode
  labelClassName?: string
  help?: ReactNode
  helpId?: string
  /** Render help before label/input (email password help sits above its label). */
  helpBeforeLabel?: boolean
  helpClassName?: string
  /** External (server) error; falls back to field meta errors. */
  error?: string | null
  errorClassName?: string
  /** DOM id. Defaults to field name; pass explicit id to keep existing aria targets. */
  id?: string
  /** HTML name posted no-JS. Defaults to field name; pass when it differs (snake_case). */
  name?: string
}

interface FieldChromeWiring {
  id: string
  name: string
  'aria-invalid': boolean | 'true' | 'false' | 'grammar' | 'spelling' | undefined
  'aria-describedby': string | undefined
}

interface FieldChromeComponentProps extends FieldChromeProps {
  field: { name: string; state: { meta: { errors: readonly unknown[] } } }
  /** Caller aria-invalid from rest props; overridden to true when a message shows. */
  ariaInvalid?: FieldChromeWiring['aria-invalid']
  /** Caller aria-describedby from rest props; merged after help/error ids. */
  ariaDescribedBy?: string
  /** Checkbox mode: label wraps control + label text; help/error follow. */
  wrapLabel?: boolean
  wrapperClassName?: string
  children: (wiring: FieldChromeWiring) => ReactNode
}

/**
 * Internal shared chrome for TextField/NativeSelectField/TextareaField/CheckboxField:
 * resolves id/name, help/error ids, aria-invalid and aria-describedby, and renders
 * label/help/error nodes around (or, for checkboxes, wrapping) the control.
 */
function FieldChrome({ field, label, labelClassName, help, helpId, helpBeforeLabel, helpClassName, error, errorClassName, id: idProp, name: nameProp, ariaInvalid, ariaDescribedBy, wrapLabel, wrapperClassName, children }: FieldChromeComponentProps) {
  const id = idProp ?? field.name
  const message = firstError(field, error)
  const errorId = message ? `${id}-error` : null
  const resolvedHelpId = help ? (helpId ?? `${id}-help`) : undefined
  const helpNode = help ? <p id={resolvedHelpId} className={helpClassName}>{help}</p> : null
  const errorNode = message ? <p id={errorId!} className={errorClassName}>{message}</p> : null
  const wiring: FieldChromeWiring = {
    id,
    name: nameProp ?? field.name,
    'aria-invalid': message ? true : ariaInvalid,
    'aria-describedby': describedBy(resolvedHelpId, errorId, ariaDescribedBy),
  }
  if (wrapLabel) {
    return (
      <>
        <label htmlFor={id} className={wrapperClassName}>{children(wiring)}{label}</label>
        {helpNode}
        {errorNode}
      </>
    )
  }
  return (
    <>
      {helpBeforeLabel ? helpNode : null}
      {label ? <label htmlFor={id} className={labelClassName}>{label}</label> : null}
      {children(wiring)}
      {!helpBeforeLabel ? helpNode : null}
      {errorNode}
    </>
  )
}

type TextFieldProps = FieldChromeProps &
  Omit<ComponentProps<'input'>, 'id' | 'name' | 'value' | 'onChange' | 'onBlur' | 'defaultValue'>

function TextField({ label, labelClassName = 'mt-4 block font-medium', help, helpId, helpBeforeLabel, helpClassName = 'mt-3 max-w-xl text-sm opacity-80', error, errorClassName = 'mt-1 text-sm text-destructive', id: idProp, name: nameProp, className, ...props }: TextFieldProps) {
  const field = useFieldContext<string>()
  return (
    <FieldChrome field={field} label={label} labelClassName={labelClassName} help={help} helpId={helpId} helpBeforeLabel={helpBeforeLabel} helpClassName={helpClassName} error={error} errorClassName={errorClassName} id={idProp} name={nameProp} ariaInvalid={props['aria-invalid']} ariaDescribedBy={props['aria-describedby']}>
      {({ id, name, 'aria-invalid': ariaInvalid, 'aria-describedby': ariaDescribedBy }) => (
        <Input
          {...props}
          id={id}
          name={name}
          value={field.state.value ?? ''}
          onChange={(event) => field.handleChange(event.target.value)}
          onBlur={field.handleBlur}
          aria-invalid={ariaInvalid}
          aria-describedby={ariaDescribedBy}
          className={className}
        />
      )}
    </FieldChrome>
  )
}

type NativeSelectFieldProps = FieldChromeProps &
  Omit<ComponentProps<'select'>, 'id' | 'name' | 'value' | 'onChange' | 'onBlur' | 'defaultValue'> & { children: ReactNode }

function NativeSelectField({ label, labelClassName = 'mt-4 block font-medium', help, helpId, helpBeforeLabel, helpClassName = 'mt-3 max-w-xl text-sm opacity-80', error, errorClassName = 'mt-1 text-sm text-destructive', id: idProp, name: nameProp, className, children, ...props }: NativeSelectFieldProps) {
  const field = useFieldContext<string>()
  return (
    <FieldChrome field={field} label={label} labelClassName={labelClassName} help={help} helpId={helpId} helpBeforeLabel={helpBeforeLabel} helpClassName={helpClassName} error={error} errorClassName={errorClassName} id={idProp} name={nameProp} ariaInvalid={props['aria-invalid']} ariaDescribedBy={props['aria-describedby']}>
      {({ id, name, 'aria-invalid': ariaInvalid, 'aria-describedby': ariaDescribedBy }) => (
        <NativeSelect
          {...props}
          id={id}
          name={name}
          value={field.state.value ?? ''}
          onChange={(event) => field.handleChange(event.target.value)}
          onBlur={field.handleBlur}
          aria-invalid={ariaInvalid}
          aria-describedby={ariaDescribedBy}
          className={className}
        >
          {children}
        </NativeSelect>
      )}
    </FieldChrome>
  )
}

type TextareaFieldProps = FieldChromeProps &
  Omit<ComponentProps<'textarea'>, 'id' | 'name' | 'value' | 'onChange' | 'onBlur' | 'defaultValue'>

function TextareaField({ label, labelClassName = 'mt-4 block font-medium', help, helpId, helpBeforeLabel, helpClassName = 'mt-3 max-w-xl text-sm opacity-80', error, errorClassName = 'mt-1 text-sm text-destructive', id: idProp, name: nameProp, className, ...props }: TextareaFieldProps) {
  const field = useFieldContext<string>()
  return (
    <FieldChrome field={field} label={label} labelClassName={labelClassName} help={help} helpId={helpId} helpBeforeLabel={helpBeforeLabel} helpClassName={helpClassName} error={error} errorClassName={errorClassName} id={idProp} name={nameProp} ariaInvalid={props['aria-invalid']} ariaDescribedBy={props['aria-describedby']}>
      {({ id, name, 'aria-invalid': ariaInvalid, 'aria-describedby': ariaDescribedBy }) => (
        <Textarea
          {...props}
          id={id}
          name={name}
          value={field.state.value ?? ''}
          onChange={(event) => field.handleChange(event.target.value)}
          onBlur={field.handleBlur}
          aria-invalid={ariaInvalid}
          aria-describedby={ariaDescribedBy}
          className={className}
        />
      )}
    </FieldChrome>
  )
}

type CheckboxFieldProps = Omit<FieldChromeProps, 'labelClassName' | 'helpBeforeLabel'> &
  Omit<ComponentProps<'input'>, 'id' | 'name' | 'value' | 'checked' | 'onChange' | 'onBlur' | 'type'> & {
    wrapperClassName?: string
    /** HTML value. With an array field value this toggles membership of `value`. */
    value?: string
  }

function CheckboxField({ label, help, helpId, helpClassName = 'mt-1 text-sm opacity-80', error, errorClassName = 'mt-1 text-sm text-destructive', id: idProp, name: nameProp, className, wrapperClassName = 'flex min-h-11 items-center gap-2', value, ...props }: CheckboxFieldProps) {
  const field = useFieldContext<unknown>()
  const current = field.state.value
  const checked = Array.isArray(current) ? (value != null && current.includes(value)) : Boolean(current)
  return (
    <FieldChrome field={field} label={label} help={help} helpId={helpId} helpClassName={helpClassName} error={error} errorClassName={errorClassName} id={idProp} name={nameProp} ariaInvalid={props['aria-invalid']} ariaDescribedBy={props['aria-describedby']} wrapLabel wrapperClassName={wrapperClassName}>
      {({ id, name, 'aria-invalid': ariaInvalid, 'aria-describedby': ariaDescribedBy }) => (
        <Checkbox
          {...props}
          id={id}
          name={name}
          value={value}
          checked={checked}
          onChange={(event) => {
            if (Array.isArray(current) && value != null) {
              field.handleChange(event.target.checked ? [...current, value] : current.filter((item) => item !== value))
            } else {
              field.handleChange(event.target.checked)
            }
          }}
          onBlur={field.handleBlur}
          aria-invalid={ariaInvalid}
          aria-describedby={ariaDescribedBy}
          className={className}
        />
      )}
    </FieldChrome>
  )
}

// Submit stays enabled in SSR (isSubmitting=false server-side); disabled only while a JS submit runs.
function SubmitButton({ children, pendingChildren, ...props }: ComponentProps<typeof Button> & { pendingChildren?: ReactNode }) {
  const form = useFormContext()
  const submitting = useSelector(form.store, (state) => state.isSubmitting)
  return (
    <Button {...props} type="submit" disabled={submitting || props.disabled}>
      {submitting && pendingChildren != null ? pendingChildren : children}
    </Button>
  )
}

export function CsrfHidden({ token }: { token: string | null | undefined }) {
  return <input type="hidden" name="csrf" value={token ?? ''} />
}

/**
 * Shared submit wiring for forms whose busy flag is page state keyed by row
 * ('create' or a row id): sets the key for the submit, always clears it.
 * csrf is not a form value; callers pass it to their server fn from closure
 * and keep the hidden csrf input for the no-JS native POST.
 */
export function busyFormOptions<TFormData>(args: {
  defaultValues: TFormData
  busyKey: string
  setBusy: (key: string | null) => void
  onSubmit: (value: TFormData) => Promise<void>
}) {
  return formOptions({
    defaultValues: args.defaultValues,
    onSubmit: async ({ value }) => {
      args.setBusy(args.busyKey)
      try {
        await args.onSubmit(value)
      } finally {
        // Clear only if still our key: callers pass a React Dispatch or a
        // guard wrapper that forwards the action verbatim to one, so the
        // functional updater runs against current state (and a blocked
        // concurrent submit's wrapper drops the call entirely).
        ;(args.setBusy as (action: string | null | ((prev: string | null) => string | null)) => void)(
          (prev) => (prev === args.busyKey ? null : prev),
        )
      }
    },
  })
}

/**
 * Map a mutation problem to display text: the label for its code when the
 * caller's map has one, else the caller's fallback (problem detail or a
 * generic failure label). Status needs no branch here: 401 is redirected
 * by submitMutation before any problem text is shown.
 */
export function showProblem(
  problem: { code?: string } | null | undefined,
  labelsByCode: Record<string, string>,
  fallback: string,
): string {
  const code = problem?.code
  return (code ? labelsByCode[code] : undefined) ?? fallback
}

export interface ProblemRule {
  code?: string
  status?: number
  message: string
}

/**
 * Side-effecting sibling of showProblem for route-local showProblem(code,
 * status[, fields]) chains: resolves the display text (code map, then
 * status map, then fallback; or the first matching ordered rule when
 * rules are given, for sites whose branches interleave code and status),
 * calls setError with it, builds field errors from fieldMap and hands
 * them to setFieldErrors, fires onMatch for the matched entry, and —
 * when on401 is given and nothing matched a 401 — runs it instead of
 * setError (silent signed-out handling) and returns null. A matched
 * fieldErrorCodes code resolves to the first field error present, else
 * its mapped message. Returns the message shown, or null on the 401 path.
 */
export function applyProblem<F extends Record<string, string>>(args: {
  problem: { code?: string; fields?: Record<string, string> } | null | undefined
  status: number
  codeMap?: Record<string, string>
  statusMap?: Record<number, string>
  rules?: ProblemRule[]
  fieldErrorCodes?: string[]
  fieldMap?: Record<string, string>
  setFieldErrors?: (errors: F) => void
  fallback: string
  setError: (message: string) => void
  on401?: () => void
  onMatch?: (match: { code?: string; status: number; message: string }) => void
}): string | null {
  const code = args.problem?.code
  const fieldErrors: Record<string, string> = {}
  if (args.fieldMap) {
    for (const [field, label] of Object.entries(args.fieldMap)) {
      if (args.problem?.fields?.[field]) fieldErrors[field] = label
    }
  }
  args.setFieldErrors?.(fieldErrors as F)
  const firstFieldError = Object.values(fieldErrors)[0]

  let message: string | undefined
  if (args.rules) {
    const rule = args.rules.find(
      (entry) =>
        (entry.code === undefined || entry.code === code) &&
        (entry.status === undefined || entry.status === args.status),
    )
    if (rule) {
      message =
        rule.code !== undefined && args.fieldErrorCodes?.includes(rule.code)
          ? (firstFieldError ?? rule.message)
          : rule.message
    }
  } else if (code && args.fieldErrorCodes?.includes(code)) {
    message = firstFieldError ?? args.codeMap?.[code] ?? args.fallback
  } else if (code && args.codeMap?.[code]) {
    message = args.codeMap[code]
  } else if (args.statusMap?.[args.status]) {
    message = args.statusMap[args.status]
  }

  if (message === undefined && args.status === 401 && args.on401) {
    args.on401()
    return null
  }
  const matched = message !== undefined
  message ??= args.fallback
  if (matched) args.onMatch?.({ code, status: args.status, message })
  args.setError(message)
  return message
}

export interface MutationOutcomeLike<T, P> {
  status: number
  result: T | null
  problem: P | null
}

/**
 * Shared mutation-submit skeleton: await the server fn (callers close over
 * their csrf and body), redirect to login on 401, show mapped problem text,
 * run the caller's success side effects, and show failureText on throw.
 * Success means "no problem" unless isSuccess says otherwise (tokens also
 * require status 200 with a result). onThrow, when passed, runs in the
 * catch before failureText is shown, so callers can undo success-branch
 * side effects when onSuccess (or anything else in the try) throws.
 * When setBusy is passed it is cleared
 * unconditionally in finally, matching the per-file busy flags it replaces;
 * busyKey only sets it up front (row forms set their own key before calling).
 * Returns whether the success branch ran.
 */
export async function submitMutation<T, P extends { code?: string; detail?: string; fields?: Record<string, string> }>(args: {
  fn: () => Promise<MutationOutcomeLike<T, P>>
  busyKey?: string
  setBusy?: (key: string | null) => void
  setError: (message: string) => void
  problemText: (problem: P | null, status: number) => string
  failureText: string
  loginReturnTo?: string
  isSuccess?: (outcome: MutationOutcomeLike<T, P>) => boolean
  onSuccess?: (result: T | null, outcome: MutationOutcomeLike<T, P>) => Promise<void> | void
  onProblem?: (problem: P | null, status: number) => Promise<void> | void
  onThrow?: () => void
}): Promise<boolean> {
  if (args.setBusy && args.busyKey !== undefined) args.setBusy(args.busyKey)
  try {
    const outcome = await args.fn()
    if (outcome.status === 401) {
      if (args.loginReturnTo !== undefined) {
        window.location.href = `/login?return_to=${encodeURIComponent(args.loginReturnTo)}`
      }
      return false
    }
    const success = args.isSuccess ? args.isSuccess(outcome) : !outcome.problem
    if (success) {
      await args.onSuccess?.(outcome.result, outcome)
      return true
    }
    args.setError(args.problemText(outcome.problem, outcome.status))
    await args.onProblem?.(outcome.problem, outcome.status)
    return false
  } catch {
    args.onThrow?.()
    args.setError(args.failureText)
    return false
  } finally {
    args.setBusy?.(null)
  }
}

export const { useAppForm } = createFormHook({
  fieldContext,
  formContext,
  fieldComponents: { TextField, NativeSelectField, TextareaField, CheckboxField },
  formComponents: { SubmitButton },
})

export { SubmitButton, TextField, NativeSelectField, TextareaField, CheckboxField }
