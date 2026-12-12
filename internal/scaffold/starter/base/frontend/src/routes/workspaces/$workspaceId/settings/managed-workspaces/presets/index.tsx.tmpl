import { alertVariants } from '../../../../../../components/ui/alert'
import { badgeVariants } from '../../../../../../components/ui/badge'
import { createFileRoute, getRouteApi } from '@tanstack/react-router'
import type { ManagementPreset } from '../../../../../../server/private-ui-types'
import { loadManagementPresets } from '../../../../../../server/management-presets'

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

export const Route = createFileRoute('/workspaces/$workspaceId/settings/managed-workspaces/presets/')({
  validateSearch: (search: Record<string, unknown>) => ({
    preset: typeof search.preset === 'string' && search.preset !== '' ? search.preset : undefined,
  }),
  loaderDeps: ({ search }) => ({ preset: search.preset }),
  loader: ({ params, deps }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'denied' as const })
    return loadManagementPresets({ data: { workspaceId, preset: deps.preset } })
  },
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
  const data = Route.useLoaderData()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <a className="underline underline-offset-4" href="/">{labels.home}</a>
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
  const base = `/workspaces/${context.workspaceId}/settings/managed-workspaces`
  const roleLabel = labels[context.role]
  const listHref = `${base}/presets`

  return (
    <div className="flex flex-col gap-6">
      <header>
        <p className="text-sm">
          <a className="underline underline-offset-4" href={`/workspaces/${context.workspaceId}/settings`}>{labels.settings}</a>
          {' · '}
          <a className="underline underline-offset-4" href={base}>{labels.managedWorkspaces}</a>
        </p>
        <h1 className="mt-1 text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1 text-sm opacity-80">
          {context.workspaceName}
          {roleLabel ? ` · ${roleLabel}` : null}
        </p>
        <p className="mt-2 text-sm opacity-80">{labels.futureOnly}</p>
      </header>

      {context.presetUnavailable ? (
        <section aria-labelledby="preset-unavailable-title" className={alertVariants({ variant: 'warning' })}>
          <div>
            <h2 id="preset-unavailable-title" className="font-semibold">{labels.unavailableTitle}</h2>
            <p>{labels.unavailableBody}</p>
            <p className="mt-1">
              <a className="underline underline-offset-4" href={listHref}>{labels.viewPresets}</a>
            </p>
          </div>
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
                <li key={preset.key} className="rounded-sm bg-background p-3">
                  <h3 className="font-semibold">
                    <a className="underline underline-offset-4" href={`${listHref}?preset=${encodeURIComponent(preset.key)}`} aria-current={selected ? 'true' : undefined}>
                      {preset.name}
                    </a>
                    {selected ? <span className={badgeVariants({ variant: 'secondary', className: 'ml-2' })}>{labels.selected}</span> : null}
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
                    <a className="underline underline-offset-4" href={`${listHref}/invitations/new?preset=${encodeURIComponent(preset.key)}`}>
                      {labels.newInvite}
                    </a>
                  </p>
                </li>
              )
            })}
          </ul>
        )}
        <p className="mt-4 flex flex-wrap gap-x-4 gap-y-1">
          <a className="underline underline-offset-4" href={`${listHref}/invitations/new`}>{labels.newInvite}</a>
          <a className="underline underline-offset-4" href={base}>{labels.applyLink}</a>
        </p>
      </section>
    </div>
  )
}
