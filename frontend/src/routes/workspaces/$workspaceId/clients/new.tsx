import { alertVariants } from '../../../../components/ui/alert'
import { buttonVariants } from '../../../../components/ui/button'
import { Collapsible } from '../../../../components/ui/collapsible'
import { Input } from '../../../../components/ui/input'
import { Textarea } from '../../../../components/ui/textarea'
import { useCallback, useEffect, useRef, useState, type MouseEvent } from 'react'
import { useSelector } from '@tanstack/react-form'
import { createFileRoute, getRouteApi, useBlocker, useNavigate } from '@tanstack/react-router'
import { useSuspenseQuery, type QueryClient } from '@tanstack/react-query'
import { applyProblem, busyFormOptions, useAppForm, FIELD_CLASS } from '../../../../lib/app-form'
import { parseRouteId } from '../../../../lib/route-id'
import { getCookies } from '@tanstack/react-start/server'
import { createNewClient, newClientOptions, type NewClientOutcome, type NewClientView } from '../../../../server/client-new'
import { publicOrigin, csrfCookieName, sessionCookieName } from '../../../../server/private-ui'
import { loadShellContext } from '../../../../server/shell'
import { withCommonLabels, type Locale, useLabels } from '../../../../lib/locale'
import { RoutePending, InvalidIdScreen } from '../../../../lib/route-boundaries'
import { throwSignedOut, goToLogin } from '../../../../lib/auth-redirects'
import { useFormDraft, clearStringDraft } from '../../../../lib/form-draft'
import {headingPageClass, MUTED_TEXT, formErrorClass, formFieldClass, formLabelClass, pageStackClass} from '../../../../lib/table-classes'


// Legacy new-client strings, kept word for word in both locales.
const LABELS = withCommonLabels({
  newClient: 'New client', title: 'Clients', back: 'Back to clients', backWorkspaces: 'Back to workspaces',
  displayName: 'Display name', email: 'Email', phone: 'Phone', notes: 'Notes', optional: '(optional)',
  advanced: 'Advanced', create: 'Create client', cancel: 'Cancel', saving: 'Saving…',
  nameRequired: 'The display name is required.', emailInvalid: 'The email address is invalid.',
  invalid: 'The client values are invalid.',
  capacity: 'The shared client limit has been reached. Permanently delete an unneeded client or contact your workspace manager to change the limit.',
  capacityUncertain: 'Client capacity could not be checked. Try again or contact your workspace manager.',
  forbidden: 'You do not have permission to make this change.',
  failure: 'Something went wrong. Try again.',
  unsaved: 'You have unsaved changes.', discard: 'Discard changes', keepEditing: 'Keep editing',
  draftRestored: 'Session expired — your entry was restored.',
}, {
  newClient: 'Nuevo cliente', title: 'Clientes', back: 'Volver a clientes', backWorkspaces: 'Volver a espacios de trabajo',
  displayName: 'Nombre para mostrar', email: 'Correo electrónico', phone: 'Teléfono', notes: 'Notas', optional: '(opcional)',
  advanced: 'Opciones avanzadas', create: 'Crear cliente', cancel: 'Cancelar', saving: 'Guardando…',
  nameRequired: 'El nombre para mostrar es obligatorio.', emailInvalid: 'La dirección de correo electrónico no es válida.',
  invalid: 'Los valores del cliente no son válidos.',
  capacity: 'Se alcanzó el límite compartido de clientes. Elimina permanentemente un cliente que ya no necesites o consulta al gestor del espacio para cambiar el límite.',
  capacityUncertain: 'No se pudo comprobar la capacidad de clientes. Vuelve a intentarlo o consulta al gestor del espacio.',
  forbidden: 'No tienes permiso para hacer este cambio.',
  failure: 'Algo salió mal. Vuelve a intentarlo.',
  unsaved: 'Tienes cambios sin guardar.', discard: 'Descartar cambios', keepEditing: 'Seguir editando',
  draftRestored: 'Tu sesión expiró: se restauró la información que habías ingresado.',
})


// ROUTER-16 pattern (audit): outlet-local skeleton; the root AppShell
// chrome stays mounted while this route's loader/suspense settles.
const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/clients/new')({
  pendingComponent: RoutePending,
  server: { handlers: { POST: async ({ request, params }) => {
    const headers = { 'Cache-Control': 'private, no-store' }
    const workspaceId = Number(params.workspaceId)
    const clientsPath = `/workspaces/${encodeURIComponent(params.workspaceId)}/clients`
    const page = `${clientsPath}/new`
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return new Response('Invalid workspace', { status: 400, headers })
    const cookies = getCookies()
    if (!cookies[sessionCookieName]) return new Response(null, { status: 303, headers: { ...headers, Location: `/login?return_to=${encodeURIComponent(page)}` } })
    if (!publicOrigin || request.headers.get('origin') !== publicOrigin) return new Response('Request not permitted', { status: 403, headers })
    let form: FormData
    try { form = await request.formData() } catch { return new Response('Invalid form', { status: 400, headers }) }
    const value = (key: string) => {
      const entry = form.get(key)
      return typeof entry === 'string' ? entry : ''
    }
    const csrf = value('csrf')
    if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Invalid CSRF token', { status: 403, headers })
    const body = { displayName: value('display_name'), email: value('email'), phone: value('phone'), notes: value('notes') }
    let outcome: NewClientOutcome | undefined
    try { outcome = await createNewClient({ data: { workspaceId, csrf, body } }) } catch { /* Keep the draft when the outcome is unknown. */ }
    if ((outcome?.status === 201 || outcome?.status === 200) && outcome.result) {
      const id = outcome.result.client.id
      return new Response(null, { status: 303, headers: { ...headers, Location: id ? `${clientsPath}/${encodeURIComponent(id)}` : `${clientsPath}/result` } })
    }
    const shell = await loadShellContext({ data: { workspaceId } }).catch(() => null)
    const locale: Locale = shell?.shell?.user.locale === 'es' ? 'es' : 'en'
    const labels = LABELS[locale]
    const code = outcome?.problem?.code
    const fields = outcome?.problem?.fields
    const message = code === 'client-capacity' ? labels.capacity
      : code === 'client-capacity-uncertain' ? labels.capacityUncertain
      : code === 'new-client-denied' || outcome?.status === 403 ? labels.forbidden
      : code === 'client-invalid' ? (fields?.displayName ? labels.nameRequired : fields?.email ? labels.emailInvalid : labels.invalid)
      : locale === 'es' ? 'No se pudo confirmar el resultado. Revisa tus clientes antes de volver a intentarlo.' : 'The result could not be confirmed. Check your clients before trying again.'
    const escape = (text: string) => text.replace(/[&<>"']/g, (char) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[char] ?? char)
    return new Response(`<!doctype html><html lang="${locale}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${escape(labels.newClient)}</title></head><body><main><h1>${escape(labels.newClient)}</h1><p role="alert">${escape(message)}</p><form method="post" action="${escape(page)}"><input type="hidden" name="csrf" value="${escape(csrf)}"><p><label for="client-display-name">${escape(labels.displayName)}</label><input id="client-display-name" name="display_name" required maxlength="200" value="${escape(body.displayName)}"></p><p><label for="client-email">${escape(labels.email)}</label><input id="client-email" name="email" type="email" maxlength="254" value="${escape(body.email)}"></p><p><label for="client-phone">${escape(labels.phone)}</label><input id="client-phone" name="phone" type="tel" maxlength="50" value="${escape(body.phone)}"></p><p><label for="client-notes">${escape(labels.notes)}</label><textarea id="client-notes" name="notes" maxlength="5000">${escape(body.notes)}</textarea></p><button type="submit">${escape(labels.create)}</button> <a href="${escape(clientsPath)}">${escape(labels.back)}</a></form></main></body></html>`, {
      status: outcome?.status && outcome.status >= 400 && outcome.status < 600 ? outcome.status : 503,
      headers: { ...headers, 'Content-Type': 'text/html; charset=utf-8' },
    })
  } } },
  head: () => ({ meta: [{ title: 'New client' }] }),
  loader: async ({ params, context }: { params: { workspaceId: string }; context: { queryClient: QueryClient } }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/clients/new`
    if (workspaceId === null) return { status: 'denied' as const }
    // QUERY-17: critical page data, await (no .catch noop); failure propagates to error boundary as before.
    const result = await context.queryClient.query(newClientOptions({ workspaceId }))
    if (result.status === 'signed-out') {
      throwSignedOut({ returnTo })
    }
    return result
  },
  component: NewClientPage,
})

type FieldErrors = { displayName?: string; email?: string }

function NewClientPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const routeWorkspaceId = Number(params.workspaceId)
  const labels = useLabels(LABELS)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id guard renders here, before any loader-dependent render,
  // instead of querying. The loader still early-returns the same
  // 'denied' for invalid ids (untouched), so InvalidIdScreen shows
  // exactly today's denied screen. Valid ids render via
  // NewClientContent, whose options the loader already prefetched
  // through queryClient.query.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  return <NewClientContent workspaceIdNum={routeWorkspaceId} loaderData={loaderData} />
}

function NewClientContent({ workspaceIdNum, loaderData }: { workspaceIdNum: number; loaderData: NewClientView }) {
  const params = Route.useParams()
  const navigate = useNavigate()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). 'signed-out' cannot arrive
  // from the loader (it redirects), so a refetch returning it keeps the
  // loader-provided view, as before. Form state below is untouched. Any
  // cold suspend is covered by the route pendingComponent inside the shell.
  const { data: queryData } = useSuspenseQuery(newClientOptions({ workspaceId: workspaceIdNum }))
  const data = queryData.status !== 'signed-out' ? queryData : loaderData
  const labels = useLabels(LABELS)
  const errorRef = useRef<HTMLDivElement>(null)
  const keepRef = useRef<HTMLButtonElement>(null)
  const nameRef = useRef<HTMLInputElement>(null)

  const [error, setError] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<FieldErrors>({})
  // User toggle wins over the derived default (error/filled => open);
  // cleared when a new error arrives so the error surfaces expanded.
  const [advancedOverride, setAdvancedOverride] = useState<boolean | null>(null)
  const [confirmDiscard, setConfirmDiscard] = useState(false)
  const [submitted, setSubmitted] = useState(false)
  const [busyKey, setBusyKey] = useState<string | null>(null)

  const workspaceId = data.status === 'ok' ? data.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''
  const clientsPath = `/workspaces/${encodeURIComponent(params.workspaceId)}/clients`
  const canReadClients = data.status === 'ok' && data.canReadClients
  const backHref = canReadClients ? clientsPath : `/workspaces/${encodeURIComponent(params.workspaceId)}`
  const backLabel = canReadClients ? labels.back : labels.backWorkspaces
  const rootData = rootApi.useLoaderData()
  const draftKey = rootData?.shell?.user.id ? `new-client-draft:${rootData.shell.user.id}:${workspaceIdNum}` : null

  const form = useAppForm(busyFormOptions({
    busyKey: 'create', setBusy: setBusyKey,
    defaultValues: { displayName: '', email: '', phone: '', notes: '' },
    onSubmit: async (value) => {
      setError(null); setFieldErrors({}); setConfirmDiscard(false)
      try {
        const outcome = await createNewClient({
          data: { workspaceId, csrf, body: value },
        })
        if ((outcome.status === 201 || outcome.status === 200) && outcome.result) {
          setSubmitted(true)
          if (draftKey) clearStringDraft(draftKey)
          const client = outcome.result.client
          // Legacy destination: a readable client opens its detail page; a
          // write-only create (empty id, concealed by Go) lands on the
          // client write-result route.
          await navigate({
            to: '/workspaces/$workspaceId/clients/$clientId',
            params: { workspaceId: params.workspaceId, clientId: client.id || 'result' },
          })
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
            on401: () => goToLogin(`/workspaces/${encodeURIComponent(params.workspaceId)}/clients/new`),
          })
        } else setError(labels.failure)
      } catch {
        setError(labels.failure)
      }
    },
  }))
  // Busy spanned the whole JS submit, including the navigation after success:
  // busyKey covers the in-flight submit (helper clears it in finally); the
  // submitted latch keeps busy set until that navigation lands.
  const busy = busyKey !== null || submitted

  // P25: preserve the typed entry across a session-expiry re-login.
  const values = useSelector(form.store, (state) => state.values)
  const draftRestored = useFormDraft({
    storageKey: draftKey,
    values,
    apply: (draft) => {
      for (const name of ['displayName', 'email', 'phone', 'notes'] as const) {
        const value = draft[name]
        if (value) form.setFieldValue(name, value)
      }
    },
  })

  // FORM-15: dirty derives from field meta. isDefaultValue (not persistent
  // isDirty) keeps the old semantics: reverting every field to '' is clean.
  const dirty = useSelector(form.store, (state) =>
    Object.values(state.fieldMeta).some((meta) => meta != null && !meta.isDefaultValue))
  const advancedFilled = useSelector(form.store, (state) =>
    Boolean(state.values.email || state.values.phone || state.values.notes))
  const showDirtyWarning = dirty && !busy && !submitted
  // ROUTER-37: block client-side nav while dirty, surfacing the same discard
  // dialog. The native beforeunload effect below stays the document-nav guard
  // (enableBeforeUnload:false); clean/busy/submitted keeps showDirtyWarning
  // false, so clean and post-success navigation stay free.
  const shouldBlockNav = useCallback(() => true, [])
  const blocker = useBlocker({
    shouldBlockFn: shouldBlockNav,
    disabled: !showDirtyWarning,
    enableBeforeUnload: false,
    withResolver: true,
  })
  useEffect(() => {
    if (blocker.status === 'blocked') setConfirmDiscard(true)
  }, [blocker.status])

  useEffect(() => { if (!error) return; errorRef.current?.focus(); setAdvancedOverride(null) }, [error])
  useEffect(() => { if (confirmDiscard) keepRef.current?.focus() }, [confirmDiscard])

  useEffect(() => {
    if (!showDirtyWarning) return
    const onBeforeUnload = (event: BeforeUnloadEvent) => {
      event.preventDefault()
      event.returnValue = ''
    }
    window.addEventListener('beforeunload', onBeforeUnload)
    return () => window.removeEventListener('beforeunload', onBeforeUnload)
  }, [showDirtyWarning])

  if (data.status === 'denied') {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }

  function guardDiscard(event: MouseEvent) {
    if (!dirty || busy) return
    event.preventDefault()
    setConfirmDiscard(true)
  }

  function onCancel() {
    if (busy) return
    if (dirty) { setConfirmDiscard(true); return }
    void navigate(canReadClients
      ? { to: '/workspaces/$workspaceId/clients', params: { workspaceId: params.workspaceId } }
      : { to: '/workspaces/$workspaceId', params: { workspaceId: params.workspaceId } })
  }

  function onDiscard(event: MouseEvent) {
    setConfirmDiscard(false)
    if (draftKey) clearStringDraft(draftKey)
    if (blocker.status === 'blocked') {
      // Proceed to the blocked destination instead of the anchor's href.
      event.preventDefault()
      blocker.proceed()
    }
  }

  function onKeepEditing() {
    setConfirmDiscard(false)
    if (blocker.status === 'blocked') blocker.reset()
    nameRef.current?.focus()
  }

  const advancedOpen = advancedOverride ?? Boolean(error || advancedFilled)

  return (
    <div className={pageStackClass}>
      <p>
        <a href={backHref} className="text-primary underline underline-offset-4 hover:text-primary/80" onClick={guardDiscard}>{backLabel}</a>
      </p>
      <div>
        <h1 className={headingPageClass}>{labels.newClient}</h1>
        <p className={MUTED_TEXT}>{labels.title}</p>
      </div>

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

      {confirmDiscard ? (
        <div role="alertdialog" aria-labelledby="discard-title" aria-describedby="discard-body" className={alertVariants({ variant: 'warning', className: 'flex flex-col items-start gap-3' })}>
          <div>
            <h2 id="discard-title" className="font-semibold">{labels.unsaved}</h2>
            <p id="discard-body" className="mt-1 text-sm">{labels.unsaved}</p>
          </div>
          <div className="flex flex-wrap gap-2">
            <a
              href={backHref}
              className={buttonVariants({ variant: 'destructive', className: 'min-h-11' })}
              onClick={onDiscard}
            >
              {labels.discard}
            </a>
            <button
              ref={keepRef}
              type="button"
              className={buttonVariants({ variant: 'secondary', className: 'min-h-11' })}
              onClick={onKeepEditing}
            >
              {labels.keepEditing}
            </button>
          </div>
        </div>
      ) : null}

      <section aria-labelledby="new-client-title" className="rounded-lg border border-border bg-card text-card-foreground">
        <div className="p-6 sm:p-8">
          <h2 id="new-client-title" className="sr-only">{labels.newClient}</h2>
          <form method="post" className="flex flex-col gap-4" noValidate aria-busy={busy} onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}>
            <input type="hidden" name="csrf" value={csrf} />
            <div className={formFieldClass}>
              <label htmlFor="client-display-name" className={formLabelClass}>{labels.displayName}</label>
              <form.AppField name="displayName">
                {(field) => (
                  <Input
                    ref={nameRef}
                    id="client-display-name" name="display_name" type="text" required maxLength={200} autoComplete="off"
                    value={field.state.value} disabled={busy}
                    aria-invalid={fieldErrors.displayName ? true : undefined}
                    aria-describedby={fieldErrors.displayName ? 'client-display-name-error' : undefined}
                    onChange={(event) => field.handleChange(event.target.value)}
                    onBlur={field.handleBlur}
                    className={FIELD_CLASS}
                  />
                )}
              </form.AppField>
              {fieldErrors.displayName ? (
                <p id="client-display-name-error" className={formErrorClass}>{fieldErrors.displayName}</p>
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
                  <label htmlFor="client-email" className={formLabelClass}>
                    {labels.email} {labels.optional}
                  </label>
                  <form.AppField name="email">
                    {(field) => (
                      <Input
                        id="client-email" name="email" type="email" maxLength={254} autoComplete="off"
                        value={field.state.value} disabled={busy}
                        aria-invalid={fieldErrors.email ? true : undefined}
                        aria-describedby={fieldErrors.email ? 'client-email-error' : undefined}
                        onChange={(event) => field.handleChange(event.target.value)}
                        onBlur={field.handleBlur}
                        className={FIELD_CLASS}
                      />
                    )}
                  </form.AppField>
                  {fieldErrors.email ? (
                    <p id="client-email-error" className={formErrorClass}>{fieldErrors.email}</p>
                  ) : null}
                </div>
                <div className={formFieldClass}>
                  <label htmlFor="client-phone" className={formLabelClass}>
                    {labels.phone} {labels.optional}
                  </label>
                  <form.AppField name="phone">
                    {(field) => (
                      <Input
                        id="client-phone" name="phone" type="tel" maxLength={50} autoComplete="off"
                        value={field.state.value} disabled={busy}
                        onChange={(event) => field.handleChange(event.target.value)}
                        onBlur={field.handleBlur}
                        className={FIELD_CLASS}
                      />
                    )}
                  </form.AppField>
                </div>
                <div className={formFieldClass}>
                  <label htmlFor="client-notes" className={formLabelClass}>
                    {labels.notes} {labels.optional}
                  </label>
                  <form.AppField name="notes">
                    {(field) => (
                      <Textarea
                        id="client-notes" name="notes" maxLength={5000}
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
              <button type="button" className={buttonVariants({ variant: 'secondary', className: 'min-h-11' })} disabled={busy} onClick={onCancel}>
                {labels.cancel}
              </button>
              {busy ? <span role="status" aria-live="polite" className="text-sm">{labels.saving}</span> : null}
            </div>
          </form>
        </div>
      </section>
    </div>
  )
}
