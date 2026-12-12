import { Alert } from '../../../../../components/ui/alert'
import { NativeSelect } from '../../../../../components/ui/native-select'
import { Checkbox } from '../../../../../components/ui/checkbox'
import { Button, buttonVariants } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'
import { useEffect, useRef, useState } from 'react'
import { useForm, useSelector } from '@tanstack/react-form'
import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import { Link, createFileRoute } from '@tanstack/react-router'
import { RoutePending, InvalidIdScreen } from '../../../../../lib/route-boundaries'
import { parseRouteId } from '../../../../../lib/route-id'
import { goToLogin, throwSignedOut } from '../../../../../lib/auth-redirects'
import { createLabels, withCommonLabels, formatTime, useLocale, useLabels } from '../../../../../lib/locale'
import { applyProblem, CsrfHidden, FIELD_CLASS } from '../../../../../lib/app-form'
import {
  createWorkspaceWebhook,
  deleteWorkspaceWebhook,
  rotateWorkspaceWebhookSecret,
  workspaceWebhooksOptions,
} from '../../../../../server/webhooks'
import {headingPageClass, headingSectionClass, MUTED_TEXT} from '../../../../../lib/table-classes'
import { handleWebhookForm } from '../../../../../server/webhooks-form'
import type { WorkspaceWebhookItem } from '../../../../../server/private-ui-types'


// Legacy webhook strings, kept word for word in both locales.
const LABELS = withCommonLabels({
    title: 'Webhooks',    description: 'Send selected workspace events to an HTTPS endpoint you control.',
    signedOut: 'Sign in to manage webhooks.',
    newWebhook: 'New webhook', create: 'Create webhook', creating: 'Creating webhook…',
    name: 'Name', endpoint: 'HTTPS endpoint',
    endpointHelp: 'Use an HTTPS URL. HTTP is allowed only for localhost during local development.',
    token: 'API token', tokenSelect: 'Select an API token',
    tokenHelp: 'Choose your API token with clients:read. Add client_fields:read to include custom values. Create a token in API tokens if needed.',
    events: 'Item events', eventsHelp: 'Choose at least one event.',
    registered: 'Registered webhooks', none: 'No webhooks yet.', created: 'Created',
    viewDeliveries: 'View delivery history', rotate: 'Rotate secret', delete: 'Delete webhook',
    deleteConfirm: 'Delete this webhook? Delivery history will also be removed.',
    deleteConfirmationRequired: 'Confirm that you want to delete this webhook and its delivery history.',
    rotateConfirm: 'Rotating replaces the secret, but you cannot retrieve the new secret without webhook read access. The receiver may stop accepting deliveries.',
    confirm: 'Confirm', cancel: 'Cancel',
    secretWarning: 'Copy this webhook secret now. It will not be shown again. If lost or exposed, rotate the secret.',
    secretLabel: 'Webhook secret', copySecret: 'Copy this webhook secret', copy: 'Copy', copied: 'Copied',
    secretKeyMissingTitle: 'Webhook configuration required',
    secretKeyMissing: 'Webhook creation and rotation are unavailable because ENCRYPTION_KEY is not configured. Set it and restart the server.',
    authorityActive: 'Delivery authorization active.',
    authorityMissing: 'Credential missing. Delete and recreate this webhook with an active credential.',
    authorityRevoked: 'Credential revoked. Delete and recreate this webhook with an active credential.',
    authorityExpired: 'Credential expired. Delete and recreate this webhook with an active credential.',
    authorityForbidden: 'Delivery authorization unavailable. Check the credential’s access, or recreate this webhook.',
    nameInvalid: 'Enter a webhook name up to 100 characters.',
    urlInvalid: 'Enter a valid HTTPS endpoint URL.',
    eventsInvalid: 'Choose at least one supported event.',
    tokenInvalid: 'Select an API token with clients:read access.',
    limitReached: 'The workspace webhook limit was reached. Delete one before retrying.',
    notFound: 'The webhook could not be found. The list has been refreshed.',
    failure: 'The webhook could not be processed. Review the current list and try again.',
    checkFields: 'Check the highlighted fields, then try again.',
    tableScroll: 'Scroll horizontally, or focus the table and use the arrow keys.',
}, {
    title: 'Webhooks',    description: 'Envía los eventos seleccionados del espacio de trabajo a un endpoint HTTPS que controles.',
    signedOut: 'Inicia sesión para gestionar los webhooks.',
    newWebhook: 'Nuevo webhook', create: 'Crear webhook', creating: 'Creando webhook…',
    name: 'Nombre', endpoint: 'Endpoint HTTPS',
    endpointHelp: 'Usa una URL HTTPS. HTTP solo se permite para localhost durante el desarrollo local.',
    token: 'Token de API', tokenSelect: 'Selecciona un token de API',
    tokenHelp: 'Elige tu token de API con clients:read. Añade client_fields:read para incluir valores personalizados. Si hace falta, crea un token en Tokens de API.',
    events: 'Eventos de elementos', eventsHelp: 'Elige al menos un evento.',
    registered: 'Webhooks registrados', none: 'Aún no hay webhooks.', created: 'Creado',
    viewDeliveries: 'Ver historial de entregas', rotate: 'Rotar secreto', delete: 'Eliminar webhook',
    deleteConfirm: '¿Eliminar este webhook? También se eliminará el historial de entregas.',
    deleteConfirmationRequired: 'Confirma que quieres eliminar este webhook y su historial de entregas.',
    rotateConfirm: 'Rotar reemplaza el secreto, pero no podrás recuperar el nuevo secreto sin acceso de lectura al webhook. El receptor puede dejar de aceptar entregas.',
    confirm: 'Confirmar', cancel: 'Cancelar',
    secretWarning: 'Copia ahora este secreto del webhook. No se mostrará de nuevo. Si lo pierdes o queda expuesto, rota el secreto.',
    secretLabel: 'Secreto del webhook', copySecret: 'Copia este secreto del webhook', copy: 'Copiar', copied: 'Copiado',
    secretKeyMissingTitle: 'Se requiere configuración del webhook',
    secretKeyMissing: 'La creación y rotación de webhooks no están disponibles porque ENCRYPTION_KEY no está configurada. Defínela y reinicia el servidor.',
    authorityActive: 'Autorización de entrega activa.',
    authorityMissing: 'Falta la credencial. Elimina y vuelve a crear este webhook con una credencial activa.',
    authorityRevoked: 'Credencial revocada. Elimina y vuelve a crear este webhook con una credencial activa.',
    authorityExpired: 'Credencial caducada. Elimina y vuelve a crear este webhook con una credencial activa.',
    authorityForbidden: 'Autorización de entrega no disponible. Comprueba el acceso de la credencial o vuelve a crear este webhook.',
    nameInvalid: 'Escribe un nombre de webhook de hasta 100 caracteres.',
    urlInvalid: 'Escribe una URL de endpoint HTTPS válida.',
    eventsInvalid: 'Elige al menos un evento compatible.',
    tokenInvalid: 'Selecciona un token de API con acceso clients:read.',
    limitReached: 'Se alcanzó el límite de webhooks del espacio de trabajo. Elimina uno antes de reintentar.',
    notFound: 'No se encontró el webhook. La lista se actualizó.',
    failure: 'No se pudo procesar el webhook. Revisa la lista actual e inténtalo de nuevo.',
    checkFields: 'Comprueba los campos marcados e inténtalo de nuevo.',
    tableScroll: 'Desplázate horizontalmente o enfoca la tabla y usa las teclas de flecha.',
  })



export const Route = createFileRoute('/workspaces/$workspaceId/settings/webhooks/')({
  head: () => ({ meta: [{ title: 'Webhooks' }] }),
  server: { handlers: { POST: ({ request, params }) => handleWebhookForm(request, params.workspaceId) } },
  loader: async ({ params, context }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/settings/webhooks`
    if (workspaceId === null) return { status: 'denied' as const }
    // QUERY-17: webhooks list is critical page data (incl. CSRF for the
    // A13 form), so await (no .catch noop); signed-out redirect preserved.
    // QUERY-10: this await is also the mandatory prefetch for
    // useSuspenseQuery in the component.
    const result = await context.queryClient.query(workspaceWebhooksOptions({ workspaceId }))
    if (result.status === 'signed-out') {
      throwSignedOut({ returnTo })
    }
    return result
  },
  pendingComponent: RoutePending,
  component: WorkspaceWebhooksPage,
})


function WorkspaceWebhooksPage() {
  const params = Route.useParams()
  const routeWorkspaceId = Number(params.workspaceId)
  const labels = useLabels(LABELS)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id guard renders here, before any loader-dependent render,
  // instead of querying. The loader still early-returns the same
  // 'denied' for invalid ids (untouched), so InvalidIdScreen shows
  // exactly today's denied screen. Valid ids render via
  // WorkspaceWebhooksContent (all hooks live there), whose options the
  // loader already prefetched through queryClient.query. Signed-out
  // never reaches the component (loader redirects above); the
  // resolved-value branch in Content stays for parity.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  return <WorkspaceWebhooksContent routeWorkspaceId={routeWorkspaceId} />
}

function WorkspaceWebhooksContent({ routeWorkspaceId }: { routeWorkspaceId: number }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). denied arrives as a
  // resolved value, not a throw, so its branch below renders unchanged.
  const { data } = useSuspenseQuery(workspaceWebhooksOptions({ workspaceId: routeWorkspaceId }))
  const params = Route.useParams()
  const locale = useLocale()
  const labels = LABELS[locale]
  const queryClient = useQueryClient()
  const errorRef = useRef<HTMLDivElement>(null)
  const secretRef = useRef<HTMLInputElement>(null)

  const [busy, setBusy] = useState<string | null>(null)
  // Stash set by onSubmitAsync (the mutation call); onSubmit only handles success side-effects.
  const createOutcomeRef = useRef<{ kind: 'created'; secret: string } | { kind: 'failed' } | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [fields, setFields] = useState<Record<string, string>>({})
  const [secret, setSecret] = useState('')
  const [copied, setCopied] = useState(false)
  const [confirmRotateId, setConfirmRotateId] = useState('')
  const [confirmDeleteId, setConfirmDeleteId] = useState('')

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  useEffect(() => { if (secret) secretRef.current?.select() }, [secret])

  const context = data.status === 'ok' ? data.context : null
  const workspaceId = context ? context.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''
  const supportedEvents = context?.supportedEvents ?? []
  const validateEvents = (value: string[]): string | undefined =>
    value.length === 0 || value.some((eventName) => !supportedEvents.includes(eventName)) ? labels.eventsInvalid : undefined

  const form = useForm({
    defaultValues: { name: '', url: '', tokenId: '', events: [] as string[] },
    validators: {
      // No peek endpoint in this slice: the mutation itself is the async submit check.
      // A thrown call degrades to a generic submit failure (no retry); native no-JS submit still validates server-side.
      onSubmitAsync: async ({ value }) => {
        createOutcomeRef.current = null
        setError(null); setFields({}); setSecret(''); setCopied(false)
        try {
          const outcome = await createWorkspaceWebhook({
            data: { workspaceId, csrf, body: { name: value.name, url: value.url, events: value.events, tokenId: value.tokenId } },
          })
          if (outcome.status === 201 && outcome.result) {
            createOutcomeRef.current = { kind: 'created', secret: outcome.result.secret }
            return undefined
          }
          createOutcomeRef.current = { kind: 'failed' }
          let capturedFields: Record<string, string> = {}
          applyProblem({
            problem: outcome.problem, status: outcome.status,
            codeMap: {
              'webhook-name-invalid': labels.checkFields,
              'webhook-url-invalid': labels.checkFields,
              'webhook-events-invalid': labels.checkFields,
              'webhook-token-invalid': labels.checkFields,
              'webhook-secret-key-missing': labels.secretKeyMissing,
              'webhook-limit-reached': labels.limitReached,
              'webhook-not-found': labels.notFound,
            },
            fieldMap: { name: labels.nameInvalid, url: labels.urlInvalid, events: labels.eventsInvalid, tokenId: labels.tokenInvalid },
            setFieldErrors: (errors) => { capturedFields = errors },
            fallback: labels.failure, setError,
            on401: () => goToLogin(`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/webhooks`),
            onMatch: ({ code }) => {
              if (code === 'webhook-name-invalid') capturedFields = { name: labels.nameInvalid }
              else if (code === 'webhook-url-invalid') capturedFields = { url: labels.urlInvalid }
              else if (code === 'webhook-events-invalid') capturedFields = { events: labels.eventsInvalid }
              else if (code === 'webhook-token-invalid') capturedFields = { tokenId: labels.tokenInvalid }
              else if (code === 'webhook-not-found') void queryClient.invalidateQueries({ queryKey: ['workspace-webhooks', { workspaceId }] })
            },
          })
          return Object.keys(capturedFields).length > 0 ? { fields: capturedFields } : undefined
        } catch {
          createOutcomeRef.current = { kind: 'failed' }
          setError(labels.failure)
          return undefined
        }
      },
    },
    onSubmit: async () => {
      const outcome = createOutcomeRef.current
      createOutcomeRef.current = null
      if (outcome?.kind !== 'created') return
      setSecret(outcome.secret)
      form.setFieldValue('name', '')
      form.setFieldValue('url', '')
      form.setFieldValue('tokenId', '')
      form.setFieldValue('events', [])
      await queryClient.invalidateQueries({ queryKey: ['workspace-webhooks', { workspaceId }] })
    },
  })
  const creating = useSelector(form.store, (state) => state.isSubmitting)
  const tokenIdValue = useSelector(form.store, (state) => state.values.tokenId)
  useEffect(() => {
    if (context && !tokenIdValue && context.tokens.length > 0) form.setFieldValue('tokenId', context.tokens[0].id)
  }, [context, tokenIdValue, form])

  if (data.status === 'denied') {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }

  const authorityLabel = (item: WorkspaceWebhookItem) => {
    switch (item.authorityStatus) {
      case 'missing': return labels.authorityMissing
      case 'revoked': return labels.authorityRevoked
      case 'expired': return labels.authorityExpired
      case 'forbidden': return labels.authorityForbidden
      default: return labels.authorityActive
    }
  }

  async function onRotate(item: WorkspaceWebhookItem) {
    setBusy(item.id); setError(null); setSecret(''); setCopied(false); setConfirmRotateId('')
    try {
      const outcome = await rotateWorkspaceWebhookSecret({ data: { workspaceId, webhookId: item.id, csrf } })
      if (outcome.status === 200 && outcome.result) {
        setSecret(outcome.result.secret)
        await queryClient.invalidateQueries({ queryKey: ['workspace-webhooks', { workspaceId }] })
      } else if (outcome.problem) {
        applyProblem({
          problem: outcome.problem, status: outcome.status,
          codeMap: {
            'webhook-name-invalid': labels.checkFields,
            'webhook-url-invalid': labels.checkFields,
            'webhook-events-invalid': labels.checkFields,
            'webhook-token-invalid': labels.checkFields,
            'webhook-secret-key-missing': labels.secretKeyMissing,
            'webhook-limit-reached': labels.limitReached,
            'webhook-not-found': labels.notFound,
          },
          fieldMap: { name: labels.nameInvalid, url: labels.urlInvalid, events: labels.eventsInvalid, tokenId: labels.tokenInvalid },
          setFieldErrors: setFields,
          fallback: labels.failure, setError,
          on401: () => goToLogin(`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/webhooks`),
          onMatch: ({ code }) => {
            if (code === 'webhook-name-invalid') setFields({ name: labels.nameInvalid })
            else if (code === 'webhook-url-invalid') setFields({ url: labels.urlInvalid })
            else if (code === 'webhook-events-invalid') setFields({ events: labels.eventsInvalid })
            else if (code === 'webhook-token-invalid') setFields({ tokenId: labels.tokenInvalid })
            else if (code === 'webhook-not-found') void queryClient.invalidateQueries({ queryKey: ['workspace-webhooks', { workspaceId }] })
          },
        })
      } else {
        setError(labels.failure)
      }
    } catch {
      setError(labels.failure)
    } finally {
      setBusy(null)
    }
  }

  async function onDelete(item: WorkspaceWebhookItem) {
    setBusy(item.id); setError(null); setSecret(''); setConfirmDeleteId('')
    try {
      const outcome = await deleteWorkspaceWebhook({ data: { workspaceId, webhookId: item.id, confirm: true, csrf } })
      if (outcome.status === 200 && outcome.result) {
        await queryClient.invalidateQueries({ queryKey: ['workspace-webhooks', { workspaceId }] })
      } else if (outcome.problem) {
        if (outcome.problem.code === 'webhook-delete-confirmation-required') {
          setError(labels.deleteConfirmationRequired)
        } else {
          applyProblem({
            problem: outcome.problem, status: outcome.status,
            codeMap: {
              'webhook-name-invalid': labels.checkFields,
              'webhook-url-invalid': labels.checkFields,
              'webhook-events-invalid': labels.checkFields,
              'webhook-token-invalid': labels.checkFields,
              'webhook-secret-key-missing': labels.secretKeyMissing,
              'webhook-limit-reached': labels.limitReached,
              'webhook-not-found': labels.notFound,
            },
            fieldMap: { name: labels.nameInvalid, url: labels.urlInvalid, events: labels.eventsInvalid, tokenId: labels.tokenInvalid },
            setFieldErrors: setFields,
            fallback: labels.failure, setError,
            on401: () => goToLogin(`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/webhooks`),
            onMatch: ({ code }) => {
              if (code === 'webhook-name-invalid') setFields({ name: labels.nameInvalid })
              else if (code === 'webhook-url-invalid') setFields({ url: labels.urlInvalid })
              else if (code === 'webhook-events-invalid') setFields({ events: labels.eventsInvalid })
              else if (code === 'webhook-token-invalid') setFields({ tokenId: labels.tokenInvalid })
              else if (code === 'webhook-not-found') void queryClient.invalidateQueries({ queryKey: ['workspace-webhooks', { workspaceId }] })
            },
          })
        }
      } else {
        setError(labels.failure)
      }
    } catch {
      setError(labels.failure)
    } finally {
      setBusy(null)
    }
  }

  async function copySecret() {
    if (!secret || !navigator.clipboard) return
    try {
      await navigator.clipboard.writeText(secret)
      setCopied(true)
    } catch {
      secretRef.current?.select()
    }
  }


  return (
    <div className="flex flex-col gap-6">
      <h1 className={headingPageClass}>{labels.title}</h1>
      <p className={MUTED_TEXT}>{labels.description}</p>

      {context && !context.secretKeyConfigured ? (
        <Alert variant="warning" role="alert" className="outline-none">
          <span><strong>{labels.secretKeyMissingTitle}.</strong> {labels.secretKeyMissing}</span>
        </Alert>
      ) : null}

      {error ? (
        <Alert variant="destructive" ref={errorRef} tabIndex={-1} role="alert" className="outline-none">
          <span>{error}</span>
        </Alert>
      ) : null}

      {secret ? (
        <div className="flex flex-col gap-2" role="status">
          <Alert role="none" variant="warning" className="outline-none"><span>{labels.secretWarning}</span></Alert>
          <label htmlFor="webhook-secret">{labels.secretLabel}</label>
          <div className="flex flex-wrap gap-2">
            <Input
              id="webhook-secret" ref={secretRef} type="text" readOnly value={secret}
              aria-label={labels.copySecret} className="min-h-11 w-full max-w-xl"
            />
            <Button type="button" variant="outline" className="min-h-11" onClick={() => void copySecret()}>
              {copied ? labels.copied : labels.copy}
            </Button>
          </div>
        </div>
      ) : null}

      {context?.canCreate ? (
        <section aria-labelledby="webhook-create-title" className="flex flex-col rounded-2xl bg-background shadow-xl">
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h2 id="webhook-create-title" className={headingSectionClass}>{labels.newWebhook}</h2>
            <form method="post" action={`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/webhooks/`} className="mt-4 flex flex-col gap-4" noValidate aria-busy={creating} onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}>
              <CsrfHidden token={csrf} />
              <input type="hidden" name="action" value="create" />
              <form.Field name="name">
                {(field) => {
                  const fieldError = (typeof field.state.meta.errors[0] === 'string' ? field.state.meta.errors[0] : undefined) ?? fields.name
                  return (
                    <div>
                      <label htmlFor="webhook-name" className="mt-1 block font-medium">{labels.name}</label>
                      <Input
                        id="webhook-name" name={field.name} type="text" maxLength={100} autoComplete="off"
                        value={field.state.value}
                        onChange={(event) => field.handleChange(event.target.value)} onBlur={field.handleBlur}
                        aria-invalid={fieldError ? true : undefined}
                        aria-describedby={fieldError ? 'webhook-name-error' : undefined}
                        className={FIELD_CLASS}
                      />
                      {fieldError ? <p id="webhook-name-error" className="text-destructive mt-1 text-sm">{fieldError}</p> : null}
                    </div>
                  )
                }}
              </form.Field>
              <form.Field name="url">
                {(field) => {
                  const fieldError = (typeof field.state.meta.errors[0] === 'string' ? field.state.meta.errors[0] : undefined) ?? fields.url
                  return (
                    <div>
                      <label htmlFor="webhook-url" className="mt-1 block font-medium">{labels.endpoint}</label>
                      <Input
                        id="webhook-url" name={field.name} type="text" inputMode="url" autoComplete="off"
                        value={field.state.value}
                        onChange={(event) => field.handleChange(event.target.value)} onBlur={field.handleBlur}
                        aria-invalid={fieldError ? true : undefined}
                        aria-describedby={fieldError ? 'webhook-url-error' : 'webhook-url-help'}
                        placeholder="https://example.com/hook"
                        className={FIELD_CLASS}
                      />
                      <p id="webhook-url-help" className="mt-1 text-sm opacity-80">{labels.endpointHelp}</p>
                      {fieldError ? <p id="webhook-url-error" className="text-destructive mt-1 text-sm">{fieldError}</p> : null}
                    </div>
                  )
                }}
              </form.Field>
              <form.Field name="tokenId">
                {(field) => {
                  const fieldError = (typeof field.state.meta.errors[0] === 'string' ? field.state.meta.errors[0] : undefined) ?? fields.tokenId
                  return (
                    <div>
                      <label htmlFor="webhook-token" className="mt-1 block font-medium">{labels.token}</label>
                      <NativeSelect
                        id="webhook-token" name="token_id" value={field.state.value}
                        onChange={(event) => field.handleChange(event.target.value)} onBlur={field.handleBlur}
                        aria-invalid={fieldError ? true : undefined}
                        aria-describedby={fieldError ? 'webhook-token-error' : 'webhook-token-help'}
                        className={FIELD_CLASS}
                      >
                        <option value="">{labels.tokenSelect}</option>
                        {context.tokens.map((token) => (
                          <option key={token.id} value={token.id}>{token.name} ({token.id})</option>
                        ))}
                      </NativeSelect>
                      <p id="webhook-token-help" className="mt-1 text-sm opacity-80">{labels.tokenHelp}</p>
                      {fieldError ? <p id="webhook-token-error" className="text-destructive mt-1 text-sm">{fieldError}</p> : null}
                    </div>
                  )
                }}
              </form.Field>
              <form.Field name="events" validators={{ onChange: ({ value }) => validateEvents(value), onSubmit: ({ value }) => validateEvents(value) }}>
                {(field) => {
                  const rawError = typeof field.state.meta.errors[0] === 'string' ? field.state.meta.errors[0] : undefined
                  const fieldError = (field.state.meta.isTouched ? rawError : undefined) ?? fields.events
                  return (
                    <fieldset aria-describedby="webhook-events-help">
                      <legend className="font-medium">{labels.events}</legend>
                      <p id="webhook-events-help" className="mt-1 text-sm opacity-80">{labels.eventsHelp}</p>
                      <div className="mt-2 flex flex-col gap-2">
                        {context.supportedEvents.map((eventName) => (
                          <label key={eventName} className="flex min-h-11 items-center gap-2">
                            <Checkbox name="events" value={eventName}
                              checked={field.state.value.includes(eventName)}
                              aria-invalid={fieldError ? true : undefined}
                              aria-describedby={fieldError ? 'webhook-events-error' : undefined}
                              onBlur={field.handleBlur}
                              onChange={(event) => field.handleChange(
                                event.target.checked ? [...field.state.value, eventName] : field.state.value.filter((value) => value !== eventName),
                              )}
                            />
                            <span>{eventName}</span>
                          </label>
                        ))}
                      </div>
                      {fieldError ? <p id="webhook-events-error" className="text-destructive mt-1 text-sm">{fieldError}</p> : null}
                    </fieldset>
                  )
                }}
              </form.Field>
              <div>
                <Button type="submit" className="min-h-11" disabled={busy !== null || creating}>
                  {creating ? labels.creating : labels.create}
                </Button>
              </div>
            </form>
          </div>
        </section>
      ) : null}

      {context?.canRead ? (
        <section aria-labelledby="webhooks-registered-title">
          <h2 id="webhooks-registered-title" className={headingSectionClass}>{labels.registered}</h2>
          {context.webhooks.length === 0 ? (
            <p className="mt-2 text-sm opacity-80">{labels.none}</p>
          ) : (
            <div className="mt-4 flex flex-col gap-4">
              {context.webhooks.map((item) => (
                <article key={item.id} className="flex flex-col rounded-2xl bg-background shadow-xl">
                  <div className="flex flex-col gap-2 p-6">
                    <h3 className="font-semibold">{item.name}</h3>
                    <p className={MUTED_TEXT}>{authorityLabel(item)}</p>
                    <p className="mt-2 break-all text-sm">
                      {labels.endpoint}: {item.url}
                    </p>
                    <p className="text-sm">
                      {labels.events}: {item.events.join(', ')}
                    </p>
                    <p className={MUTED_TEXT}>
                      {labels.created} {formatTime(locale, item.createdAt)}
                    </p>
                    <div className="mt-3 flex flex-wrap gap-2">
                      <Link className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} to="/workspaces/$workspaceId/settings/webhooks/$webhookId/deliveries" params={{ workspaceId: params.workspaceId, webhookId: item.id }}>{labels.viewDeliveries}</Link>
                      {context.canRotate ? (
                        <Button
                          type="button" variant="outline" className="min-h-11" disabled={busy !== null}
                          aria-expanded={confirmRotateId === item.id}
                          onClick={() => { setConfirmRotateId(confirmRotateId === item.id ? '' : item.id); setConfirmDeleteId('') }}
                        >
                          {labels.rotate}
                        </Button>
                      ) : null}
                      {context.canDelete ? (
                        <Button
                          type="button" variant="outline" className="min-h-11" disabled={busy !== null}
                          aria-expanded={confirmDeleteId === item.id}
                          onClick={() => { setConfirmDeleteId(confirmDeleteId === item.id ? '' : item.id); setConfirmRotateId('') }}
                        >
                          {labels.delete}
                        </Button>
                      ) : null}
                    </div>
                    <noscript>
                      {context.canRotate ? <details><summary>{labels.rotate}</summary><p>{labels.rotateConfirm}</p><form method="post" action={`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/webhooks/`}><CsrfHidden token={csrf} /><input type="hidden" name="id" value={item.id} /><input type="hidden" name="confirm" value="yes" /><button name="action" value="rotate">{labels.confirm}</button></form></details> : null}
                      {context.canDelete ? <details><summary>{labels.delete}</summary><p>{labels.deleteConfirm}</p><form method="post" action={`/workspaces/${encodeURIComponent(params.workspaceId)}/settings/webhooks/`}><CsrfHidden token={csrf} /><input type="hidden" name="id" value={item.id} /><input type="hidden" name="confirm" value="yes" /><button name="action" value="delete">{labels.confirm}</button></form></details> : null}
                    </noscript>
                    {confirmRotateId === item.id ? (
                      <Alert variant="warning" role="alert" className="mt-3 outline-none">
                        <span>{labels.rotateConfirm}</span>
                        <Button type="button" className="min-h-11" disabled={busy !== null} onClick={() => void onRotate(item)}>
                          {labels.confirm}
                        </Button>
                        <Button type="button" variant="outline" className="min-h-11" onClick={() => setConfirmRotateId('')}>
                          {labels.cancel}
                        </Button>
                      </Alert>
                    ) : null}
                    {confirmDeleteId === item.id ? (
                      <Alert variant="warning" role="alert" className="mt-3 outline-none">
                        <span>{labels.deleteConfirm}</span>
                        <Button type="button" variant="destructive" className="min-h-11" disabled={busy !== null} onClick={() => void onDelete(item)}>
                          {labels.confirm}
                        </Button>
                        <Button type="button" variant="outline" className="min-h-11" onClick={() => setConfirmDeleteId('')}>
                          {labels.cancel}
                        </Button>
                      </Alert>
                    ) : null}
                  </div>
                </article>
              ))}
            </div>
          )}
        </section>
      ) : null}
    </div>
  )
}
