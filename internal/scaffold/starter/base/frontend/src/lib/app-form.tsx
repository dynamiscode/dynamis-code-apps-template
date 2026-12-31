import type { ComponentProps, ReactNode, Ref } from 'react'
import { useState } from 'react'
import { flushSync } from 'react-dom'
import { Collapsible } from '../components/ui/collapsible'
import { createFormHook, createFormHookContexts, formOptions, useSelector } from '@tanstack/react-form'
import { FieldDescription, FieldError } from '@ui-sdk/react/field'
import { Button } from '../components/ui/button'
import { Checkbox } from '../components/ui/checkbox'
import { Input } from '../components/ui/input'
import { Label as SdkLabel } from '../components/ui/label'
import { NumberInput, type NumberInputProps } from '../components/ui/number-input'
import { PasswordInput } from '../components/ui/password-input'
import { Combobox, type ComboboxProps } from '../components/ui/combobox'
import { Select, type SelectProps } from '../components/ui/select'
import { Textarea } from '../components/ui/textarea'
import { TimeInput, type TimeInputProps } from '../components/ui/time-input'
import { DateInput, type DateInputProps } from '../components/ui/date-input'
import { controlClass, disabledClass, focusRingClass } from '../components/ui/class-names'

const { fieldContext, useFieldContext, formContext, useFormContext } = createFormHookContexts()

/** Shared chrome class strings (DC-X14/X15/X16): exact bundles already used by raw sites. */
export const FIELD_CLASS = 'mt-1 min-h-11 w-full max-w-md'
const nativeControlClass = `${controlClass} ${focusRingClass} ${disabledClass} user-invalid:border-destructive user-invalid:focus-visible:ring-destructive`
export const NATIVE_FIELD_CLASS = `${FIELD_CLASS} ${nativeControlClass}`
export const LABEL_CLASS = 'block font-medium'
export const HELP_CLASS = 'text-sm opacity-80'
export const ERROR_CLASS = 'mt-1 text-sm text-destructive'

export function OptionalSection({ summary, defaultOpen = false, className, children }: {
  summary: ReactNode
  defaultOpen?: boolean
  className?: string
  children: ReactNode
}) {
  const [open, setOpen] = useState(defaultOpen)
  return (
    <Collapsible
      className={className}
      trigger={summary}
      keepMounted
      open={open}
      onOpenChange={setOpen}
      onInvalidCapture={() => {
        // Reveal the control before the browser focuses the first invalid field.
        if (!open) flushSync(() => setOpen(true))
      }}
    >
      {children}
    </Collapsible>
  )
}

export function Label({ className, ...props }: React.ComponentProps<'label'>) {
  return <SdkLabel className={className ?? LABEL_CLASS} {...props} />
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
  /** Form field name. Defaults to field name; pass when it differs (snake_case). */
  name?: string
}

interface FieldChromeWiring {
  id: string
  name: string
  'aria-invalid': boolean | 'true' | 'false' | 'grammar' | 'spelling' | undefined
  'aria-describedby': string | undefined
  /** Set only for group-root controls (SDK Date/Time inputs render role="group", not labelable): the label element's id, for aria-labelledby. */
  'aria-labelledby': string | undefined
}

interface FieldChromeComponentProps extends FieldChromeProps {
  field: { name: string; state: { meta: { errors: readonly unknown[] } } }
  /** Caller aria-invalid from rest props; overridden to true when a message shows. */
  ariaInvalid?: FieldChromeWiring['aria-invalid']
  /** Caller aria-describedby from rest props; merged after help/error ids. */
  ariaDescribedBy?: string
  /** Checkbox mode: label wraps control + label text; help/error follow. */
  wrapLabel?: boolean
  /** Group-root control: label takes an id and no htmlFor; wiring carries aria-labelledby for the control root. */
  groupLabel?: boolean
  wrapperClassName?: string
  children: (wiring: FieldChromeWiring) => ReactNode
}

/**
 * Internal shared chrome for TextField/SelectField/TextareaField/CheckboxField:
 * resolves id/name, help/error ids, aria-invalid and aria-describedby, and renders
 * label/help/error nodes around (or, for checkboxes, wrapping) the control.
 */
function FieldChrome({ field, label, labelClassName, help, helpId, helpBeforeLabel, helpClassName, error, errorClassName, id: idProp, name: nameProp, ariaInvalid, ariaDescribedBy, wrapLabel, groupLabel, wrapperClassName, children }: FieldChromeComponentProps) {
  const id = idProp ?? field.name
  const labelId = groupLabel && label ? `${id}-label` : undefined
  const message = firstError(field, error)
  const errorId = message ? `${id}-error` : null
  const resolvedHelpId = help ? (helpId ?? `${id}-help`) : undefined
  const helpNode = help ? <FieldDescription id={resolvedHelpId} className={helpClassName}>{help}</FieldDescription> : null
  const errorNode = message ? <FieldError match id={errorId!} className={errorClassName} render={<p />}>{message}</FieldError> : null
  const wiring: FieldChromeWiring = {
    id,
    name: nameProp ?? field.name,
    'aria-invalid': message ? true : ariaInvalid,
    'aria-describedby': describedBy(resolvedHelpId, errorId, ariaDescribedBy),
    'aria-labelledby': labelId,
  }
  if (wrapLabel) {
    return (
      <>
        <Label htmlFor={id} className={wrapperClassName}>{children(wiring)}{label}</Label>
        {helpNode}
        {errorNode}
      </>
    )
  }
  return (
    <>
      {helpBeforeLabel ? helpNode : null}
      {label ? <Label htmlFor={labelId ? undefined : id} id={labelId} className={labelClassName}>{label}</Label> : null}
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

type SelectFieldProps = FieldChromeProps &
  Omit<SelectProps, 'id' | 'name' | 'value' | 'defaultValue' | 'onValueChange' | 'onChange' | 'error' | 'ref'> & {
    /** Forwarded to the SDK trigger button (ui/select ref), e.g. focus-on-error. */
    ref?: Ref<HTMLButtonElement>
  }

/**
 * Shared SDK-select field: FieldChrome wiring (label/help/error, id/name,
 * aria-invalid/describedby) onto ui Select. Null clear maps to '' so the
 * TanStack field stays string-typed (SDK-034). Primitive `error` is replaced
 * by the field-level string `error` from FieldChromeProps.
 */
function SelectField({ label, labelClassName = 'mt-4 block font-medium', help, helpId, helpBeforeLabel, helpClassName = 'mt-3 max-w-xl text-sm opacity-80', error, errorClassName = 'mt-1 text-sm text-destructive', id: idProp, name: nameProp, className, items, ref, ...props }: SelectFieldProps) {
  const field = useFieldContext<string>()
  return (
    <FieldChrome field={field} label={label} labelClassName={labelClassName} help={help} helpId={helpId} helpBeforeLabel={helpBeforeLabel} helpClassName={helpClassName} error={error} errorClassName={errorClassName} id={idProp} name={nameProp} ariaInvalid={props['aria-invalid']} ariaDescribedBy={props['aria-describedby']}>
      {({ id, name, 'aria-invalid': ariaInvalid, 'aria-describedby': ariaDescribedBy }) => (
        <Select
          {...props}
          items={items}
          ref={ref}
          id={id}
          name={name}
          value={field.state.value ?? ''}
          onValueChange={(next: string | string[] | null) => field.handleChange(typeof next === 'string' ? next : '')}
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

/** Native select for WebMCP-driven forms: tool preparation sets a visible named control, but the SDK select's named control is hidden. */
function NativeSelectField({ label, labelClassName = 'mt-4 block font-medium', help, helpId, helpBeforeLabel, helpClassName = 'mt-3 max-w-xl text-sm opacity-80', error, errorClassName = 'mt-1 text-sm text-destructive', id: idProp, name: nameProp, className, children, ...props }: NativeSelectFieldProps) {
  const field = useFieldContext<string>()
  return (
    <FieldChrome field={field} label={label} labelClassName={labelClassName} help={help} helpId={helpId} helpBeforeLabel={helpBeforeLabel} helpClassName={helpClassName} error={error} errorClassName={errorClassName} id={idProp} name={nameProp} ariaInvalid={props['aria-invalid']} ariaDescribedBy={props['aria-describedby']}>
      {({ id, name, 'aria-invalid': ariaInvalid, 'aria-describedby': ariaDescribedBy }) => (
        <select
          {...props}
          id={id}
          name={name}
          value={field.state.value ?? ''}
          onChange={(event) => field.handleChange(event.target.value)}
          onBlur={field.handleBlur}
          aria-invalid={ariaInvalid}
          aria-describedby={ariaDescribedBy}
          className={`${nativeControlClass} ${className ?? ''}`}
        >
          {children}
        </select>
      )}
    </FieldChrome>
  )
}

type ComboboxFieldProps = FieldChromeProps &
  Omit<ComboboxProps, 'id' | 'name' | 'value' | 'defaultValue' | 'onValueChange' | 'onChange' | 'error' | 'ref'> & {
    /** Forwarded to the SDK combobox input (ui Combobox ref). */
    ref?: Ref<HTMLInputElement>
  }

/**
 * Shared SDK-combobox field (SDK-110): FieldChrome wiring onto ui Combobox
 * for long/searchable option lists (members, tokens, clients, currencies).
 * Null clear maps to '' so the TanStack field stays string-typed
 * (SelectField precedent). Unregistered like SelectField.
 */
function ComboboxField({ label, labelClassName = 'mt-4 block font-medium', help, helpId, helpBeforeLabel, helpClassName = 'mt-3 max-w-xl text-sm opacity-80', error, errorClassName = 'mt-1 text-sm text-destructive', id: idProp, name: nameProp, className, items, loader, loaderOptions, ref, ...props }: ComboboxFieldProps) {
  const field = useFieldContext<string>()
  return (
    <FieldChrome field={field} label={label} labelClassName={labelClassName} help={help} helpId={helpId} helpBeforeLabel={helpBeforeLabel} helpClassName={helpClassName} error={error} errorClassName={errorClassName} id={idProp} name={nameProp} ariaInvalid={props['aria-invalid']} ariaDescribedBy={props['aria-describedby']}>
      {({ id, name, 'aria-invalid': ariaInvalid, 'aria-describedby': ariaDescribedBy }) => (
        <Combobox
          {...props}
          items={items}
          loader={loader}
          loaderOptions={loaderOptions}
          ref={ref}
          id={id}
          name={name}
          value={field.state.value ?? ''}
          onValueChange={(next: string | string[] | null) => field.handleChange(typeof next === 'string' ? next : '')}
          onBlur={field.handleBlur}
          aria-invalid={ariaInvalid}
          aria-describedby={ariaDescribedBy}
          className={className}
        />
      )}
    </FieldChrome>
  )
}

type NumberFieldProps = FieldChromeProps &
  Omit<NumberInputProps, 'id' | 'name' | 'value' | 'defaultValue' | 'onValueChange' | 'error' | 'ref'> & {
    /** Forwarded to the SDK text control (ui NumberInput ref). */
    ref?: NumberInputProps['ref']
  }

/**
 * Shared SDK number-input field: FieldChrome wiring onto ui NumberInput.
 * The TanStack field stays string-typed (duration_minutes etc. parse as
 * strings at submit): '' maps to null, onValueChange maps back with
 * String(next) (SDK-034 null mapping, SelectField precedent). Primitive
 * `error` is replaced by the field-level string `error`. Unregistered
 * like PasswordField (registering would break hand-written field types);
 * callers render it inside AppField instead of form.NumberField.
 */
function NumberField({ label, labelClassName = 'mt-4 block font-medium', help, helpId, helpBeforeLabel, helpClassName = 'mt-3 max-w-xl text-sm opacity-80', error, errorClassName = 'mt-1 text-sm text-destructive', id: idProp, name: nameProp, className, ref, ...props }: NumberFieldProps) {
  const field = useFieldContext<string>()
  const raw = field.state.value ?? ''
  const numeric = raw === '' ? null : Number(raw)
  return (
    <FieldChrome field={field} label={label} labelClassName={labelClassName} help={help} helpId={helpId} helpBeforeLabel={helpBeforeLabel} helpClassName={helpClassName} error={error} errorClassName={errorClassName} id={idProp} name={nameProp} ariaInvalid={props['aria-invalid']} ariaDescribedBy={props['aria-describedby']}>
      {({ id, name, 'aria-invalid': ariaInvalid, 'aria-describedby': ariaDescribedBy }) => (
        <NumberInput
          {...props}
          ref={ref}
          id={id}
          name={name}
          value={numeric !== null && Number.isFinite(numeric) ? numeric : null}
          onValueChange={(next: number | null) => field.handleChange(next === null ? '' : String(next))}
          onBlur={field.handleBlur}
          aria-invalid={ariaInvalid}
          aria-describedby={ariaDescribedBy}
          className={className}
        />
      )}
    </FieldChrome>
  )
}

type TimeFieldProps = FieldChromeProps &
  Omit<TimeInputProps, 'id' | 'name' | 'value' | 'defaultValue' | 'onValueChange' | 'error' | 'ref'> & {
    /** Forwarded to the SDK time control (ui TimeInput ref). */
    ref?: TimeInputProps['ref']
  }

/**
 * Shared SDK time-input field: FieldChrome wiring onto ui TimeInput.
 * The TanStack field stays string-typed ("HH:MM"): '' maps to null,
 * onValueChange null (emptied) maps back to '' (SDK-034, NumberField
 * precedent) — a type mapping, not a carrier bridge. Registered in
 * useAppForm (SDK-109): callers may use field.TimeField or render the
 * exported component inside AppField.
 */
function TimeField({ label, labelClassName = 'mt-4 block font-medium', help, helpId, helpBeforeLabel, helpClassName = 'mt-3 max-w-xl text-sm opacity-80', error, errorClassName = 'mt-1 text-sm text-destructive', id: idProp, name: nameProp, className, ref, ...props }: TimeFieldProps) {
  const field = useFieldContext<string>()
  const raw = field.state.value ?? ''
  return (
    <FieldChrome field={field} groupLabel label={label} labelClassName={labelClassName} help={help} helpId={helpId} helpBeforeLabel={helpBeforeLabel} helpClassName={helpClassName} error={error} errorClassName={errorClassName} id={idProp} name={nameProp} ariaInvalid={props['aria-invalid']} ariaDescribedBy={props['aria-describedby']}>
      {({ id, name, 'aria-invalid': ariaInvalid, 'aria-describedby': ariaDescribedBy, 'aria-labelledby': ariaLabelledBy }) => (
        <TimeInput
          {...props}
          ref={ref}
          id={id}
          name={name}
          value={raw === '' ? null : raw}
          onValueChange={(next: string | null) => field.handleChange(next ?? '')}
          onBlur={field.handleBlur}
          aria-invalid={ariaInvalid}
          aria-describedby={ariaDescribedBy}
          aria-labelledby={props['aria-labelledby'] ?? ariaLabelledBy}
          className={className}
        />
      )}
    </FieldChrome>
  )
}

type DateFieldProps = FieldChromeProps &
  Omit<DateInputProps, 'id' | 'name' | 'value' | 'defaultValue' | 'onValueChange' | 'error' | 'ref'> & {
    /** Forwarded to the SDK date control (ui DateInput ref). */
    ref?: DateInputProps['ref']
  }

/**
 * Shared SDK date-input field: FieldChrome wiring onto ui DateInput.
 * The TanStack field stays string-typed (ISO date): '' maps to null,
 * onValueChange null (emptied) maps back to '' (SDK-034, TimeField
 * precedent) — a type mapping, not a carrier bridge. Unregistered
 * like NumberField (registering would break hand-written field types);
 * callers render it inside AppField instead of form.DateField.
 */
function DateField({ label, labelClassName = 'mt-4 block font-medium', help, helpId, helpBeforeLabel, helpClassName = 'mt-3 max-w-xl text-sm opacity-80', error, errorClassName = 'mt-1 text-sm text-destructive', id: idProp, name: nameProp, className, ref, ...props }: DateFieldProps) {
  const field = useFieldContext<string>()
  const raw = field.state.value ?? ''
  return (
    <FieldChrome field={field} groupLabel label={label} labelClassName={labelClassName} help={help} helpId={helpId} helpBeforeLabel={helpBeforeLabel} helpClassName={helpClassName} error={error} errorClassName={errorClassName} id={idProp} name={nameProp} ariaInvalid={props['aria-invalid']} ariaDescribedBy={props['aria-describedby']}>
      {({ id, name, 'aria-invalid': ariaInvalid, 'aria-describedby': ariaDescribedBy, 'aria-labelledby': ariaLabelledBy }) => (
        <DateInput
          {...props}
          ref={ref}
          id={id}
          name={name}
          value={raw === '' ? null : raw}
          onValueChange={(next: string | null) => field.handleChange(next ?? '')}
          onBlur={field.handleBlur}
          aria-invalid={ariaInvalid}
          aria-describedby={ariaDescribedBy}
          aria-labelledby={props['aria-labelledby'] ?? ariaLabelledBy}
          className={className}
        />
      )}
    </FieldChrome>
  )
}

type TextareaFieldProps = FieldChromeProps &
  // Native onSubmit omitted: SDK Textarea's onSubmit is an incompatible value-change hook (see ui/textarea.tsx).
  Omit<ComponentProps<'textarea'>, 'id' | 'name' | 'value' | 'onChange' | 'onBlur' | 'defaultValue' | 'onSubmit'>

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

type PasswordFieldProps = FieldChromeProps &
  Omit<ComponentProps<'input'>, 'id' | 'name' | 'value' | 'onChange' | 'onBlur' | 'defaultValue' | 'type' | 'ref'> & {
    /** Accessible name for the show/hide toggle; supply locale copy (wrapper defaults to English). */
    toggleLabel?: string
    /** Defaults to true (new-password sites); pass false for optional current-password or blank-keeps-existing secrets. */
    required?: boolean
    /** Defaults to 'new-password'; pass 'current-password' for sign-in/reauthentication sites. */
    autoComplete?: string
  }

/**
 * Shared password/secret field: SDK PasswordInput (show/hide toggle) via FieldChrome,
 * defaulting to `required` + `autoComplete="new-password"` like the former
 * TextField-based PasswordField in components/password-fields.tsx. Current-password
 * and optional-secret sites (SDK-061) override `required`/`autoComplete`. Length
 * validation stays per-site (TanStack validators), as before.
 */
function PasswordField({ label, labelClassName = 'mt-4 block font-medium', help, helpId, helpBeforeLabel, helpClassName = 'mt-3 max-w-xl text-sm opacity-80', error, errorClassName = 'mt-1 text-sm text-destructive', id: idProp, name: nameProp, className, toggleLabel, required = true, autoComplete = 'new-password', ...props }: PasswordFieldProps) {
  const field = useFieldContext<string>()
  return (
    <FieldChrome field={field} label={label} labelClassName={labelClassName} help={help} helpId={helpId} helpBeforeLabel={helpBeforeLabel} helpClassName={helpClassName} error={error} errorClassName={errorClassName} id={idProp} name={nameProp} ariaInvalid={props['aria-invalid']} ariaDescribedBy={props['aria-describedby']}>
      {({ id, name, 'aria-invalid': ariaInvalid, 'aria-describedby': ariaDescribedBy }) => (
        <PasswordInput
          {...props}
          toggleLabel={toggleLabel}
          required={required}
          autoComplete={autoComplete}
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
  Omit<ComponentProps<'input'>, 'id' | 'name' | 'value' | 'checked' | 'onChange' | 'onBlur' | 'type' | 'ref'> & {
    wrapperClassName?: string
    /** HTML value. With an array field value this toggles membership of `value`. */
    value?: string
    /** Forwarded to the SDK checkbox button (ui/checkbox ref), e.g. deletion-confirm focus. */
    ref?: Ref<HTMLButtonElement>
  }

function CheckboxField({ label, help, helpId, helpClassName = 'mt-1 text-sm opacity-80', error, errorClassName = 'mt-1 text-sm text-destructive', id: idProp, name: nameProp, className, wrapperClassName = 'flex min-h-11 items-center gap-2', value, ref, ...props }: CheckboxFieldProps) {
  const field = useFieldContext<unknown>()
  const current = field.state.value
  const checked = Array.isArray(current) ? (value != null && current.includes(value)) : Boolean(current)
  return (
    <FieldChrome field={field} label={label} help={help} helpId={helpId} helpClassName={helpClassName} error={error} errorClassName={errorClassName} id={idProp} name={nameProp} ariaInvalid={props['aria-invalid']} ariaDescribedBy={props['aria-describedby']} wrapLabel wrapperClassName={wrapperClassName}>
      {({ id, name, 'aria-invalid': ariaInvalid, 'aria-describedby': ariaDescribedBy }) => (
        <Checkbox
          {...props}
          ref={ref}
          id={id}
          name={name}
          value={value}
          checked={checked}
          onCheckedChange={(next) => {
            if (Array.isArray(current) && value != null) {
              field.handleChange(next === true ? [...current, value] : current.filter((item) => item !== value))
            } else {
              field.handleChange(next === true)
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


/**
 * Shared submit wiring for forms whose busy flag is page state keyed by row
 * ('create' or a row id): sets the key for the submit, always clears it.
 * csrf is not a form value; callers pass it to their server fn from closure.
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
  // SelectField/ComboboxField/NumberField/PasswordField/DateField intentionally unregistered: registering them would break hand-written field-component types (catalog PriceForm). Callers render the exported components inside AppField instead. TimeField is registered (SDK-109; scheduling hours form is its caller) — PriceForm's hand-written map carries it for type parity.
  fieldComponents: { TextField, TextareaField, CheckboxField, TimeField },
  formComponents: { SubmitButton },
})

export { SubmitButton, TextField, TextareaField, CheckboxField, PasswordField, SelectField, NativeSelectField, ComboboxField, NumberField, TimeField, DateField }
