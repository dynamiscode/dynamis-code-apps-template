import { cardClass } from '../../../../components/ui/card'
import { Checkbox } from '../../../../components/ui/checkbox'
import { alertVariants } from '../../../../components/ui/alert'
import { Select as ShadcnSelect } from '../../../../components/ui/select'
import { Input as ShadcnInput } from '../../../../components/ui/input'
import { buttonVariants } from '../../../../components/ui/button'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, getRouteApi, redirect, useRouter } from '@tanstack/react-router'
import {
  createProvisioningCredential,
  loadWorkspaceProvisioning,
  revokeProvisioningCredential,
  setProvisioningDefaultRole,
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

export const Route = createFileRoute('/workspaces/$workspaceId/settings/provisioning')({
  head: () => ({ meta: [{ title: 'SCIM provisioning' }] }),
  server: { handlers: { POST: ({ request, params }) => handleProvisioningForm(request, params.workspaceId) } },
  loader: ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/settings/provisioning`
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'denied' as const })
    return loadWorkspaceProvisioning({ data: { workspaceId } }).then((result) => {
      if (result.status === 'signed-out') {
        throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
      }
      return result
    })
  },
  component: WorkspaceProvisioningPage,
})

type Outcome = { status: number; result: { secret?: string; revoked?: boolean; defaultRoleId?: string } | null; problem: { code?: string } | null }

function WorkspaceProvisioningPage() {
  const data = Route.useLoaderData()
  const params = Route.useParams()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const router = useRouter()
  const errorRef = useRef<HTMLDivElement>(null)
  const secretRef = useRef<HTMLInputElement>(null)

  const context = data.status === 'ok' ? data.context : null
  const workspaceId = context ? context.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''

  const [defaultRole, setDefaultRole] = useState(context?.defaultRoleId ?? '')
  const [secret, setSecret] = useState('')
  const [copied, setCopied] = useState(false)
  const [saved, setSaved] = useState(false)
  const [revokeConfirmed, setRevokeConfirmed] = useState(false)
  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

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
      await router.invalidate()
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
      await router.invalidate()
    })
  }

  async function onSaveDefaultRole() {
    if (busy !== null || !context) return
    setBusy('role')
    await applyOutcome(setProvisioningDefaultRole({ data: { workspaceId, body: { roleId: defaultRole }, csrf } }), 'role', async () => {
      setSaved(true)
      await router.invalidate()
    })
  }

  async function onRevoke() {
    if (busy !== null) return
    setBusy('revoke')
    setSaved(false)
    await applyOutcome(revokeProvisioningCredential({ data: { workspaceId, body: { confirm: revokeConfirmed }, csrf } }), 'revoke', async () => {
      setRevokeConfirmed(false)
      setSecret('')
      await router.invalidate()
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

  if (!context) return null

  return (
    <div className="flex flex-col gap-6">
      <div>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1 text-sm opacity-80">{labels.settingsAccess}</p>
      </div>
      <p className="settings-intro">{labels.description}</p>

      {saved ? (
        <div role="status" className={alertVariants({ variant: 'success' })}>
          <span>{labels.saved}</span>
        </div>
      ) : null}

      {error ? (
        <div ref={errorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}>
          <span>{error}</span>
        </div>
      ) : null}

      <section aria-labelledby="scim-endpoint-heading" className={`${cardClass} settings-panel min-w-0 p-5`}>
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h2 id="scim-endpoint-heading" className="text-lg font-semibold">{labels.endpoint}</h2>
          <p className="mt-2">{labels.endpointDescription}</p>
          <p className="mt-2 break-all"><code className="breakable">{context.endpoint}</code></p>
        </div>
      </section>

      <section aria-labelledby="scim-default-role-heading" className={`${cardClass} settings-panel min-w-0 p-5`}>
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
                    <a className="underline underline-offset-4" href={`/workspaces/${workspaceId}/settings/roles`}>{labels.defaultRoleRolesLink}</a>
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
              onSubmit={(event) => { event.preventDefault(); void onSaveDefaultRole() }}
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
                  <ShadcnSelect className="w-auto" id="scim-default-role" name="role_id" required value={defaultRole} onValueChange={(next) => setDefaultRole((typeof next === 'string' ? next : ''))} items={[{ value: '', label: labels.defaultRoleChoose }, ...context.roles.map((role) => (
                      ({ value: String(role.id), label: role.name })
                    ))]} />
                </div>
              </div>
              <div>
                <button type="submit" className={buttonVariants({ variant: 'default', className: 'min-h-11' })} disabled={busy !== null}>
                  {labels.defaultRoleSave}
                </button>
              </div>
            </form>
          )}
        </div>
      </section>

      <section aria-labelledby="scim-credential-heading" className={`${cardClass} settings-panel min-w-0 p-5`}>
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h2 id="scim-credential-heading" className="text-lg font-semibold">{labels.credential}</h2>
          <p className="mt-2">{labels.credentialDescription}</p>
          {secret ? (
            <>
              <div role="status" className={alertVariants({ variant: 'success', className: 'mt-4' })}>
                <span>{labels.secretWarning}</span>
              </div>
              <label htmlFor="scim-secret" className="sr-only">{labels.copySecret}</label>
              <div className="mt-4 flex flex-wrap gap-2">
                <ShadcnInput
                  id="scim-secret" ref={secretRef} type="text" readOnly value={secret}
                  aria-label={labels.copySecret} className="min-h-11 w-full max-w-xl break-all"
                />
                <button type="button" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} onClick={() => void copySecret()}>
                  {copied ? labels.copied : labels.copy}
                </button>
              </div>
            </>
          ) : null}
          <form method="post" action={`/workspaces/${workspaceId}/settings/provisioning`} className="mt-4" onSubmit={(event) => { event.preventDefault(); void onCreate() }}>
            <input type="hidden" name="csrf" value={csrf} />
            <input type="hidden" name="operation" value="create" />
            <button type="submit" className={buttonVariants({ variant: 'default', className: 'min-h-11' })} disabled={busy !== null}>
              {labels.create}
            </button>
          </form>
        </div>
      </section>

      <section aria-labelledby="scim-revoke-heading" className={`${cardClass} settings-panel min-w-0 border-destructive p-5`}>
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
            <button
              type="submit" className={buttonVariants({ variant: 'outline', className: 'min-h-11 border-destructive text-destructive' })}
              disabled={busy !== null}
            >
              {labels.revoke}
            </button>
          </form>
        </div>
      </section>
    </div>
  )
}
