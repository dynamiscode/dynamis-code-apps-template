import { Alert } from '../../../../components/ui/alert'
import { Button } from '../../../../components/ui/button'
import { Input } from '../../../../components/ui/input'
import { busyFormOptions, useAppForm } from '../../../../lib/app-form'
import { useSelector } from '@tanstack/react-form'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, getRouteApi, redirect } from '@tanstack/react-router'
import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import {
  createWorkspaceAPIToken,
  revokeWorkspaceAPIToken,
  workspaceAPITokensOptions,
  type WorkspaceAPITokensView,
} from '../../../../server/workspace-tokens'
import type { WorkspaceAPITokenItem } from '../../../../server/private-ui-types'
import { confirmedAction } from '../../../../confirmed-action'
import { handleWorkspaceTokenForm } from '../../../../server/workspace-token-form'

type Locale = 'en' | 'es'

// Legacy token strings, kept word for word in both locales.
const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'API tokens', settingsAccess: 'Access & integrations',
    description: 'Create limited credentials for integrations. Copy each secret when it appears; it cannot be viewed again.',
    signedOut: 'Sign in to manage API tokens.',
    denied: 'Workspace not available', deniedBody: 'This workspace is not available with your current permissions.',
    secretWarning: 'Copy this token now. It will not be shown again. To replace it, create a new token, update your integration, then revoke this token.',
    copySecret: 'Copy this token now', copy: 'Copy', copied: 'Copied',
    create: 'Create token', creating: 'Creating…', name: 'Name', scopes: 'Scopes', expiration: 'Expiration', optional: '(optional)',
    noScopes: 'No scopes are available with your current permissions.',
    empty: 'No API tokens yet.', status: 'Status', active: 'active', revoked: 'revoked', expired: 'expired',
    created: 'Created', expires: 'Expires', noExpiration: 'No expiration', lastUsed: 'Last used',
    revoke: 'Revoke', revokeConfirm: 'Revoke this token? Clients using it stop working.',
    scopeWorkspaceRead: 'Workspace read', scopeResourcesRead: 'Resources read', scopeWorkspaceUpdate: 'Workspace update',
    scopeResourcesWrite: 'Resources write', scopeWorkspaceExport: 'Workspace export',
    checkFields: 'Check the highlighted fields, then try again.',
    createFailed: 'The token could not be created.',
    scopeUnavailable: 'A selected scope is no longer available. The available scopes have been refreshed.',
    revokeFailed: 'The token could not be revoked.',
    stale: 'That token is no longer available. The list has been refreshed.',
    confirmRequired: 'Confirm token revocation to continue.',
    failure: 'The request could not be processed. Review the current list and try again.',
  },
  es: {
    title: 'Tokens de API', settingsAccess: 'Acceso e integraciones',
    description: 'Crea credenciales limitadas para integraciones. Copia cada secreto cuando aparezca; no podrás volver a verlo.',
    signedOut: 'Inicia sesión para gestionar los tokens de API.',
    denied: 'Espacio de trabajo no disponible', deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    secretWarning: 'Copia este token ahora. No se mostrará de nuevo. Para reemplazarlo, crea otro token, actualiza la integración y revoca este token.',
    copySecret: 'Copia este token ahora', copy: 'Copiar', copied: 'Copiado',
    create: 'Crear token', creating: 'Creando…', name: 'Nombre', scopes: 'Permisos', expiration: 'Vencimiento', optional: '(opcional)',
    noScopes: 'No hay permisos disponibles con tus permisos actuales.',
    empty: 'Aún no hay tokens de API.', status: 'Estado', active: 'activo', revoked: 'revocado', expired: 'vencido',
    created: 'Creada', expires: 'Vence', noExpiration: 'Sin vencimiento', lastUsed: 'Último uso',
    revoke: 'Revocar', revokeConfirm: '¿Revocar este token? Los clientes que lo usan dejarán de funcionar.',
    scopeWorkspaceRead: 'Lectura del espacio de trabajo', scopeResourcesRead: 'Lectura de recursos', scopeWorkspaceUpdate: 'Actualización del espacio de trabajo',
    scopeResourcesWrite: 'Actualización de recursos', scopeWorkspaceExport: 'Exportación del espacio de trabajo',
    checkFields: 'Comprueba los campos marcados e inténtalo de nuevo.',
    createFailed: 'No se pudo crear el token.',
    scopeUnavailable: 'Uno de los permisos seleccionados ya no está disponible. Los permisos disponibles se actualizaron.',
    revokeFailed: 'No se pudo revocar el token.',
    stale: 'Ese token ya no está disponible. La lista se actualizó.',
    confirmRequired: 'Confirma la revocación del token para continuar.',
    failure: 'No se pudo procesar la solicitud. Revisa la lista actual e inténtalo de nuevo.',
  },
}

const SPECIAL_SCOPES: Record<string, string> = {
  'workspace:read': 'scopeWorkspaceRead', 'resources:read': 'scopeResourcesRead',
  'workspace:update': 'scopeWorkspaceUpdate', 'resources:write': 'scopeResourcesWrite',
  'workspace:export': 'scopeWorkspaceExport',
}

const GROUPS: Record<Locale, Record<string, string>> = {
  en: {
    audit: 'Audit history', bookings: 'Bookings', catalog_entries: 'Catalog entries', client_fields: 'Client fields',
    clients: 'Clients', currencies: 'Currencies', engagement_stages: 'Engagement stages', engagements: 'Engagements',
    expense_categories: 'Expense categories', exports: 'Exports', files: 'Files', invitations: 'Invitations',
    member_tokens: "Other members' tokens", members: 'Members', payment_methods: 'Payment methods', prices: 'Prices',
    provisioning: 'Provisioning', public_intake: 'Public intake', roles: 'Roles', scheduling_resources: 'Scheduling resources',
    shared_views: 'Shared views', transaction_totals: 'Transaction totals', transactions: 'Transactions',
    webhooks: 'Webhooks', working_hours: 'Working hours', workspace: 'Workspace settings', workspace_email: 'Workspace email',
  },
  es: {
    audit: 'Historial de auditoría', bookings: 'Reservas', catalog_entries: 'Elementos del catálogo', client_fields: 'Campos de clientes',
    clients: 'Clientes', currencies: 'Monedas', engagement_stages: 'Etapas de gestión', engagements: 'Gestiones',
    expense_categories: 'Categorías de gastos', exports: 'Exportaciones', files: 'Archivos', invitations: 'Invitaciones',
    member_tokens: 'Tokens de otros miembros', members: 'Miembros', payment_methods: 'Métodos de pago', prices: 'Precios',
    provisioning: 'Aprovisionamiento', public_intake: 'Solicitud pública', roles: 'Roles', scheduling_resources: 'Recursos de agenda',
    shared_views: 'Vistas compartidas', transaction_totals: 'Totales de transacciones', transactions: 'Transacciones',
    webhooks: 'Webhooks', working_hours: 'Horario de trabajo', workspace: 'Configuración del espacio', workspace_email: 'Correo del espacio',
  },
}

const ACTIONS: Record<Locale, Record<string, string>> = {
  en: {
    archive: 'Archive', assign: 'Assign', create: 'Create', delete: 'Delete', manage: 'Manage',
    manage_others: 'Manage', read: 'Read', resend: 'Resend', restore: 'Restore', rotate: 'Rotate', update: 'Update', void: 'Void',
  },
  es: {
    archive: 'Archivar', assign: 'Asignar', create: 'Crear', delete: 'Eliminar', manage: 'Administrar',
    manage_others: 'Administrar', read: 'Leer', resend: 'Reenviar', restore: 'Restaurar', rotate: 'Rotar', update: 'Actualizar', void: 'Anular',
  },
}

const rootApi = getRouteApi('__root__')

// ROUTER-16 pattern (audit/members): outlet-local skeleton; the root
// AppShell chrome stays mounted while this route's loader/suspense settles.
function RoutePending() {
  return (
    <div aria-busy="true" className="mx-auto max-w-xl p-6">
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <span className="sr-only">Loading…</span>
    </div>
  )
}

export const Route = createFileRoute('/workspaces/$workspaceId/settings/tokens')({
  server: { handlers: { POST: ({ request, params }) => handleWorkspaceTokenForm(request, Number(params.workspaceId), 'tokens') } },
  head: () => ({ meta: [{ title: 'API tokens' }] }),
  loader: async ({ params, context }) => {
    const workspaceId = Number(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/settings/tokens`
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { status: 'denied' as const }
    // QUERY-17: API tokens are critical page data, so await (no .catch
    // noop); a failed load propagates to the error boundary as before.
    // Signed-out redirect preserved exactly, now on the prefetched result.
    const result = await context.queryClient.query(workspaceAPITokensOptions({ workspaceId }))
    if (result.status === 'signed-out') {
      throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
    }
    return result
  },
  pendingComponent: RoutePending,
  component: WorkspaceAPITokensPage,
})

function defaultExpiry(): string {
  const date = new Date()
  date.setUTCDate(date.getUTCDate() + 90)
  return date.toISOString().slice(0, 10)
}

function formatTime(locale: Locale, iso: string): string {
  return new Intl.DateTimeFormat(locale === 'es' ? 'es-ES' : 'en-US', {
    year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false, timeZone: 'UTC',
  }).format(new Date(iso)) + ' UTC'
}

function formatDate(locale: Locale, iso: string): string {
  return new Intl.DateTimeFormat(locale === 'es' ? 'es-ES' : 'en-US', {
    year: 'numeric', month: '2-digit', day: '2-digit', timeZone: 'UTC',
  }).format(new Date(iso))
}

function WorkspaceAPITokensPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const routeWorkspaceId = Number(params.workspaceId)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided denied view here instead of querying. Valid ids
  // render via WorkspaceAPITokensContent, whose options the loader
  // already prefetched through queryClient.query (awaited, mandatory
  // above), so the suspense read resolves synchronously on SSR and on
  // client navigation alike.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <WorkspaceAPITokensStatusView data={loaderData} />
  }
  return <WorkspaceAPITokensContent routeWorkspaceId={routeWorkspaceId} />
}

function WorkspaceAPITokensStatusView({ data }: { data: WorkspaceAPITokensView }) {
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }
  return null
}

function WorkspaceAPITokensContent({ routeWorkspaceId }: { routeWorkspaceId: number }) {
  const params = Route.useParams()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). denied arrives as a
  // resolved value, not a throw, so its branch below renders unchanged;
  // only a failed load throws, to the same boundary as the loader await.
  const { data } = useSuspenseQuery(workspaceAPITokensOptions({ workspaceId: routeWorkspaceId }))
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const queryClient = useQueryClient()
  const errorRef = useRef<HTMLDivElement>(null)
  const secretRef = useRef<HTMLInputElement>(null)

  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [fields, setFields] = useState<Record<string, string>>({})
  const [secret, setSecret] = useState('')
  const [copied, setCopied] = useState(false)

  const context = data.status === 'ok' ? data.context : null
  const workspaceId = context ? context.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''
  const createForm = useAppForm(busyFormOptions({
    busyKey: 'create', setBusy,
    defaultValues: { name: '', scopes: [] as string[], expiresAt: defaultExpiry() },
    onSubmit: async (value) => {
      if (!context) return
      const body: { name: string; scopes: string[]; expiresAt?: string } = {
        name: value.name.trim(), scopes: value.scopes,
      }
      if (value.expiresAt.trim() !== '') body.expiresAt = value.expiresAt.trim()
      await applyOutcome(createWorkspaceAPIToken({ data: { workspaceId, body, csrf } }), async (result) => {
        setSecret(result.secret ?? '')
        setCopied(false)
        createForm.setFieldValue('name', '')
        createForm.setFieldValue('scopes', [])
        createForm.setFieldValue('expiresAt', defaultExpiry())
        await queryClient.invalidateQueries({ queryKey: ['workspace-api-tokens', { workspaceId: routeWorkspaceId }] })
      }, 'create')
    },
  }))

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  const scopeLabel = (permission: string, group?: string, action?: string): string => {
    const special = SPECIAL_SCOPES[permission]
    if (special) return labels[special] ?? permission
    const [splitGroup, splitAction] = group && action ? [group, action] : permission.split(':', 2)
    if (splitGroup && splitAction)
      return `${GROUPS[locale][splitGroup] ?? splitGroup} — ${ACTIONS[locale][splitAction] ?? splitAction}`
    return permission
  }

  async function applyOutcome(
    outcome: Promise<{ status: number; result: { secret?: string } | null; problem: { code?: string; fields?: Record<string, string> } | null }>,
    onSuccess: (result: { secret?: string }) => Promise<void> | void,
    kind: 'create' | 'revoke',
  ): Promise<boolean> {
    try {
      const result = await outcome
      if (result.status === 401) {
        const returnTo = `/workspaces/${workspaceId}/settings/tokens`
        window.location.href = `/login?return_to=${encodeURIComponent(returnTo)}`
        return false
      }
      if (result.status === 200 && result.result) {
        setError(null)
        setFields({})
        await onSuccess(result.result)
        return true
      }
      const code = result.problem?.code
      const resultFields = result.problem?.fields ?? {}
      setFields(resultFields)
      if (Object.keys(resultFields).length > 0) setError(labels.checkFields)
      else if (code === 'confirmation-required') setError(labels.confirmRequired)
      else if (code === 'token-not-found') setError(labels.stale)
      else if (code === 'forbidden' && kind === 'create') setError(labels.scopeUnavailable)
      else if (kind === 'create') setError(labels.createFailed)
      else if (code === 'forbidden') setError(labels.failure)
      else setError(labels.revokeFailed)
      await queryClient.invalidateQueries({ queryKey: ['workspace-api-tokens', { workspaceId: routeWorkspaceId }] })
      return false
    } catch {
      setError(kind === 'create' ? labels.createFailed : labels.failure)
      return false
    } finally {
      setBusy(null)
    }
  }

  async function onRevoke(token: WorkspaceAPITokenItem, confirmed: boolean): Promise<boolean> {
    let succeeded = false
    await confirmedAction(busy === null && confirmed, async () => {
      setBusy(`revoke:${token.id}`)
      succeeded = await applyOutcome(
        revokeWorkspaceAPIToken({ data: { workspaceId, tokenId: token.id, confirm: true, csrf } }),
        async () => { await queryClient.invalidateQueries({ queryKey: ['workspace-api-tokens', { workspaceId: routeWorkspaceId }] }) },
        'revoke',
      )
    })
    return succeeded
  }

  async function copySecret() {
    if (secret === '') return
    try {
      await navigator.clipboard.writeText(secret)
      setCopied(true)
    } catch {
      secretRef.current?.select()
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <div>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1 text-sm opacity-80">{labels.settingsAccess}</p>
        {context ? <p className="mt-1 text-sm opacity-80">{context.workspaceName}</p> : null}
      </div>
      <p className="settings-intro">{labels.description}</p>

      {error ? (
        <Alert variant="destructive" ref={errorRef} tabIndex={-1} role="alert" className="outline-none">
          <span>{error}</span>
        </Alert>
      ) : null}

      {secret ? (
        <section aria-labelledby="token-secret-title" className="flex flex-col rounded-2xl min-w-0 bg-background shadow-xl">
          <div className="flex flex-col gap-2 flex flex-col gap-2 p-6 sm:p-8" role="status">
            <h2 id="token-secret-title" className="text-lg font-semibold">{labels.secretWarning}</h2>
            <label htmlFor="token-secret" className="sr-only">{labels.copySecret}</label>
            <div className="flex flex-wrap gap-2">
              <Input
                id="token-secret" ref={secretRef} type="text" readOnly value={secret}
                aria-label={labels.copySecret} className="min-h-11 w-full max-w-xl break-all"
              />
              <Button type="button" variant="outline" className="min-h-11" onClick={() => void copySecret()}>
                {copied ? labels.copied : labels.copy}
              </Button>
            </div>
          </div>
        </section>
      ) : null}

      {context ? (
        <section aria-labelledby="token-create-title" className="flex flex-col rounded-2xl min-w-0 bg-background shadow-xl">
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h2 id="token-create-title" className="text-lg font-semibold">{labels.create}</h2>
            <form
              method="post"
              action={`/workspaces/${workspaceId}/settings/tokens`}
              className="mt-4 flex flex-col gap-4"
              onSubmit={(event) => { event.preventDefault(); void createForm.handleSubmit() }}
            >
              <input type="hidden" name="csrf" value={csrf} />
              <input type="hidden" name="action" value="create" />
              <div>
                <createForm.AppField name="name">
                  {(field) => (
                    <field.TextField
                      id="token-name" name="name" type="text" required maxLength={100} autoComplete="off" data-trim="true"
                      label={labels.name} labelClassName="mt-1 block font-medium"
                      error={fields.name ?? null} className="min-h-11 w-full max-w-md"
                    />
                  )}
                </createForm.AppField>
              </div>
              <fieldset aria-describedby={fields.scopes ? 'token-scopes-error' : undefined}>
                <legend className="font-medium">{labels.scopes}</legend>
                {context.scopes.length === 0 ? (
                  <p className="mt-2 text-sm opacity-80">{labels.noScopes}</p>
                ) : (
                  <div className="mt-2 flex flex-col gap-2">
                    <createForm.AppField name="scopes">
                      {(field) => context.scopes.map((entry) => (
                        <field.CheckboxField
                          key={entry.permission}
                          id={`token-scope-${entry.permission.replace(/[^a-zA-Z0-9_-]/g, '-')}`}
                          name="scope" value={entry.permission}
                          label={scopeLabel(entry.permission, entry.group, entry.action)}
                          aria-invalid={fields.scopes ? true : undefined}
                        />
                      ))}
                    </createForm.AppField>
                  </div>
                )}
                {fields.scopes ? <p id="token-scopes-error" className="text-destructive mt-1 text-sm">{fields.scopes}</p> : null}
              </fieldset>
              <div>
                <createForm.AppField name="expiresAt">
                  {(field) => (
                    <field.TextField
                      id="token-expiry" name="expires_at" type="date"
                      label={`${labels.expiration} ${labels.optional}`} labelClassName="mt-1 block font-medium"
                      error={fields.expiresAt ?? null} className="min-h-11 w-full max-w-md"
                    />
                  )}
                </createForm.AppField>
              </div>
              <div>
                <createForm.SubmitButton className="min-h-11" disabled={busy !== null} pendingChildren={labels.creating}>
                  {labels.create}
                </createForm.SubmitButton>
              </div>
            </form>
          </div>
        </section>
      ) : null}

      {context ? (
        <section aria-labelledby="token-list-title" className="flex flex-col rounded-2xl min-w-0 bg-background shadow-xl">
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h2 id="token-list-title" className="text-lg font-semibold">{labels.title}</h2>
            {context.tokens.length === 0 ? (
              <p className="mt-4">{labels.empty}</p>
            ) : (
              <ul className="mt-4 grid list-none gap-4 p-0">
                {context.tokens.map((token) => (
                  <li key={token.id} className="flex flex-col rounded-2xl  min-w-0 bg-muted px-4 py-3">
                    <div className="flex flex-wrap items-start justify-between gap-4">
                      <div className="min-w-0">
                        <strong className="break-words">{token.name}</strong>
                        <p className="mt-1 break-words">{token.scopes.map((permission) => scopeLabel(permission)).join(', ')}</p>
                        <p className="mt-1 text-sm">
                          {labels.created} {formatTime(locale, token.createdAt)}
                          {' — '}{labels.status}: {labels[token.status] ?? token.status}
                        </p>
                        <p className="text-sm">
                          {labels.expires}: {token.expiresAt ? formatDate(locale, token.expiresAt) : labels.noExpiration}
                          {token.lastUsedAt ? <>{' — '}{labels.lastUsed} {formatTime(locale, token.lastUsedAt)}</> : null}
                        </p>
                      </div>
                      {token.status === 'active' ? (
                        <RevokeTokenForm
                          token={token} csrf={csrf} workspaceId={workspaceId} busy={busy !== null}
                          revokeLabel={labels.revoke} revokeConfirmLabel={labels.revokeConfirm}
                          onRevoke={onRevoke}
                        />
                      ) : null}
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </section>
      ) : null}
    </div>
  )
}

function RevokeTokenForm(props: {
  token: WorkspaceAPITokenItem
  csrf: string
  workspaceId: number
  busy: boolean
  revokeLabel: string
  revokeConfirmLabel: string
  onRevoke: (token: WorkspaceAPITokenItem, confirmed: boolean) => Promise<boolean>
}) {
  const { token, csrf, workspaceId, busy, revokeLabel, revokeConfirmLabel, onRevoke } = props
  const form = useAppForm({
    defaultValues: { confirm: false },
    onSubmit: async ({ value }) => {
      if (await onRevoke(token, value.confirm)) form.setFieldValue('confirm', false)
    },
  })
  const confirmed = useSelector(form.store, (state) => state.values.confirm)
  return (
    <form
      method="post"
      action={`/workspaces/${workspaceId}/settings/tokens`}
      onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }}
      className="flex flex-wrap items-center gap-2"
      data-webmcp-tool="token-revoke-v1" data-webmcp-id={token.id}
    >
      <input type="hidden" name="csrf" value={csrf} />
      <input type="hidden" name="action" value="revoke" />
      <input type="hidden" name="token_id" value={token.id} />
      <form.AppField name="confirm">
        {(field) => (
          <field.CheckboxField
            id={`revoke-confirm-${token.id}`}
            data-webmcp-control=""
            name="confirm" value="yes" required
            label={revokeConfirmLabel}
            aria-label={`${revokeConfirmLabel} ${token.name}`}
          />
        )}
      </form.AppField>
      <form.SubmitButton
        data-webmcp-control=""
        data-webmcp-focus-disabled=""
        variant="outline" className="min-h-11"
        disabled={busy}
        aria-disabled={busy || confirmed !== true}
        aria-label={`${revokeLabel}: ${token.name}`}
      >
        {revokeLabel}
      </form.SubmitButton>
    </form>
  )
}
