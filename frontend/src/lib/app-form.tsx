import type { ComponentProps, ReactNode } from 'react'
import { createFormHook, createFormHookContexts, formOptions, useSelector } from '@tanstack/react-form'
import { Button } from '../components/ui/button'
import { Checkbox } from '../components/ui/checkbox'
import { Input } from '../components/ui/input'
import { NativeSelect } from '../components/ui/native-select'

const { fieldContext, useFieldContext, formContext, useFormContext } = createFormHookContexts()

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

interface FieldChrome {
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

type TextFieldProps = FieldChrome &
  Omit<ComponentProps<'input'>, 'id' | 'name' | 'value' | 'onChange' | 'onBlur' | 'defaultValue'>

function TextField({ label, labelClassName = 'mt-4 block font-medium', help, helpId, helpBeforeLabel, helpClassName = 'mt-3 max-w-xl text-sm opacity-80', error, errorClassName = 'mt-1 text-sm text-destructive', id: idProp, name: nameProp, className, ...props }: TextFieldProps) {
  const field = useFieldContext<string>()
  const id = idProp ?? field.name
  const message = firstError(field, error)
  const errorId = message ? `${id}-error` : null
  const resolvedHelpId = help ? (helpId ?? `${id}-help`) : undefined
  const helpNode = help ? <p id={resolvedHelpId} className={helpClassName}>{help}</p> : null
  return (
    <>
      {helpBeforeLabel ? helpNode : null}
      {label ? <label htmlFor={id} className={labelClassName}>{label}</label> : null}
      <Input
        {...props}
        id={id}
        name={nameProp ?? field.name}
        value={field.state.value ?? ''}
        onChange={(event) => field.handleChange(event.target.value)}
        onBlur={field.handleBlur}
        aria-invalid={message ? true : props['aria-invalid']}
        aria-describedby={describedBy(resolvedHelpId, errorId, props['aria-describedby'])}
        className={className}
      />
      {!helpBeforeLabel ? helpNode : null}
      {message ? <p id={errorId!} className={errorClassName}>{message}</p> : null}
    </>
  )
}

type NativeSelectFieldProps = FieldChrome &
  Omit<ComponentProps<'select'>, 'id' | 'name' | 'value' | 'onChange' | 'onBlur' | 'defaultValue'> & { children: ReactNode }

function NativeSelectField({ label, labelClassName = 'mt-4 block font-medium', help, helpId, helpBeforeLabel, helpClassName = 'mt-3 max-w-xl text-sm opacity-80', error, errorClassName = 'mt-1 text-sm text-destructive', id: idProp, name: nameProp, className, children, ...props }: NativeSelectFieldProps) {
  const field = useFieldContext<string>()
  const id = idProp ?? field.name
  const message = firstError(field, error)
  const errorId = message ? `${id}-error` : null
  const resolvedHelpId = help ? (helpId ?? `${id}-help`) : undefined
  const helpNode = help ? <p id={resolvedHelpId} className={helpClassName}>{help}</p> : null
  return (
    <>
      {helpBeforeLabel ? helpNode : null}
      {label ? <label htmlFor={id} className={labelClassName}>{label}</label> : null}
      <NativeSelect
        {...props}
        id={id}
        name={nameProp ?? field.name}
        value={field.state.value ?? ''}
        onChange={(event) => field.handleChange(event.target.value)}
        onBlur={field.handleBlur}
        aria-invalid={message ? true : props['aria-invalid']}
        aria-describedby={describedBy(resolvedHelpId, errorId, props['aria-describedby'])}
        className={className}
      >
        {children}
      </NativeSelect>
      {!helpBeforeLabel ? helpNode : null}
      {message ? <p id={errorId!} className={errorClassName}>{message}</p> : null}
    </>
  )
}

type CheckboxFieldProps = Omit<FieldChrome, 'labelClassName' | 'helpBeforeLabel'> &
  Omit<ComponentProps<'input'>, 'id' | 'name' | 'value' | 'checked' | 'onChange' | 'onBlur' | 'type'> & {
    wrapperClassName?: string
    /** HTML value. With an array field value this toggles membership of `value`. */
    value?: string
  }

function CheckboxField({ label, help, helpId, helpClassName = 'mt-1 text-sm opacity-80', error, errorClassName = 'mt-1 text-sm text-destructive', id: idProp, name: nameProp, className, wrapperClassName = 'flex min-h-11 items-center gap-2', value, ...props }: CheckboxFieldProps) {
  const field = useFieldContext<unknown>()
  const id = idProp ?? field.name
  const message = firstError(field, error)
  const errorId = message ? `${id}-error` : null
  const current = field.state.value
  const checked = Array.isArray(current) ? (value != null && current.includes(value)) : Boolean(current)
  const resolvedHelpId = help ? (helpId ?? `${id}-help`) : undefined
  return (
    <>
      <label htmlFor={id} className={wrapperClassName}>
        <Checkbox
          {...props}
          id={id}
          name={nameProp ?? field.name}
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
          aria-invalid={message ? true : props['aria-invalid']}
          aria-describedby={describedBy(resolvedHelpId, errorId, props['aria-describedby'])}
          className={className}
        />
        {label}
      </label>
      {help ? <p id={resolvedHelpId} className={helpClassName}>{help}</p> : null}
      {message ? <p id={errorId!} className={errorClassName}>{message}</p> : null}
    </>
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
        args.setBusy(null)
      }
    },
  })
}

export const { useAppForm, withForm } = createFormHook({
  fieldContext,
  formContext,
  fieldComponents: { TextField, NativeSelectField, CheckboxField },
  formComponents: { SubmitButton },
})

export { SubmitButton, TextField, NativeSelectField, CheckboxField }
