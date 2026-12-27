import { defineSettingsPage } from '../../../../settings/types'
import { Alert } from '../../../../components/ui/alert'
import { Button, buttonVariants } from '../../../../components/ui/button'
import { Input } from '../../../../components/ui/input'
import { Textarea } from '../../../../components/ui/textarea'
import { useAppForm } from '../../../../lib/app-form'
import { parseRouteId } from '../../../../lib/route-id'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, Link } from '@tanstack/react-router'
import { RoutePending, InvalidIdScreen } from '../../../../lib/route-boundaries'
import { withCommonLabels, useLocale, useLabels } from '../../../../lib/locale'
import { useSuspenseQuery, type QueryClient } from '@tanstack/react-query'
import { intakeSettingsOptions, mutateIntakeSettings, type IntakeSettingsAction } from '../../../../server/intake-settings'
import { PageHeader } from '../../../../components/PageHeader'
import { panelVariants } from '../../../../components/ui/panel'
import { headingPageClass, headingSectionClass, pageStackClass, textLinkClass } from '../../../../lib/table-classes'
import { goToLogin } from '../../../../lib/auth-redirects'
import { settingsPageById } from '../../../../settings-manifest.gen'
import { SettingsLink } from '../../../../settings/SettingsLink'
import type { IntakeSettingsContext, IntakeSettingsRequest } from '../../../../server/private-ui-types'


const LABELS = withCommonLabels({
    title: 'Client request form', subtitle: 'Workspace setup',
    description: 'Share a form to receive new client requests.',
    signedOut: 'Sign in to view client request form settings.',
    unavailable: 'Client request form settings are not available.',
    readiness: 'Form readiness', share: 'Share the form', consent: 'Consent text',
    delivery: 'Notifications and follow-up',
    offerings: 'Public offerings',
    offeringsHelp: 'Only published price options appear on the request form. Requests are not purchases.',
    published: 'Published', notPublished: 'Not published', publish: 'Publish', unpublish: 'Unpublish',
    priceOnRequest: 'Price on request', priceUnavailable: 'Price unavailable',
    saved: 'Consent text saved.',
    stageUnavailable: 'Stage availability is unavailable. Ask a stage manager to check it.',
    noOpenStage: 'The public form is unavailable until you create an open engagement stage.',
    stages: 'Engagement stages',
    active: 'Link active', disabled: 'Link disabled',
    copy: 'Copy this link to share the form.', link: 'Public intake link',
    copyButton: 'Copy link', copied: 'Link copied.', testLink: 'Open form in a new tab',
    linkUnavailable: 'This older link cannot be retrieved. Rotate it to get a shareable link; existing links and QR codes will stop working.',
    linkKeyUnavailable: 'The link cannot be decrypted. Restore the original encryption key for its key version and restart the server; contact your administrator if needed.',
    createHelp: 'Enter consent text below, then create a link to share the form.',
    consentHelp: 'Write the consent statement visitors must accept. They will see this text exactly as entered.',
    consentPreview: 'Saved consent shown to visitors:',
    save: 'Save consent text', saving: 'Saving…',
    create: 'Create link', creating: 'Creating…',
    rotate: 'Rotate link', rotating: 'Rotating…',
    disable: 'Disable link', disabling: 'Disabling…',
    rotateConfirm: 'Replace this link? Existing links and QR codes will stop working immediately.',
    disableConfirm: 'Disable this form? Existing links and QR codes will stop working immediately.',
    confirmRotate: 'Confirm rotate', confirmDisable: 'Confirm disable', cancel: 'Cancel',
    invalid: 'Enter consent text of up to 2,000 characters.',
    conflict: 'The link state changed. Refresh and try again.',
    secretUnavailable: 'The intake link cannot be used right now. Check the server encryption key.',
    unable: 'Unable to save intake settings. Please try again.',
    deliveryHelp: 'Owners and admins receive an in-app notification. Email delivery requires configured email settings.',
    emailSettings: 'Email settings', viewClients: 'View clients',
}, {
    title: 'Formulario de solicitud de clientes', subtitle: 'Configuración del espacio de trabajo',
    description: 'Comparte un formulario para recibir solicitudes de nuevos clientes.',
    signedOut: 'Inicia sesión para ver la configuración del formulario de solicitud.',
    unavailable: 'La configuración del formulario de solicitud no está disponible.',
    readiness: 'Estado del formulario', share: 'Compartir el formulario', consent: 'Texto de consentimiento',
    delivery: 'Notificaciones y seguimiento',
    offerings: 'Ofertas públicas',
    offeringsHelp: 'Solo las opciones de precio publicadas aparecen en el formulario de solicitud. Las solicitudes no son compras.',
    published: 'Publicada', notPublished: 'No publicada', publish: 'Publicar', unpublish: 'Despublicar',
    priceOnRequest: 'Precio a consultar', priceUnavailable: 'Precio no disponible',
    saved: 'Texto de consentimiento guardado.',
    stageUnavailable: 'No se puede comprobar la disponibilidad de etapas. Pide a una persona que gestione las etapas que la compruebe.',
    noOpenStage: 'El formulario público no estará disponible hasta que crees una etapa abierta de gestión.',
    stages: 'Etapas de gestión',
    active: 'Enlace activo', disabled: 'Enlace desactivado',
    copy: 'Copia este enlace para compartir el formulario.', link: 'Enlace al formulario público',
    copyButton: 'Copiar enlace', copied: 'Enlace copiado.', testLink: 'Abrir formulario en otra pestaña',
    linkUnavailable: 'No se puede recuperar este enlace antiguo. Rótalo para obtener un enlace para compartir; los enlaces y códigos QR existentes dejarán de funcionar.',
    linkKeyUnavailable: 'No se puede descifrar el enlace. Restaura la clave de cifrado original para su versión y reinicia el servidor; contacta al administrador si es necesario.',
    createHelp: 'Escribe el consentimiento abajo y crea un enlace para compartir el formulario.',
    consentHelp: 'Escribe el texto de consentimiento que los visitantes deben aceptar. Lo verán exactamente como lo escribas.',
    consentPreview: 'Consentimiento guardado que verán los visitantes:',
    save: 'Guardar texto de consentimiento', saving: 'Guardando…',
    create: 'Crear enlace', creating: 'Creando…',
    rotate: 'Rotar enlace', rotating: 'Rotando…',
    disable: 'Desactivar enlace', disabling: 'Desactivando…',
    rotateConfirm: '¿Reemplazar este enlace? Los enlaces y códigos QR existentes dejarán de funcionar de inmediato.',
    disableConfirm: '¿Desactivar este formulario? Los enlaces y códigos QR existentes dejarán de funcionar de inmediato.',
    confirmRotate: 'Confirmar rotación', confirmDisable: 'Confirmar desactivación', cancel: 'Cancelar',
    invalid: 'Introduce un texto de consentimiento de hasta 2.000 caracteres.',
    conflict: 'El estado del enlace cambió. Actualiza la página e inténtalo de nuevo.',
    secretUnavailable: 'El enlace de admisión no se puede usar ahora. Revisa la clave de cifrado del servidor.',
    unable: 'No se pudo guardar la configuración de admisión. Inténtalo de nuevo.',
    deliveryHelp: 'Los propietarios y administradores reciben una notificación en la aplicación. El envío de correo requiere configurar el correo.',
    emailSettings: 'Configuración de correo', viewClients: 'Ver clientes',
  })



export const settings = defineSettingsPage({ id: 'intake', scope: 'clients', path: '/workspaces/$workspaceId/settings/intake', label: { en: 'Intake', es: 'Admisión' }, order: 50, icon: 'intake', gate: { feature: 'clients', anyPermissions: ['public_intake:manage'] } })
export const Route = createFileRoute('/workspaces/$workspaceId/settings/intake')({
  loader: async ({ params, context }: { params: { workspaceId: string }; context: { queryClient: QueryClient } }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) return { status: 'denied' as const }
    // QUERY-17: critical page data, await (no .catch noop); failure propagates to error boundary as before.
    // QUERY-10: this await is the mandatory prefetch for the component's useSuspenseQuery.
    return context.queryClient.query(intakeSettingsOptions({ workspaceId }))
  },
  pendingComponent: RoutePending,
  component: IntakeSettingsPage,
})

function IntakeSettingsPage() {
  const { workspaceId: workspaceIdParam } = Route.useParams()
  const routeWorkspaceId = Number(workspaceIdParam)
  const labels = useLabels(LABELS)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id guard renders here, before any loader-dependent render,
  // instead of querying. The loader still early-returns the same
  // 'denied' for invalid ids (untouched), so InvalidIdScreen shows
  // exactly today's denied screen. Valid ids
  // render via IntakeSettingsContent, whose options the loader already
  // prefetched through queryClient.query (awaited, mandatory above), so
  // the suspense read resolves synchronously on SSR and on client
  // navigation alike; any cold suspend is covered by pendingComponent.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  return <IntakeSettingsContent routeWorkspaceId={routeWorkspaceId} />
}

function IntakeSettingsContent({ routeWorkspaceId }: { routeWorkspaceId: number }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). signed-out/denied/unavailable
  // arrive as resolved values, not throws, so their branches below render
  // unchanged; only a failed load throws, to the same boundary as the loader.
  const { data } = useSuspenseQuery(intakeSettingsOptions({ workspaceId: routeWorkspaceId }))
  const locale = useLocale()
  const labels = LABELS[locale]

  const initial: IntakeSettingsContext | null = data.status === 'ok' ? data.context : null
  const [context, setContext] = useState<IntakeSettingsContext | null>(initial)
  const [saved, setSaved] = useState(false)
  const [actionError, setActionError] = useState<string | null>(null)
  const [busyAction, setBusyAction] = useState<IntakeSettingsAction | null>(null)
  const [confirmAction, setConfirmAction] = useState<'rotate' | 'disable' | null>(null)
  const [copied, setCopied] = useState(false)
  const errorRef = useRef<HTMLDivElement>(null)
  const confirmRef = useRef<HTMLDivElement>(null)
  const linkRef = useRef<HTMLInputElement>(null)

  useEffect(() => { if (actionError) errorRef.current?.focus() }, [actionError])
  useEffect(() => { if (confirmAction) confirmRef.current?.focus() }, [confirmAction])

  const consentForm = useAppForm({
    defaultValues: { consent: initial?.consentText ?? '' },
    onSubmit: async ({ value }) => { await run('consent', { consentText: value.consent }) },
  })

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className={headingPageClass}>{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className={textLinkClass} to="/">{labels.home}</Link>
        </p>
      </main>
    )
  }
  if (data.status === 'denied') {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  if (data.status === 'unavailable' || !context) {
    return (
      <main role="alert">
        <h1 className={headingPageClass}>{labels.title}</h1>
        <p className="mt-2">{labels.unavailable}</p>
      </main>
    )
  }

  const workspaceId = context.workspaceId
  const engagementStagesPage = settingsPageById.engagementStages
  const csrfToken = data.status === 'ok' ? (data.csrf ?? '') : ''
  const returnTo = `/workspaces/${workspaceId}/settings/intake`
  const busy = busyAction !== null
  const formUsable = !context.stageAvailabilityKnown || context.hasOpenStage

  const applyContext = (next: IntakeSettingsContext) => {
    setContext(next)
    consentForm.setFieldValue('consent', next.consentText)
    setConfirmAction(null)
    setCopied(false)
  }

  const errorText = (code: string | undefined, detail: string | null | undefined) =>
    code === 'intake-consent-invalid' ? labels.invalid
      : code === 'intake-conflict' ? labels.conflict
        : code === 'intake-secret-unavailable' ? labels.secretUnavailable
          : code === 'workspace-forbidden' ? labels.deniedBody
            : (detail ?? labels.unable)

  async function run(action: IntakeSettingsAction, body: IntakeSettingsRequest) {
    if (busy) return
    setActionError(null)
    setSaved(false)
    setBusyAction(action)
    try {
      const result = await mutateIntakeSettings({ data: { workspaceId, action, body, csrf: csrfToken } })
      if (result.status === 401) { goToLogin(returnTo); return }
      if (result.problem || !result.context) {
        setActionError(errorText(result.problem?.code, result.problem?.detail))
        return
      }
      applyContext(result.context)
      if (action === 'consent') setSaved(true)
    } catch {
      setActionError(labels.unable)
    } finally {
      setBusyAction(null)
    }
  }

  async function onCopy() {
    setCopied(false)
    try {
      await navigator.clipboard.writeText(context!.publicLink)
      setCopied(true)
    } catch {
      linkRef.current?.select()
    }
  }

  return (
    <div className={pageStackClass}>
      <PageHeader title={labels.title} description={labels.subtitle} />

      <p>{labels.description}</p>

      {actionError ? (
        <Alert variant="destructive" ref={errorRef} tabIndex={-1} role="alert" className="outline-none"><span>{actionError}</span></Alert>
      ) : null}

      <section aria-labelledby="intake-readiness-title" className={panelVariants({ className: 'p-0' })}>
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h2 id="intake-readiness-title" className={headingSectionClass}>{labels.readiness}</h2>
          {saved ? (
            <Alert variant="success" role="status" className="mt-4"><span>{labels.saved}</span></Alert>
          ) : null}
          {!context.stageAvailabilityKnown ? (
            <Alert role="status" className="mt-4"><span>{labels.stageUnavailable}</span></Alert>
          ) : !context.hasOpenStage ? (
            <Alert variant="warning" role="status" className="mt-4">
              <span>{labels.noOpenStage}</span>
              {engagementStagesPage ? (
                <SettingsLink workspaceId={String(workspaceId)} path={engagementStagesPage.path} className="font-semibold underline">{labels.stages}</SettingsLink>
              ) : null}
            </Alert>
          ) : null}
          {context.active && formUsable ? (
            <p className="mt-4">{labels.active}</p>
          ) : !context.active ? (
            <p className="mt-4">{labels.disabled}</p>
          ) : null}
        </div>
      </section>

      <section aria-labelledby="intake-share-title" className={panelVariants({ className: 'p-0' })}>
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h2 id="intake-share-title" className={headingSectionClass}>{labels.share}</h2>
          {context.publicLink ? (
            <>
              <p className="mt-4">{labels.copy}</p>
              <p className="mt-2">
                <Input
                  ref={linkRef}
                  id="intake-link"
                  className="w-full min-h-11"
                  aria-label={labels.link}
                  readOnly
                  value={context.publicLink}
                />
              </p>
              {formUsable ? (
                <div className="mt-4 flex flex-wrap items-center gap-3">
                  <Button type="button" className="min-h-11" onClick={onCopy}>
                    {labels.copyButton}
                  </Button>
                  <span role="status" aria-live="polite">{copied ? labels.copied : ''}</span>
                  <a className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} href={context.publicLink} target="_blank" rel="noopener noreferrer">
                    {labels.testLink}
                  </a>
                </div>
              ) : null}
            </>
          ) : context.active ? (
            <p className="mt-4">{context.linkState === 'key-unavailable' ? labels.linkKeyUnavailable : labels.linkUnavailable}</p>
          ) : (
            <p className="mt-4">{labels.createHelp}</p>
          )}
        </div>
      </section>

      {context.offerings?.length ? <section aria-labelledby="intake-offerings-title" className={panelVariants({ className: 'p-0' })}>
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h2 id="intake-offerings-title" className={headingSectionClass}>{labels.offerings}</h2>
          <p>{labels.offeringsHelp}</p>
          <ul>{context.offerings.map((item) => <li key={`${item.entryId}-${item.priceId}`} className="mt-4">
            <p><strong>{item.name}</strong> — {item.variant}: {item.mode === 'manual' ? labels.priceOnRequest : item.amount === null ? labels.priceUnavailable : `${item.amount} ${item.currency}`}</p>
            {item.eligibility ? <p>{item.eligibility}</p> : null}
            <p>{item.published ? labels.published : labels.notPublished}</p>
            <Button
              type="button"
              disabled={busy}
              variant="outline"
              className="min-h-11"
              onClick={() => { void run('offering', { entryId: item.entryId, priceId: item.priceId, published: !item.published }) }}
            >
              {item.published ? labels.unpublish : labels.publish}

            </Button>
          </li>)}</ul>
        </div>
      </section> : null}

      <section aria-labelledby="intake-consent-title" className={panelVariants({ className: 'p-0' })}>
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h2 id="intake-consent-title" className={headingSectionClass}>{labels.consent}</h2>
          <form id="intake-settings-form" onSubmit={(event) => { event.preventDefault(); void consentForm.handleSubmit() }} aria-busy={busyAction === 'consent'} className="mt-4">
            <p id="intake-consent-help">{labels.consentHelp}</p>
            <label htmlFor="intake-consent" className="mt-4 block font-medium">{labels.consent}</label>
            <consentForm.AppField name="consent">
              {(field) => (
                <Textarea
                  id="intake-consent"
                  name={field.name}
                  required
                  maxLength={2000}
                  rows={5}
                  value={field.state.value}
                  disabled={busy}
                  onChange={(event) => field.handleChange(event.target.value)}
                  onBlur={field.handleBlur}
                  aria-describedby="intake-consent-help"
                  className="mt-1 w-full"
                />
              )}
            </consentForm.AppField>
            {context.consentText ? (
              <>
                <p className="mt-4">{labels.consentPreview}</p>
                <blockquote className="mt-2 border-l-4 border-border pl-4">{context.consentText}</blockquote>
              </>
            ) : null}
            <div className="mt-6 flex flex-wrap gap-3">
              <Button
                type="submit"
                disabled={busy}
                variant={context.active ? 'default' : 'outline'} className="min-h-11"
              >
                {busyAction === 'consent' ? labels.saving : labels.save}
              </Button>
              {context.active ? (
                <Button
                  type="submit" name="action" value="rotate"
                  disabled={busy}
                  onClick={(event) => { event.preventDefault(); setConfirmAction('rotate') }}
                  variant="outline" className="min-h-11 border-destructive text-destructive hover:text-destructive"
                >
                  {labels.rotate}
                </Button>
              ) : (
                <Button
                  type="submit" name="action" value="create"
                  disabled={busy}
                  onClick={(event) => { event.preventDefault(); void run('create', { consentText: consentForm.getFieldValue('consent') ?? '' }) }}
                  className="min-h-11"
                >
                  {busyAction === 'create' ? labels.creating : labels.create}
                </Button>
              )}
            </div>
          </form>

          {confirmAction ? (
            <Alert variant="warning" ref={confirmRef} tabIndex={-1} role="alert" className="mt-6 outline-none">
              <span>{confirmAction === 'rotate' ? labels.rotateConfirm : labels.disableConfirm}</span>
              <div className="flex flex-wrap gap-3">
                <Button
                  type="button"
                  disabled={busy}
                  onClick={() => void run(confirmAction, confirmAction === 'rotate' ? { consentText: consentForm.getFieldValue('consent') ?? '', confirmed: true } : { confirmed: true })}
                  variant="destructive" className="min-h-11"
                >
                  {confirmAction === 'rotate'
                    ? (busyAction === 'rotate' ? labels.rotating : labels.confirmRotate)
                    : (busyAction === 'disable' ? labels.disabling : labels.confirmDisable)}
                </Button>
                <Button
                  type="button"
                  disabled={busy}
                  onClick={() => setConfirmAction(null)}
                  variant="outline" className="min-h-11"
                >
                  {labels.cancel}
                </Button>
              </div>
            </Alert>
          ) : null}

          {context.active ? (
            <div className="mt-6">
              <Button
                type="button"
                disabled={busy}
                onClick={(event) => { event.preventDefault(); setConfirmAction('disable') }}
                variant="outline" className="min-h-11 border-destructive text-destructive hover:text-destructive"
              >
                {labels.disable}
              </Button>
            </div>
          ) : null}
        </div>
      </section>

      <section aria-labelledby="intake-delivery-title" className={panelVariants({ className: 'p-0' })}>
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h2 id="intake-delivery-title" className={headingSectionClass}>{labels.delivery}</h2>
          <p className="mt-4">{labels.deliveryHelp}</p>
          <div className="mt-4 flex flex-wrap gap-3">
            <Link className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} to="/workspaces/$workspaceId/settings/email" params={{ workspaceId: String(workspaceId) }}>{labels.emailSettings}</Link>
            <Link className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} to="/workspaces/$workspaceId/clients" params={{ workspaceId: String(workspaceId) }}>{labels.viewClients}</Link>
          </div>
        </div>
      </section>
    </div>
  )
}
