import { Alert } from '../../../../components/ui/alert'
import { Checkbox } from '../../../../components/ui/checkbox'
import { Button } from '../../../../components/ui/button'
import { Input } from '../../../../components/ui/input'
import { busyFormOptions, useAppForm } from '../../../../lib/app-form'
import { useSelector } from '@tanstack/react-form'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, getRouteApi, Link, redirect } from '@tanstack/react-router'
import { useSuspenseQuery, useQueryClient } from '@tanstack/react-query'
import {
  createProvisioningCredential,
  workspaceProvisioningOptions,
  revokeProvisioningCredential,
  setProvisioningDefaultRole,
  type WorkspaceProvisioningView,
} from '../../../../server/provisioning'
import { handleProvisioningForm } from '../../../../server/provisioning-form'

type Locale = 'en' | 'es'

// Legacy SCIM strings, kept word for word in both locales.
const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'SCIM provisioning', settingsAccess: 'Access & integrations',
    description: 'Connect your identity provider to provision users and role groups in this workspace.',
    denied: 'Workspace not available', deniedBody: 'This workspace is not available with your current permissions.',
    saved: 'Workspace settings saved.',
    endpoint: 'SCIM endpoint',
    endpointDescription: 'Use this URL as your SCIM 2.0 base URL in your identity provider, then configure the credential below as its bearer token.',
    defaultRole: 'Default role for new users',
    defaultRoleDescription: 'New SCIM users receive this role. Creation fails if the role is unavailable or you can no longer delegate it.',
    defaultRoleScroll: 'If the name is cut off, scroll sideways or focus the area and use the arrow keys.',
    defaultRoleChoose: 'Choose a role', defaultRoleSave: 'Save default role',
    defaultRoleNone: 'No roles are available to use as the default role.',
    defaultRoleRolesHelp: 'Create an eligible role in Roles, or ask a workspace owner for help.',
    defaultRoleRolesLink: 'Go to Roles',
    defaultRoleOwnerHelp: 'Ask a workspace owner to create an eligible role or grant you access to one.',
    credential: 'SCIM credential',
    credentialDescription: 'This credential authorizes SCIM requests for this workspace. Creating a new credential rotates and immediately disables the previous one.',
    create: 'Create or rotate credential',
    secretWarning: 'Copy this credential now. It will not be shown again. Create a replacement to rotate and disable the previous credential.',
    copySecret: 'Copy this credential now', copy: 'Copy', copied: 'Copied',
    revokeTitle: 'Revoke credential',
    revokeDescription: 'Revoking the credential immediately disables SCIM requests for this workspace.',
    revoke: 'Revoke credential',
    revokeConfirm: 'Revoke the provisioning credential? Your identity provider stops syncing.',
    createFailed: 'The SCIM credential could not be created.',
    revokeFailed: 'The SCIM credential could not be revoked.',
    invalidAction: 'The requested SCIM action is invalid.',
    confirmRequired: 'Confirm credential revocation to continue.',
    failure: 'The request could not be processed. Review the current settings and try again.',
  },
  es: {
    title: 'Aprovisionamiento SCIM', settingsAccess: 'Acceso e integraciones',
    description: 'Conecta tu proveedor de identidad para aprovisionar usuarios y grupos de roles en este espacio de trabajo.',
    denied: 'Espacio de trabajo no disponible', deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    saved: 'Configuración del espacio de trabajo guardada.',
    endpoint: 'Punto final SCIM',
    endpointDescription: 'Usa esta URL como base SCIM 2.0 en tu proveedor de identidad y configura la credencial siguiente como su token bearer.',
    defaultRole: 'Rol predeterminado para nuevos usuarios',
    defaultRoleDescription: 'Los nuevos usuarios SCIM reciben este rol. La creación falla si el rol no está disponible o ya no puedes delegarlo.',
    defaultRoleScroll: 'Si el nombre está cortado, desplázate horizontalmente o enfoca el área y usa las teclas de flecha.',
    defaultRoleChoose: 'Elige un rol', defaultRoleSave: 'Guardar rol predeterminado',
    defaultRoleNone: 'No hay roles disponibles para usar como rol predeterminado.',
    defaultRoleRolesHelp: 'Crea un rol apto en Roles o pide ayuda a un propietario del espacio de trabajo.',
    defaultRoleRolesLink: 'Ir a Roles',
    defaultRoleOwnerHelp: 'Pide a un propietario del espacio de trabajo que cree un rol apto o te dé acceso a uno.',
    credential: 'Credencial SCIM',
    credentialDescription: 'Esta credencial autoriza solicitudes SCIM para este espacio de trabajo. Crear una credencial nueva rota y desactiva inmediatamente la anterior.',
    create: 'Crear o rotar credencial',
    secretWarning: 'Copia esta credencial ahora. No se mostrará de nuevo. Crea un reemplazo para rotarla y desactivar la credencial anterior.',
    copySecret: 'Copia esta credencial ahora', copy: 'Copiar', copied: 'Copiado',
    revokeTitle: 'Revocar credencial',
    revokeDescription: 'Revocar la credencial desactiva inmediatamente las solicitudes SCIM para este espacio de trabajo.',
    revoke: 'Revocar credencial',
    revokeConfirm: '¿Revocar la credencial de aprovisionamiento? Tu proveedor de identidad dejará de sincronizar.',
    createFailed: 'No se pudo crear la credencial SCIM.',
    revokeFailed: 'No se pudo revocar la credencial SCIM.',
    invalidAction: 'La acción SCIM solicitada no es válida.',
    confirmRequired: 'Confirma la revocación de la credencial para continuar.',
    failure: 'No se pudo procesar la solicitud. Revisa la configuración actual e inténtalo de nuevo.',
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

export const Route = createFileRoute('/workspaces/$workspaceId/settings/provisioning')({
  head: () => ({ meta: [{ title: 'SCIM provisioning' }] }),
  server: { handlers: { POST: ({ request, params }) => handleProvisioningForm(request, params.workspaceId) } },
  loader: async ({ params, context }) => {
    const workspaceId = Number(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/settings/provisioning`
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { status: 'denied' as const }
    // QUERY-17: provisioning is critical page data, so await (no .catch
    // noop); signed-out redirect guard preserved exactly as before.
    const result = await context.queryClient.query(workspaceProvisioningOptions({ workspaceId }))
    if (result.status === 'signed-out') {
      throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
    }
    return result
  },
  pendingComponent: RoutePending,
  component: WorkspaceProvisioningPage,
})

type Outcome = { status: number; result: { secret?: string; revoked?: boolean; defaultRoleId?: string } | null; problem: { code?: string } | null }

function WorkspaceProvisioningPage() {
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const routeWorkspaceId = Number(params.workspaceId)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided denied view here instead of querying. Valid ids
  // render via WorkspaceProvisioningContent, whose options the loader
  // already prefetched through queryClient.query (awaited, mandatory
  // above), so the suspense read resolves synchronously on SSR and on
  // client navigation alike; any cold suspend is covered by
  // pendingComponent inside the shell. The loader's signed-out redirect
  // is unchanged.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <WorkspaceProvisioningStatusView data={loaderData} />
  }
  return <WorkspaceProvisioningContent routeWorkspaceId={routeWorkspaceId} />
}

function WorkspaceProvisioningStatusView({ data }: { data: WorkspaceProvisioningView }) {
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

function WorkspaceProvisioningContent({ routeWorkspaceId }: { routeWorkspaceId: number }) {
  const params = Route.useParams()
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). signed-out/denied arrive
  // as resolved values, not throws, so their handling below is unchanged;
  // only a failed load throws, to the same boundary as the loader await.
  const { data } = useSuspenseQuery(workspaceProvisioningOptions({ workspaceId: routeWorkspaceId }))
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const queryClient = useQueryClient()
  const errorRef = useRef<HTMLDivElement>(null)
  const secretRef = useRef<HTMLInputElement>(null)

  const context = data.status === 'ok' ? data.context : null
  const workspaceId = context ? context.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''

  const [secret, setSecret] = useState('')
  const [copied, setCopied] = useState(false)
  const [saved, setSaved] = useState(false)
  const [revokeConfirmed, setRevokeConfirmed] = useState(false)
  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  async function applyOutcome(
    outcome: Promise<Outcome>,
    kind: 'create' | 'revoke' | 'role',
    onSuccess: (result: NonNullable<Outcome['result']>) => Promise<void> | void,
  ) {
    try {
      const result = await outcome
      if (result.status === 401) {
        const returnTo = `/workspaces/${workspaceId}/settings/provisioning`
        window.location.href = `/login?return_to=${encodeURIComponent(returnTo)}`
        return
      }
      if (result.status === 200 && result.result) {
        setError(null)
        await onSuccess(result.result)
        return
      }
      const code = result.problem?.code
      if (code === 'confirmation-required') setError(labels.confirmRequired)
      else if (code === 'forbidden') setError(labels.failure)
      else if (kind === 'create') setError(labels.createFailed)
      else if (kind === 'revoke') setError(labels.revokeFailed)
      else setError(labels.invalidAction)
      await queryClient.invalidateQueries({ queryKey: ['workspace-provisioning', { workspaceId: routeWorkspaceId }] })
    } catch {
      setError(kind === 'create' ? labels.createFailed : kind === 'revoke' ? labels.revokeFailed : labels.invalidAction)
    } finally {
      setBusy(null)
    }
  }

  async function onCreate() {
    if (busy !== null || !context) return
    setBusy('create')
    setSaved(false)
    await applyOutcome(createProvisioningCredential({ data: { workspaceId, body: {}, csrf } }), 'create', async (result) => {
      setSecret(result.secret ?? '')
      setCopied(false)
      await queryClient.invalidateQueries({ queryKey: ['workspace-provisioning', { workspaceId: routeWorkspaceId }] })
    })
  }

  async function onRevoke() {
    if (busy !== null) return
    setBusy('revoke')
    setSaved(false)
    await applyOutcome(revokeProvisioningCredential({ data: { workspaceId, body: { confirm: revokeConfirmed }, csrf } }), 'revoke', async () => {
      setRevokeConfirmed(false)
      setSecret('')
      await queryClient.invalidateQueries({ queryKey: ['workspace-provisioning', { workspaceId: routeWorkspaceId }] })
    })
  }

  const roleForm = useAppForm(busyFormOptions({
    busyKey: 'role', setBusy,
    defaultValues: { roleId: context?.defaultRoleId ?? '' },
    onSubmit: async (value) => {
      if (!context) return
      await applyOutcome(setProvisioningDefaultRole({ data: { workspaceId, body: { roleId: value.roleId }, csrf } }), 'role', async () => {
        setSaved(true)
        await queryClient.invalidateQueries({ queryKey: ['workspace-provisioning', { workspaceId: routeWorkspaceId }] })
      })
    },
  }))
  const savingRole = useSelector(roleForm.store, (state) => state.isSubmitting)

  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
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

  if (!context) return null

  return (
    <div className="flex flex-col gap-6">
      <div>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1 text-sm opacity-80">{labels.settingsAccess}</p>
      </div>
      <p className="settings-intro">{labels.description}</p>

      {saved ? (
        <Alert variant="success" role="status" >
          <span>{labels.saved}</span>
        </Alert>
      ) : null}

      {error ? (
        <Alert variant="destructive" ref={errorRef} tabIndex={-1} role="alert" className="outline-none">
          <span>{error}</span>
        </Alert>
      ) : null}

      <section aria-labelledby="scim-endpoint-heading" className="settings-panel flex flex-col rounded-2xl min-w-0 bg-background p-5 shadow-xl">
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h2 id="scim-endpoint-heading" className="text-lg font-semibold">{labels.endpoint}</h2>
          <p className="mt-2">{labels.endpointDescription}</p>
          <p className="mt-2 break-all"><code className="breakable">{context.endpoint}</code></p>
        </div>
      </section>

      <section aria-labelledby="scim-default-role-heading" className="settings-panel flex flex-col rounded-2xl min-w-0 bg-background p-5 shadow-xl">
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h2 id="scim-default-role-heading" className="text-lg font-semibold">{labels.defaultRole}</h2>
          <p className="mt-2">{labels.defaultRoleDescription}</p>
          {context.roles.length === 0 ? (
            <>
              <p className="mt-2">{labels.defaultRoleNone}</p>
              {context.canViewRoles ? (
                <>
                  <p className="mt-2">{labels.defaultRoleRolesHelp}</p>
                  <p className="mt-2">
                    <Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings/roles" params={{ workspaceId: String(workspaceId) }}>{labels.defaultRoleRolesLink}</Link>
                  </p>
                </>
              ) : (
                <p className="mt-2">{labels.defaultRoleOwnerHelp}</p>
              )}
            </>
          ) : (
            <form
              className="mt-4 flex flex-col gap-4"
              method="post"
              action={`/workspaces/${workspaceId}/settings/provisioning`}
              onSubmit={(event) => { event.preventDefault(); void roleForm.handleSubmit() }}
              aria-busy={savingRole}
            >
              <input type="hidden" name="csrf" value={csrf} />
              <input type="hidden" name="operation" value="default-role" />
              <div>
                <label htmlFor="scim-default-role" className="mt-1 block font-medium">{labels.defaultRole}</label>
                <p id="scim-default-role-scroll" className="mt-1 text-sm opacity-80">{labels.defaultRoleScroll}</p>
                <div
                  className="max-w-full overflow-x-auto"
                  role="group"
                  aria-labelledby="scim-default-role-heading"
                  aria-describedby="scim-default-role-scroll"
                  tabIndex={0}
                >
                  <roleForm.AppField name="roleId">
                    {(field) => (
                      <field.NativeSelectField className="w-auto" id="scim-default-role" name="role_id" required>
                        <option value="">{labels.defaultRoleChoose}</option>
                        {context.roles.map((role) => (
                          <option key={role.id} value={role.id}>{role.name}</option>
                        ))}
                      </field.NativeSelectField>
                    )}
                  </roleForm.AppField>
                </div>
              </div>
              <div>
                <roleForm.SubmitButton className="min-h-11" disabled={busy !== null}>
                  {labels.defaultRoleSave}
                </roleForm.SubmitButton>
              </div>
            </form>
          )}
        </div>
      </section>

      <section aria-labelledby="scim-credential-heading" className="settings-panel flex flex-col rounded-2xl min-w-0 bg-background p-5 shadow-xl">
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h2 id="scim-credential-heading" className="text-lg font-semibold">{labels.credential}</h2>
          <p className="mt-2">{labels.credentialDescription}</p>
          {secret ? (
            <>
              <Alert variant="success" role="status" className="mt-4">
                <span>{labels.secretWarning}</span>
              </Alert>
              <label htmlFor="scim-secret" className="sr-only">{labels.copySecret}</label>
              <div className="mt-4 flex flex-wrap gap-2">
                <Input
                  id="scim-secret" ref={secretRef} type="text" readOnly value={secret}
                  aria-label={labels.copySecret} className="min-h-11 w-full max-w-xl break-all"
                />
                <Button type="button" variant="outline" className="min-h-11" onClick={() => void copySecret()}>
                  {copied ? labels.copied : labels.copy}
                </Button>
              </div>
            </>
          ) : null}
          <form method="post" action={`/workspaces/${workspaceId}/settings/provisioning`} className="mt-4" onSubmit={(event) => { event.preventDefault(); void onCreate() }}>
            <input type="hidden" name="csrf" value={csrf} />
            <input type="hidden" name="operation" value="create" />
            <Button type="submit" className="min-h-11" disabled={busy !== null}>
              {labels.create}
            </Button>
          </form>
        </div>
      </section>

      <section aria-labelledby="scim-revoke-heading" className="settings-panel flex flex-col rounded-2xl min-w-0 border border-destructive bg-background p-5 shadow-xl">
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h2 id="scim-revoke-heading" className="text-lg font-semibold">{labels.revokeTitle}</h2>
          <p className="mt-2">{labels.revokeDescription}</p>
          <form method="post" action={`/workspaces/${workspaceId}/settings/provisioning`} className="mt-4 flex flex-wrap items-center gap-4" onSubmit={(event) => { event.preventDefault(); void onRevoke() }}>
            <input type="hidden" name="csrf" value={csrf} />
            <input type="hidden" name="operation" value="revoke" />
            <label className="flex min-h-11 items-center gap-2">
              <Checkbox
                name="confirm" required
                checked={revokeConfirmed}
                aria-label={labels.revokeConfirm}
                onChange={(event) => setRevokeConfirmed(event.target.checked)}
              />
              <span>{labels.revokeConfirm}</span>
            </label>
            <Button
              type="submit" variant="outline" className="min-h-11 border-destructive text-destructive hover:text-destructive"
              disabled={busy !== null}
            >
              {labels.revoke}
            </Button>
          </form>
        </div>
      </section>
    </div>
  )
}
