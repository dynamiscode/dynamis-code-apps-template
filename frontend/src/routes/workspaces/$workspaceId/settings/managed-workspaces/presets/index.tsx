import { Alert } from '../../../../../../components/ui/alert'
import { Badge } from '../../../../../../components/ui/badge'
import { createFileRoute, getRouteApi, Link } from '@tanstack/react-router'
import { z } from 'zod'
import type { ManagementPreset } from '../../../../../../server/private-ui-types'
import { useSuspenseQuery } from '@tanstack/react-query'
import { managementPresetsOptions, type ManagementPresetsView } from '../../../../../../server/management-presets'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Management presets',
    settings: 'Settings',
    managedWorkspaces: 'Managed workspaces',
    home: 'Home',
    signedOut: 'Sign in to view management presets.',
    denied: 'Presets not available',
    deniedBody: 'These presets are not available with your current permissions.',
    unavailableTitle: 'Preset no longer available',
    unavailableBody: 'That preset may have been deleted or is no longer available in this workspace. The saved presets below are current.',
    viewPresets: 'View saved presets',
    futureOnly: 'Editing a preset affects future uses only. Existing targets, pending requests, and sent invitations do not change.',
    savedTitle: 'Saved presets',
    empty: 'No presets yet.',
    newInvite: 'Create an invitation using a preset',
    applyLink: 'Apply a preset to a managed workspace',
    invalidPresetLink: 'Create an invitation using a preset',
    selected: 'Selected',
    owner: 'Owner',
    admin: 'Admin',
    descendants: 'Managed workspaces',
    memberships: 'Memberships',
    clients: 'Clients',
    catalog: 'Catalog', transactions: 'Transactions', files: 'Files',
    retainedBytes: 'Retained file storage (bytes)',
    connection: 'Connection',
    grants: 'Management grants',
    limits: 'Limits',
    features: 'Features',
    connections: 'Connections',
    exerciseYes: 'management allowed',
    exerciseNo: 'management not allowed',
    delegateYes: 'delegation allowed',
    delegateNo: 'delegation not allowed',
    restrict: 'Restrict',
    reset: 'Reset my control',
    setValue: 'Set',
  },
  es: {
    title: 'Preajustes de administración',
    settings: 'Configuración',
    managedWorkspaces: 'Espacios administrados',
    home: 'Inicio',
    signedOut: 'Inicia sesión para ver los preajustes de administración.',
    denied: 'Preajustes no disponibles',
    deniedBody: 'Estos preajustes no están disponibles con tus permisos actuales.',
    unavailableTitle: 'Preajuste ya no disponible',
    unavailableBody: 'Ese preajuste puede haberse eliminado o ya no está disponible en este espacio de trabajo. Los preajustes guardados siguientes son actuales.',
    viewPresets: 'Ver preajustes guardados',
    futureOnly: 'Editar un preajuste solo afecta los usos futuros. Los espacios existentes, solicitudes pendientes e invitaciones enviadas no cambian.',
    savedTitle: 'Preajustes guardados',
    empty: 'Aún no hay preajustes.',
    newInvite: 'Crear una invitación con un preajuste',
    applyLink: 'Aplicar un preajuste a un espacio administrado',
    invalidPresetLink: 'Crear una invitación con un preajuste',
    selected: 'Seleccionado',
    owner: 'Propietario',
    admin: 'Administrador',
    descendants: 'Espacios administrados',
    memberships: 'Membresías',
    clients: 'Clientes',
    catalog: 'Catálogo', transactions: 'Transacciones', files: 'Archivos',
    retainedBytes: 'Almacenamiento de archivos retenidos (bytes)',
    connection: 'Conexión',
    grants: 'Permisos de gestión',
    limits: 'Límites',
    features: 'Funciones',
    connections: 'Conexiones',
    exerciseYes: 'gestión permitida',
    exerciseNo: 'gestión no permitida',
    delegateYes: 'delegación permitida',
    delegateNo: 'delegación no permitida',
    restrict: 'Restringir',
    reset: 'Restablecer mi control',
    setValue: 'Establecer',
  },
}

const rootApi = getRouteApi('__root__')

// catch+prefault: missing/invalid -> undefined (key always present, as manual validator)
const managementPresetsSearchSchema = z.object({
  preset: z.string().min(1).optional().catch(undefined).prefault(undefined),
})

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

export const Route = createFileRoute('/workspaces/$workspaceId/settings/managed-workspaces/presets/')({
  validateSearch: managementPresetsSearchSchema,
  loaderDeps: ({ search }) => ({ preset: search.preset }),
  loader: async ({ params, deps, context }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { status: 'denied' as const }
    // QUERY-10: this awaited query() is the mandatory prefetch for the
    // component's useSuspenseQuery; failure propagates as before.
    return context.queryClient.query(managementPresetsOptions({ workspaceId, preset: deps.preset }))
  },
  pendingComponent: RoutePending,
  component: ManagementPresetsPage,
  head: () => ({ meta: [{ title: 'Management presets' }] }),
})

function presetSummary(preset: ManagementPreset, labels: Record<string, string>): string[] {
  const lines: string[] = []
  const limitLine = (name: string, limit: ManagementPreset['controls']['memberships']): void => {
    if (!limit) return
    lines.push(limit.action === 'set' ? `${labels[name]}: ${labels.setValue} ${limit.value ?? 0}` : `${labels[name]}: ${labels.reset}`)
  }
  limitLine('descendants', preset.controls.descendants)
  limitLine('memberships', preset.controls.memberships)
  limitLine('clients', preset.controls.clients)
  limitLine('retainedBytes', preset.controls.retainedBytes)
  const featureNames: Record<string, string> = { clients: labels.clients, catalog: labels.catalog, transactions: labels.transactions, files: labels.files }
  for (const [feature, action] of Object.entries(preset.controls.features ?? {})) {
    lines.push(`${featureNames[feature] ?? feature}: ${action === 'set' ? labels.restrict : labels.reset}`)
  }
  if (preset.controls.connection) {
    lines.push(`${labels.connection}: ${preset.controls.connection === 'set' ? labels.setValue : labels.reset}`)
  }
  if (preset.controls.grants) {
    const part = (name: string, right: { exercise: boolean; delegate: boolean }): string =>
      `${labels[name]} (${right.exercise ? labels.exerciseYes : labels.exerciseNo}, ${right.delegate ? labels.delegateYes : labels.delegateNo})`
    lines.push(`${labels.grants}: ${part('limits', preset.controls.grants.limits)}, ${part('features', preset.controls.grants.features)}, ${part('connections', preset.controls.grants.connections)}`)
  }
  return lines
}

function ManagementPresetsPage() {
  const loaderData = Route.useLoaderData()
  const routeParams = Route.useParams()
  const search = Route.useSearch()
  const routeWorkspaceId = Number(routeParams.workspaceId)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided denied view here instead of querying. Valid ids
  // render via ManagementPresetsContent, whose options the loader
  // already prefetched through queryClient.query.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <ManagementPresetsStatusView data={loaderData} />
  }
  return <ManagementPresetsContent routeWorkspaceId={routeWorkspaceId} preset={search.preset} />
}

function ManagementPresetsStatusView({ data }: { data: ManagementPresetsView }) {
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className="cursor-pointer underline" to="/">{labels.home}</Link>
        </p>
      </main>
    )
  }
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

function ManagementPresetsContent({ routeWorkspaceId, preset }: { routeWorkspaceId: number; preset?: string }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). signed-out/denied arrive
  // as resolved values, not throws, so their branches below render
  // unchanged; only a failed load throws, to the same boundary as the
  // loader await.
  const { data } = useSuspenseQuery(managementPresetsOptions({ workspaceId: routeWorkspaceId, preset }))
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className="cursor-pointer underline" to="/">{labels.home}</Link>
        </p>
      </main>
    )
  }
  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  const context = data.presets
  const workspaceId = String(context.workspaceId)
  const roleLabel = labels[context.role]

  return (
    <div className="flex flex-col gap-6">
      <header>
        <p className="text-sm">
          <Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings" params={{ workspaceId }}>{labels.settings}</Link>
          {' · '}
          <Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings/managed-workspaces" params={{ workspaceId }}>{labels.managedWorkspaces}</Link>
        </p>
        <h1 className="mt-1 text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1 text-sm opacity-80">
          {context.workspaceName}
          {roleLabel ? ` · ${roleLabel}` : null}
        </p>
        <p className="mt-2 text-sm opacity-80">{labels.futureOnly}</p>
      </header>

      {context.presetUnavailable ? (
        <section aria-labelledby="preset-unavailable-title">
          <Alert role="none" variant="warning">
            <h2 id="preset-unavailable-title" className="font-semibold">{labels.unavailableTitle}</h2>
            <p>{labels.unavailableBody}</p>
            <p className="mt-1">
              <Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings/managed-workspaces/presets" params={{ workspaceId }}>{labels.viewPresets}</Link>
            </p>
          </Alert>
        </section>
      ) : null}

      <section aria-labelledby="presets-list-title">
        <h2 id="presets-list-title" className="text-lg font-semibold">{labels.savedTitle}</h2>
        {context.presets.length === 0 ? (
          <p className="mt-2 text-sm opacity-80">{labels.empty}</p>
        ) : (
          <ul className="mt-2 flex flex-col gap-4">
            {context.presets.map((preset) => {
              const summary = presetSummary(preset, labels)
              const selected = context.selectedPresetKey === preset.key
              return (
                <li key={preset.key} className="rounded-2xl bg-background p-3">
                  <h3 className="font-semibold">
                    <Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings/managed-workspaces/presets" params={{ workspaceId }} search={{ preset: preset.key }} aria-current={selected ? 'true' : undefined}>
                      {preset.name}
                    </Link>
                    {selected ? <Badge variant="secondary" className="ml-2">{labels.selected}</Badge> : null}
                  </h3>
                  {preset.description ? <p className="mt-1 text-sm">{preset.description}</p> : null}
                  {summary.length > 0 ? (
                    <ul className="mt-1 list-disc pl-5 text-sm opacity-80">
                      {summary.map((line) => (
                        <li key={line}>{line}</li>
                      ))}
                    </ul>
                  ) : null}
                  <p className="mt-2">
                    <Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings/managed-workspaces/presets/invitations/new" params={{ workspaceId }} search={{ preset: preset.key }}>
                      {labels.newInvite}
                    </Link>
                  </p>
                </li>
              )
            })}
          </ul>
        )}
        <p className="mt-4 flex flex-wrap gap-x-4 gap-y-1">
          <Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings/managed-workspaces/presets/invitations/new" params={{ workspaceId }}>{labels.newInvite}</Link>
          <Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings/managed-workspaces" params={{ workspaceId }}>{labels.applyLink}</Link>
        </p>
      </section>
    </div>
  )
}
