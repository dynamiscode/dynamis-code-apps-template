import { cardClass } from '../../../../components/ui/card'
import { Checkbox } from '../../../../components/ui/checkbox'
import { alertVariants } from '../../../../components/ui/alert'
import { Input as ShadcnInput } from '../../../../components/ui/input'
import { DateInput } from '../../../../components/ui/date-input'
import { buttonVariants } from '../../../../components/ui/button'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, getRouteApi, redirect, useRouter } from '@tanstack/react-router'
import {
  createWorkspaceAPIToken,
  loadWorkspaceAPITokens,
  revokeWorkspaceAPIToken,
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

export const Route = createFileRoute('/workspaces/$workspaceId/settings/tokens')({
  server: { handlers: { POST: ({ request, params }) => handleWorkspaceTokenForm(request, Number(params.workspaceId), 'tokens') } },
  head: () => ({ meta: [{ title: 'API tokens' }] }),
  loader: ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/settings/tokens`
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'denied' as const })
    return loadWorkspaceAPITokens({ data: { workspaceId } }).then((result) => {
      if (result.status === 'signed-out') {
        throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
      }
      return result
    })
  },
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
  const data = Route.useLoaderData()
  const params = Route.useParams()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const router = useRouter()
  const errorRef = useRef<HTMLDivElement>(null)
  const secretRef = useRef<HTMLInputElement>(null)

  const [name, setName] = useState('')
  const [scopes, setScopes] = useState<string[]>([])
  const [expiry, setExpiry] = useState(defaultExpiry)
  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [fields, setFields] = useState<Record<string, string>>({})
  const [secret, setSecret] = useState('')
  const [copied, setCopied] = useState(false)
  const [revokeConfirmed, setRevokeConfirmed] = useState<Record<string, boolean>>({})

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  const context = data.status === 'ok' ? data.context : null
  const workspaceId = context ? context.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''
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
  ) {
    try {
      const result = await outcome
      if (result.status === 401) {
        const returnTo = `/workspaces/${workspaceId}/settings/tokens`
        window.location.href = `/login?return_to=${encodeURIComponent(returnTo)}`
        return
      }
      if (result.status === 200 && result.result) {
        setError(null)
        setFields({})
        await onSuccess(result.result)
        return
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
      await router.invalidate()
    } catch {
      setError(kind === 'create' ? labels.createFailed : labels.failure)
    } finally {
      setBusy(null)
    }
  }

  async function onCreate() {
    if (busy !== null || !context) return
    setBusy('create')
    const body: { name: string; scopes: string[]; expiresAt?: string } = {
      name: name.trim(), scopes,
    }
    if (expiry.trim() !== '') body.expiresAt = expiry.trim()
    await applyOutcome(createWorkspaceAPIToken({ data: { workspaceId, body, csrf } }), async (result) => {
      setSecret(result.secret ?? '')
      setCopied(false)
      setName('')
      setScopes([])
      setExpiry(defaultExpiry())
      await router.invalidate()
    }, 'create')
  }

  async function onRevoke(token: WorkspaceAPITokenItem) {
    await confirmedAction(busy === null && revokeConfirmed[token.id] === true, async () => {
      setBusy(`revoke:${token.id}`)
      await applyOutcome(
        revokeWorkspaceAPIToken({ data: { workspaceId, tokenId: token.id, confirm: true, csrf } }),
        async () => {
          setRevokeConfirmed((current) => ({ ...current, [token.id]: false }))
          await router.invalidate()
        },
        'revoke',
      )
    })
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
        <div ref={errorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}>
          <span>{error}</span>
        </div>
      ) : null}

      {secret ? (
        <section aria-labelledby="token-secret-title" className={`${cardClass} min-w-0`}>
          <div className="flex flex-col gap-2 p-6 sm:p-8" role="status">
            <h2 id="token-secret-title" className="text-lg font-semibold">{labels.secretWarning}</h2>
            <label htmlFor="token-secret" className="sr-only">{labels.copySecret}</label>
            <div className="flex flex-wrap gap-2">
              <ShadcnInput
                id="token-secret" ref={secretRef} type="text" readOnly value={secret}
                aria-label={labels.copySecret} className="min-h-11 w-full max-w-xl break-all"
              />
              <button type="button" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} onClick={() => void copySecret()}>
                {copied ? labels.copied : labels.copy}
              </button>
            </div>
          </div>
        </section>
      ) : null}

      {context ? (
        <section aria-labelledby="token-create-title" className={`${cardClass} min-w-0`}>
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h2 id="token-create-title" className="text-lg font-semibold">{labels.create}</h2>
            <form
              method="post"
              className="mt-4 flex flex-col gap-4"
              onSubmit={(event) => { event.preventDefault(); void onCreate() }}
            >
              <input type="hidden" name="csrf" value={csrf} />
              <input type="hidden" name="action" value="create" />
              <div>
                <label htmlFor="token-name" className="mt-1 block font-medium">{labels.name}</label>
                <ShadcnInput
                  id="token-name" name="name" type="text" required maxLength={100} autoComplete="off" data-trim="true"
                  value={name} onChange={(event) => setName(event.target.value)}
                  aria-invalid={fields.name ? true : undefined}
                  aria-describedby={fields.name ? 'token-name-error' : undefined}
                  className="min-h-11 w-full max-w-md"
                />
                {fields.name ? <p id="token-name-error" className="text-destructive mt-1 text-sm">{fields.name}</p> : null}
              </div>
              <fieldset aria-describedby={fields.scopes ? 'token-scopes-error' : undefined}>
                <legend className="font-medium">{labels.scopes}</legend>
                {context.scopes.length === 0 ? (
                  <p className="mt-2 text-sm opacity-80">{labels.noScopes}</p>
                ) : (
                  <div className="mt-2 flex flex-col gap-2">
                    {context.scopes.map((entry) => (
                      <label key={entry.permission} className="flex min-h-11 items-center gap-2">
                        <Checkbox name="scope" value={entry.permission}
                          checked={scopes.includes(entry.permission)}
                          aria-invalid={fields.scopes ? true : undefined}
                          onChange={(event) => setScopes((current) =>
                            event.target.checked ? [...current, entry.permission] : current.filter((id) => id !== entry.permission),
                          )}
                        />
                        <span>{scopeLabel(entry.permission, entry.group, entry.action)}</span>
                      </label>
                    ))}
                  </div>
                )}
                {fields.scopes ? <p id="token-scopes-error" className="text-destructive mt-1 text-sm">{fields.scopes}</p> : null}
              </fieldset>
              <div>
                <label id="token-expiry-label" className="mt-1 block font-medium">
                  {labels.expiration} {labels.optional}
                </label>
                <DateInput
                  id="token-expiry" name="expires_at" aria-labelledby="token-expiry-label"
                  value={expiry || null} onValueChange={(next) => setExpiry(next ?? '')}
                  aria-invalid={fields.expiresAt ? true : undefined}
                  aria-describedby={fields.expiresAt ? 'token-expiry-error' : undefined}
                  className="min-h-11 w-full max-w-md"
                />
                {fields.expiresAt ? <p id="token-expiry-error" className="text-destructive mt-1 text-sm">{fields.expiresAt}</p> : null}
              </div>
              <div>
                <button type="submit" className={buttonVariants({ variant: 'default', className: 'min-h-11' })} disabled={busy !== null}>
                  {busy === 'create' ? labels.creating : labels.create}
                </button>
              </div>
            </form>
          </div>
        </section>
      ) : null}

      {context ? (
        <section aria-labelledby="token-list-title" className={`${cardClass} min-w-0`}>
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <h2 id="token-list-title" className="text-lg font-semibold">{labels.title}</h2>
            {context.tokens.length === 0 ? (
              <p className="mt-4">{labels.empty}</p>
            ) : (
              <ul className="mt-4 grid list-none gap-4 p-0">
                {context.tokens.map((token) => (
                  <li key={token.id} className={`${cardClass} min-w-0 bg-muted px-4 py-3`}>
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
                        <form method="post" onSubmit={(event) => { event.preventDefault(); void onRevoke(token) }} className="flex flex-wrap items-center gap-2" data-webmcp-tool="token-revoke-v1" data-webmcp-id={token.id}>
                          <input type="hidden" name="csrf" value={csrf} />
                          <input type="hidden" name="action" value="revoke" />
                          <input type="hidden" name="token_id" value={token.id} />
                          <label className="flex min-h-11 items-center gap-2">
                            {/* Native checkbox: SDK checkbox renders a button, so prepareWebMCP would focus it instead of the revoke button (invitation-revoke precedent). */}
                            <input
                              type="checkbox"
                              data-webmcp-control=""
                              name="confirm" value="yes" required
                              checked={revokeConfirmed[token.id] === true}
                              aria-label={`${labels.revokeConfirm} ${token.name}`}
                              onChange={(event) => setRevokeConfirmed((current) => ({ ...current, [token.id]: event.target.checked }))}
                              className="size-4 shrink-0 accent-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-50"
                            />
                            <span>{labels.revokeConfirm}</span>
                          </label>
                          <button
                            data-webmcp-control=""
                            data-webmcp-focus-disabled=""
                            type="submit" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}
                            disabled={busy !== null}
                            aria-disabled={busy !== null || revokeConfirmed[token.id] !== true}
                            aria-label={`${labels.revoke}: ${token.name}`}
                          >
                            {labels.revoke}
                          </button>
                        </form>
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
