import { alertVariants } from '../../../../components/ui/alert'
import { buttonVariants } from '../../../../components/ui/button'
import { Collapsible } from '../../../../components/ui/collapsible'
import { Input } from '../../../../components/ui/input'
import { Textarea } from '../../../../components/ui/textarea'
import { useEffect, useId, useRef, useState } from 'react'
import { useSelector } from '@tanstack/react-form'
import { applyProblem, busyFormOptions, useAppForm, FIELD_CLASS } from '../../../../lib/app-form'
import { createNewClient } from '../../../../server/client-new'
import { getRouteApi, useBlocker } from '@tanstack/react-router'
import { useLabels, type Locale } from '../../../../lib/locale'
import { useFormDraft, clearStringDraft } from '../../../../lib/form-draft'
import { goToLogin } from '../../../../lib/auth-redirects'
import { Dialog } from '../../../../components/ui/dialog'
import { formErrorClass, formFieldClass, formLabelClass } from '../../../../lib/table-classes'
import type { CreatedClient } from '../../../../server/private-ui-types'

// Same strings as clients/new.tsx (kept word for word in both locales),
// plus the dialog-only close label.
const LABELS: Record<Locale, {
  newClient: string; displayName: string; email: string; phone: string; notes: string;
  optional: string; advanced: string; create: string; cancel: string; saving: string;
  close: string; nameRequired: string; emailInvalid: string; invalid: string;
  capacity: string; capacityUncertain: string; forbidden: string; failure: string; draftRestored: string
}> = {
  en: {
    newClient: 'New client', displayName: 'Display name', email: 'Email', phone: 'Phone', notes: 'Notes', optional: '(optional)',
    advanced: 'Advanced', create: 'Create client', cancel: 'Cancel', saving: 'Saving…', close: 'Close',
    nameRequired: 'The display name is required.', emailInvalid: 'The email address is invalid.',
    invalid: 'The client values are invalid.',
    capacity: 'The shared client limit has been reached. Permanently delete an unneeded client or contact your workspace manager to change the limit.',
    capacityUncertain: 'Client capacity could not be checked. Try again or contact your workspace manager.',
    forbidden: 'You do not have permission to make this change.',
    failure: 'Something went wrong. Try again.',
    draftRestored: 'Session expired — your entry was restored.',
  },
  es: {
    newClient: 'Nuevo cliente', displayName: 'Nombre para mostrar', email: 'Correo electrónico', phone: 'Teléfono', notes: 'Notas', optional: '(opcional)',
    advanced: 'Opciones avanzadas', create: 'Crear cliente', cancel: 'Cancelar', saving: 'Guardando…', close: 'Cerrar',
    nameRequired: 'El nombre para mostrar es obligatorio.', emailInvalid: 'La dirección de correo electrónico no es válida.',
    invalid: 'Los valores del cliente no son válidos.',
    capacity: 'Se alcanzó el límite compartido de clientes. Elimina permanentemente un cliente que ya no necesites o consulta al gestor del espacio para cambiar el límite.',
    capacityUncertain: 'No se pudo comprobar la capacidad de clientes. Vuelve a intentarlo o consulta al gestor del espacio.',
    forbidden: 'No tienes permiso para hacer este cambio.',
    failure: 'Algo salió mal. Vuelve a intentarlo.',
    draftRestored: 'Tu sesión expiró: se restauró la información que habías ingresado.',
  },
}

type FieldErrors = { displayName?: string; email?: string }

const rootApi = getRouteApi('__root__')

export function NewClientDialog({ open, onClose, workspaceId, csrf, onCreated, returnTo, parentDraft }: {
  open: boolean
  onClose: () => void
  workspaceId: number
  csrf: string
  onCreated: (client: CreatedClient) => void
  returnTo?: string
  parentDraft?: {
    key: string | null; dirty: boolean; redirecting: boolean; on401: () => boolean; clear: () => void
    labels: { unsaved: string; clientDraft: string; bothDrafts: string; discard: string; keepEditing: string }
  }
}) {
  const labels = useLabels(LABELS)
  const uid = useId().replace(/[^a-zA-Z0-9]/g, '')
  const ids = {
    title: `${uid}-title`,
    name: `${uid}-display-name`,
    email: `${uid}-email`,
    phone: `${uid}-phone`,
    notes: `${uid}-notes`,
  }
  const clientsPath = `/workspaces/${workspaceId}/clients`
  const rootData = rootApi.useLoaderData()
  const draftKey = parentDraft ? (parentDraft.key && parentDraft.key + ':client')
    : rootData?.shell?.user.id ? `new-client-draft:${rootData.shell.user.id}:${workspaceId}` : null
  const errorRef = useRef<HTMLDivElement>(null)
  const nameRef = useRef<HTMLInputElement>(null)

  const [error, setError] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<FieldErrors>({})
  // User toggle wins over the derived default (error/filled => open);
  // cleared when a new error arrives so the error surfaces expanded.
  const [advancedOverride, setAdvancedOverride] = useState<boolean | null>(null)
  const [busyKey, setBusyKey] = useState<string | null>(null)
  const busy = busyKey !== null

  useEffect(() => { if (!error) return; errorRef.current?.focus(); setAdvancedOverride(null) }, [error])

  // Dialog open/close, focus restore and Esc/backdrop handling live in
  // the shared Dialog wrapper; this sets the controlled `open` state.
  const closeDialog = onClose

  const form = useAppForm(busyFormOptions({
    busyKey: 'create', setBusy: setBusyKey,
    defaultValues: { displayName: '', email: '', phone: '', notes: '' },
    onSubmit: async (value) => {
      setError(null); setFieldErrors({})
      try {
        const outcome = await createNewClient({
          data: { workspaceId, csrf, body: value },
        })
        if ((outcome.status === 201 || outcome.status === 200) && outcome.result) {
          if (draftKey) clearStringDraft(draftKey)
          form.reset()
          onCreated(outcome.result.client)
          closeDialog()
          return
        }
        if (outcome.status === 401 && parentDraft) {
          if (!parentDraft.on401()) setError(labels.failure)
          return
        }
        if (outcome.problem) {
          applyProblem({
            problem: outcome.problem, status: outcome.status,
            codeMap: {
              'client-capacity': labels.capacity,
              'client-capacity-uncertain': labels.capacityUncertain,
              'new-client-denied': labels.forbidden,
              'client-invalid': labels.invalid,
            },
            statusMap: { 403: labels.forbidden },
            fieldMap: { displayName: labels.nameRequired, email: labels.emailInvalid },
            setFieldErrors,
            fieldErrorCodes: ['client-invalid'],
            fallback: labels.failure, setError,
            on401: () => goToLogin(returnTo ?? clientsPath),
          })
        } else setError(labels.failure)
      } catch {
        setError(labels.failure)
      }
    },
  }))

  const advancedFilled = useSelector(form.store, (state) =>
    Boolean(state.values.email || state.values.phone || state.values.notes))

  // P25: preserve the typed entry across a session-expiry re-login.
  const values = useSelector(form.store, (state) => state.values)
  const draftRestored = useFormDraft({
    storageKey: draftKey,
    values,
    apply: (draft) => {
      form.reset()
      for (const name of ['displayName', 'email', 'phone', 'notes'] as const) {
        const value = draft[name]
        if (value) form.setFieldValue(name, value)
      }
    },
  })
  // Cancel abandons the entry (draft dropped, fields reset); Esc/backdrop
  // close keeps it stored so it can be resumed, including after re-login.
  const cancelDialog = () => { if (draftKey) clearStringDraft(draftKey); form.reset(); setAdvancedOverride(null); onClose() }
  const advancedOpen = advancedOverride ?? Boolean(error || advancedFilled)
  const [confirmCancel, setConfirmCancel] = useState(false)
  const keepRef = useRef<HTMLButtonElement>(null)
  const dirty = Object.values(values).some(Boolean)
  const blocker = useBlocker({
    shouldBlockFn: () => true,
    disabled: !open || !parentDraft || parentDraft.redirecting || (!busy && !dirty && !parentDraft.dirty),
    withResolver: true,
  })
  useEffect(() => {
    if (busy && blocker.status === 'blocked') blocker.reset()
  }, [busy, blocker])
  const navigating = blocker.status === 'blocked'
  const confirming = !busy && (confirmCancel || navigating)
  const discardTitle = navigating && parentDraft?.dirty
    ? dirty ? parentDraft.labels.bothDrafts : parentDraft.labels.unsaved
    : parentDraft?.labels.clientDraft
  useEffect(() => { if (confirming) keepRef.current?.focus() }, [confirming])

  function requestClose(close: () => void) {
    if (busy) return
    if (parentDraft && dirty) { setConfirmCancel(true); return }
    close()
  }

  function keepEditing() {
    if (blocker.status === 'blocked') blocker.reset()
    setConfirmCancel(false)
    requestAnimationFrame(() => nameRef.current?.focus())
  }

  return (
    <Dialog
      open={open}
      onClose={confirming ? keepEditing : () => requestClose(onClose)}
      title={labels.newClient}
      surface="panel"
      closeOnBackdropClick={Boolean(parentDraft)}
      titleId={ids.title}
      closeLabel={labels.close}
      size="sm"
      preventClose={busy}
      initialFocusRef={nameRef}
    >

        {confirming && parentDraft ? (
          <div role="alertdialog" aria-labelledby={ids.title + '-discard'} className="space-y-3">
            <h2 id={ids.title + '-discard'}>{discardTitle}</h2>
            <div className="flex flex-wrap gap-2">
              <button type="button" className={buttonVariants({ variant: 'destructive' })} onClick={() => {
                setConfirmCancel(false)
                cancelDialog()
                if (blocker.status === 'blocked') { parentDraft.clear(); blocker.proceed() }
              }}>{parentDraft.labels.discard}</button>
              <button ref={keepRef} type="button" className={buttonVariants({ variant: 'outline' })} onClick={keepEditing}>{parentDraft.labels.keepEditing}</button>
            </div>
          </div>
        ) : null}
        {error ? (
          <div ref={errorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}>
            <span>{error}</span>
          </div>
        ) : null}

        {draftRestored ? (
          <div role="status" className={alertVariants({ className: 'outline-none' })}>
            <span>{labels.draftRestored}</span>
          </div>
        ) : null}

        <form method="post" inert={confirming} className="flex flex-col gap-4" noValidate aria-busy={busy} onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}>
          <input type="hidden" name="csrf" value={csrf} />
          <div className={formFieldClass}>
            <label htmlFor={ids.name} className={formLabelClass}>{labels.displayName}</label>
            <form.AppField name="displayName">
              {(field) => (
                <Input
                  ref={nameRef}
                  id={ids.name} name="display_name" type="text" required maxLength={200} autoComplete="off"
                  value={field.state.value} disabled={busy}
                  aria-invalid={fieldErrors.displayName ? true : undefined}
                  aria-describedby={fieldErrors.displayName ? `${ids.name}-error` : undefined}
                  onChange={(event) => field.handleChange(event.target.value)}
                  onBlur={field.handleBlur}
                  className={FIELD_CLASS}
                />
              )}
            </form.AppField>
            {fieldErrors.displayName ? (
              <p id={`${ids.name}-error`} className={formErrorClass}>{fieldErrors.displayName}</p>
            ) : null}
          </div>
          <Collapsible
            open={advancedOpen}
            onOpenChange={setAdvancedOverride}
            trigger={labels.advanced}
            // shortcut: [&>svg:last-child]:hidden hides the wrapper's chevron (no chevron in the old summary); drop when ui/collapsible gains a chevron opt-out.
            triggerClassName="min-h-11 w-auto cursor-pointer justify-start px-0 py-2 font-medium hover:bg-transparent [&>svg:last-child]:hidden"
            panelClassName="mt-3"
          >
            <div className="flex flex-col gap-4">
              <div className={formFieldClass}>
                <label htmlFor={ids.email} className={formLabelClass}>
                  {labels.email} {labels.optional}
                </label>
                <form.AppField name="email">
                  {(field) => (
                    <Input
                      id={ids.email} name="email" type="email" maxLength={254} autoComplete="off"
                      value={field.state.value} disabled={busy}
                      aria-invalid={fieldErrors.email ? true : undefined}
                      aria-describedby={fieldErrors.email ? `${ids.email}-error` : undefined}
                      onChange={(event) => field.handleChange(event.target.value)}
                      onBlur={field.handleBlur}
                      className={FIELD_CLASS}
                    />
                  )}
                </form.AppField>
                {fieldErrors.email ? (
                  <p id={`${ids.email}-error`} className={formErrorClass}>{fieldErrors.email}</p>
                ) : null}
              </div>
              <div className={formFieldClass}>
                <label htmlFor={ids.phone} className={formLabelClass}>
                  {labels.phone} {labels.optional}
                </label>
                <form.AppField name="phone">
                  {(field) => (
                    <Input
                      id={ids.phone} name="phone" type="tel" maxLength={50} autoComplete="off"
                      value={field.state.value} disabled={busy}
                      onChange={(event) => field.handleChange(event.target.value)}
                      onBlur={field.handleBlur}
                      className={FIELD_CLASS}
                    />
                  )}
                </form.AppField>
              </div>
              <div className={formFieldClass}>
                <label htmlFor={ids.notes} className={formLabelClass}>
                  {labels.notes} {labels.optional}
                </label>
                <form.AppField name="notes">
                  {(field) => (
                    <Textarea
                      id={ids.notes} name="notes" maxLength={5000}
                      value={field.state.value} disabled={busy}
                      onChange={(event) => field.handleChange(event.target.value)}
                      onBlur={field.handleBlur}
                      className={FIELD_CLASS}
                    />
                  )}
                </form.AppField>
              </div>
            </div>
          </Collapsible>
          <div className="flex flex-wrap items-center gap-2">
            <button type="submit" className={buttonVariants({ variant: 'default', className: 'min-h-11' })} disabled={busy} aria-busy={busy || undefined}>
              {labels.create}
            </button>
            <button type="button" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} disabled={busy} onClick={() => requestClose(cancelDialog)}>
              {labels.cancel}
            </button>
            {busy ? <span role="status" aria-live="polite" className="text-sm">{labels.saving}</span> : null}
          </div>
        </form>
    </Dialog>
  )
}
