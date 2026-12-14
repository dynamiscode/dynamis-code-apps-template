import { cardClass } from '../../../../../components/ui/card'
import { Checkbox } from '../../../../../components/ui/checkbox'
import { alertVariants } from '../../../../../components/ui/alert'
import { Input as ShadcnInput } from '../../../../../components/ui/input'
import { buttonVariants } from '../../../../../components/ui/button'
import { Collapsible } from '../../../../../components/ui/collapsible'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, getRouteApi, useRouter } from '@tanstack/react-router'
import { applyRoleChange, loadRoleDetail, previewRoleChange } from '../../../../../server/role-detail'
import type {
  RoleChangeRequest,
  RoleDetailCatalogEntry,
  RoleDetailContext,
  RoleDetailGrant,
  RoleDetailImpact,
} from '../../../../../server/private-ui-types'

type Locale = 'en' | 'es'
type ChangeKind = RoleChangeRequest['kind']
type ErrorKind = 'invalid' | 'stale' | 'denied' | 'confirm-required' | 'not-found' | 'failure'

// Legacy roles.* strings, kept word for word in both locales.
const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Roles', subtitle: 'Access & integrations', back: 'Back to roles',
    intro: 'Manage workspace roles and their access.',
    signedOut: 'Sign in to view this role.',
    denied: 'Workspace not available', deniedBody: 'This workspace is not available with your current permissions.',
    notFound: 'Role not found', notFoundBody: 'This role is not available.',
    home: 'Home', saved: 'Role saved.',
    name: 'Role name', parents: 'Inherited roles',
    parentsHelp: 'Access from selected roles is added to this role.',
    grants: 'Grants', grantsHelp: 'Select alternatives for each action. Conditions joined by + must all match.',
    unconditional: 'All records', readWarning: 'Some grants lack read access. Another role may grant read. Creation without read may not return an identifier.',
    preview: 'Preview changes', deleteWarning: 'Deleting this role removes its assignments and inheritance links. Other roles remain. Members may lose access or become roleless. This cannot be undone.',
    deletePreview: 'Preview deletion',
    impact: 'Impact preview', uncertain: 'Some effects cannot be determined.',
    search: 'Search impact', searchButton: 'Search',
    members: 'Affected members', dependents: 'Dependent roles',
    roleless: 'This member will have no assigned roles.', permissionless: 'This member will have no effective permissions.',
    gains: 'Access gained', losses: 'Access lost',
    previous: 'Previous', next: 'Next',
    confirm: 'I reviewed the impact and confirm this change.',
    apply: 'Apply change', applying: 'Applying…',
    create: 'Create role',
    confirmRequired: 'Review and confirm the impact before applying.',
    stale: 'This preview is out of date. Refresh the role and review your changes again.',
    forbidden: 'You no longer have authority for this change. Adjust your draft or ask an administrator.',
    invalid: 'The change is invalid. Review the role name, inheritance and grants.',
    failure: 'Unable to save this role. Please try again.',
  },
  es: {
    title: 'Roles', subtitle: 'Acceso e integraciones', back: 'Volver a roles',
    intro: 'Administra los roles del espacio de trabajo y sus accesos.',
    signedOut: 'Inicia sesión para ver este rol.',
    denied: 'Espacio de trabajo no disponible', deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    notFound: 'Rol no encontrado', notFoundBody: 'Este rol no está disponible.',
    home: 'Inicio', saved: 'Rol guardado.',
    name: 'Nombre del rol', parents: 'Roles heredados',
    parentsHelp: 'El acceso de los roles seleccionados se añade a este rol.',
    grants: 'Permisos', grantsHelp: 'Selecciona alternativas para cada acción. Las condiciones unidas por + deben cumplirse todas.',
    unconditional: 'Todos los registros', readWarning: 'Algunos permisos no incluyen lectura. Otro rol puede concederla. La creación sin lectura puede no devolver un identificador.',
    preview: 'Previsualizar cambios', deleteWarning: 'Eliminar este rol quita sus asignaciones y vínculos de herencia. Los demás roles permanecen. Los miembros pueden perder acceso o quedarse sin roles. No se puede deshacer.',
    deletePreview: 'Previsualizar eliminación',
    impact: 'Vista previa del impacto', uncertain: 'No se pueden determinar algunos efectos.',
    search: 'Buscar impacto', searchButton: 'Buscar',
    members: 'Miembros afectados', dependents: 'Roles dependientes',
    roleless: 'Este miembro no tendrá roles asignados.', permissionless: 'Este miembro no tendrá permisos efectivos.',
    gains: 'Acceso obtenido', losses: 'Acceso perdido',
    previous: 'Anterior', next: 'Siguiente',
    confirm: 'He revisado el impacto y confirmo este cambio.',
    apply: 'Aplicar cambio', applying: 'Aplicando…',
    create: 'Crear rol',
    confirmRequired: 'Revisa y confirma el impacto antes de aplicar.',
    stale: 'Esta vista previa está desactualizada. Actualiza el rol y revisa los cambios de nuevo.',
    forbidden: 'Ya no tienes autorización para este cambio. Ajusta el borrador o consulta a un administrador.',
    invalid: 'El cambio no es válido. Revisa el nombre, la herencia y los permisos del rol.',
    failure: 'No se pudo guardar este rol. Inténtalo de nuevo.',
  },
}

const GROUPS: Record<Locale, Record<string, string>> = {
  en: {
    workspace: 'Workspace settings', members: 'Members', invitations: 'Invitations', roles: 'Roles',
    audit: 'Audit history', exports: 'Exports', member_tokens: "Other members' tokens", provisioning: 'Provisioning',
    clients: 'Clients', client_fields: 'Client fields', engagements: 'Engagements', engagement_stages: 'Engagement stages',
    catalog_entries: 'Catalog entries', prices: 'Prices', currencies: 'Currencies', scheduling_resources: 'Scheduling resources',
    working_hours: 'Working hours', bookings: 'Bookings', transactions: 'Transactions', transaction_totals: 'Transaction totals',
    payment_methods: 'Payment methods', expense_categories: 'Expense categories', files: 'Files',
    public_intake: 'Public intake', webhooks: 'Webhooks', workspace_email: 'Workspace email', shared_views: 'Shared views',
  },
  es: {
    workspace: 'Configuración del espacio', members: 'Miembros', invitations: 'Invitaciones', roles: 'Roles',
    audit: 'Historial de auditoría', exports: 'Exportaciones', member_tokens: 'Tokens de otros miembros', provisioning: 'Aprovisionamiento',
    clients: 'Clientes', client_fields: 'Campos de clientes', engagements: 'Gestiones', engagement_stages: 'Etapas de gestión',
    catalog_entries: 'Elementos del catálogo', prices: 'Precios', currencies: 'Monedas', scheduling_resources: 'Recursos de agenda',
    working_hours: 'Horario de trabajo', bookings: 'Reservas', transactions: 'Transacciones', transaction_totals: 'Totales de transacciones',
    payment_methods: 'Métodos de pago', expense_categories: 'Categorías de gastos', files: 'Archivos',
    public_intake: 'Solicitud pública', webhooks: 'Webhooks', workspace_email: 'Correo del espacio', shared_views: 'Vistas compartidas',
  },
}

const ACTIONS: Record<Locale, Record<string, string>> = {
  en: {
    read: 'Read', create: 'Create', update: 'Update', archive: 'Archive', restore: 'Restore',
    delete: 'Delete', assign: 'Assign', resend: 'Resend', manage_others: 'Manage', manage: 'Manage',
    void: 'Void', rotate: 'Rotate',
  },
  es: {
    read: 'Leer', create: 'Crear', update: 'Actualizar', archive: 'Archivar', restore: 'Restaurar',
    delete: 'Eliminar', assign: 'Asignar', resend: 'Reenviar', manage_others: 'Administrar', manage: 'Administrar',
    void: 'Anular', rotate: 'Rotar',
  },
}

const CONDITIONS: Record<Locale, Record<string, string>> = {
  en: {
    created_by_current_member: 'Created by current member',
    assigned_to_current_member: 'Assigned to current member',
  },
  es: {
    created_by_current_member: 'Creado por el miembro actual',
    assigned_to_current_member: 'Asignado al miembro actual',
  },
}

const rootApi = getRouteApi('__root__')

export const Route = createFileRoute('/workspaces/$workspaceId/settings/roles/$roleId')({
  head: () => ({ meta: [{ title: 'Roles' }] }),
  loader: ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'denied' as const })
    return loadRoleDetail({ data: { workspaceId, roleId: params.roleId } })
  },
  component: RoleDetailPage,
})

function grantValue(permission: string, conditions: string[]): string {
  return [permission, ...conditions].join('|')
}

function grantOptions(entry: RoleDetailCatalogEntry): string[][] {
  let options: string[][] = [[]]
  for (const condition of entry.conditions) {
    const additions = options.map((conds) => [...conds, condition])
    options = [...options, ...additions]
  }
  return options
}

function catalogGroups(catalog: RoleDetailCatalogEntry[]): { name: string; entries: RoleDetailCatalogEntry[] }[] {
  const groups: { name: string; entries: RoleDetailCatalogEntry[] }[] = []
  const indexes = new Map<string, number>()
  for (const entry of catalog) {
    let index = indexes.get(entry.group)
    if (index === undefined) {
      index = groups.length
      indexes.set(entry.group, index)
      groups.push({ name: entry.group, entries: [] })
    }
    groups[index].entries.push(entry)
  }
  return groups
}

function RoleDetailPage() {
  const data = Route.useLoaderData()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const router = useRouter()

  const context: RoleDetailContext | null = data.status === 'ok' ? data.context : null
  const isCreate = context?.roleId === 'new'
  const [name, setName] = useState(() => context?.role?.name ?? '')
  const [version, setVersion] = useState(() => context?.role?.version ?? 0)
  const [parentIds, setParentIds] = useState<string[]>(() => context?.role?.parentIds ?? [])
  const [selected, setSelected] = useState<string[]>(() =>
    (context?.role?.grants ?? []).map((g) => grantValue(g.permission, g.conditions)),
  )
  const [baseline, setBaseline] = useState(() => JSON.stringify({
    name: context?.role?.name ?? '',
    parents: [...(context?.role?.parentIds ?? [])].sort(),
    grants: (context?.role?.grants ?? []).map((g) => grantValue(g.permission, g.conditions)).sort(),
  }))
  const [impact, setImpact] = useState<RoleDetailImpact | null>(null)
  const [impactKind, setImpactKind] = useState<ChangeKind>('update')
  const [confirm, setConfirm] = useState(false)
  const [impactSearch, setImpactSearch] = useState('')
  const [impactPage, setImpactPage] = useState(1)
  const [errorKind, setErrorKind] = useState<ErrorKind | null>(null)
  const [saved, setSaved] = useState(false)
  const [busy, setBusy] = useState(false)
  const errorRef = useRef<HTMLDivElement>(null)
  const impactRef = useRef<HTMLHeadingElement>(null)
  const allowExit = useRef(false)

  useEffect(() => { if (errorKind) errorRef.current?.focus() }, [errorKind])
  useEffect(() => { if (impact) impactRef.current?.focus() }, [impact])
  const draftSnapshot = JSON.stringify({ name, parents: [...parentIds].sort(), grants: [...selected].sort() })
  const dirty = draftSnapshot !== baseline
  useEffect(() => {
    if (!dirty) return
    const warn = (event: BeforeUnloadEvent) => {
      if (allowExit.current) return
      event.preventDefault()
      event.returnValue = ''
    }
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [dirty])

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
  if (data.status === 'not-found' || !context) {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.notFound}</h1>
        <p className="mt-2">{labels.notFoundBody}</p>
      </main>
    )
  }

  const workspaceId = context.workspaceId
  const roleId = context.roleId
  const csrfToken = data.status === 'ok' ? (data.csrf ?? '') : ''
  const base = `/workspaces/${workspaceId}`
  const returnTo = encodeURIComponent(`/workspaces/${workspaceId}/settings/roles/${roleId}`)
  const canEdit = isCreate ? context.canCreate : context.canUpdate
  const labelsFor = (map: Record<Locale, Record<string, string>>, value: string) =>
    map[locale][value] ?? value.replaceAll('_', ' ')
  const groupLabel = (value: string) => labelsFor(GROUPS, value)
  const actionLabel = (value: string) => labelsFor(ACTIONS, value)
  const conditionLabel = (value: string) => labelsFor(CONDITIONS, value)

  const draftGrants = (): RoleDetailGrant[] =>
    selected.map((value) => {
      const [permission = '', ...conditions] = value.split('|')
      return { permission, conditions }
    })

  function buildBody(kind: ChangeKind, search: string, page: number): RoleChangeRequest {
    if (kind === 'delete') {
      return { kind, expectedVersion: version, name: '', parentIds: [], grants: [], search, page }
    }
    return {
      kind: isCreate ? 'create' : 'update',
      expectedVersion: isCreate ? 0 : version,
      name, parentIds, grants: draftGrants(), search, page,
    }
  }

  const selectedPermissions = new Set(draftGrants().map((g) => g.permission))
  const readGroups = new Set(
    context.catalog.filter((e) => e.action === 'read' && selectedPermissions.has(e.permission)).map((e) => e.group),
  )
  const lacksRead = context.catalog.some(
    (e) => e.action !== 'read' && selectedPermissions.has(e.permission) && !readGroups.has(e.group),
  )

  const errorText = errorKind === 'invalid' ? labels.invalid
    : errorKind === 'stale' ? labels.stale
      : errorKind === 'denied' ? labels.forbidden
        : errorKind === 'confirm-required' ? labels.confirmRequired
          : errorKind === 'not-found' ? labels.notFoundBody
            : labels.failure

  function mapProblem(code: string | undefined): ErrorKind {
    if (code === 'role-change-stale') return 'stale'
    if (code === 'role-change-invalid') return 'invalid'
    if (code === 'role-change-confirm-required') return 'confirm-required'
    if (code === 'role-detail-denied') return 'denied'
    if (code === 'role-not-found') return 'not-found'
    return 'failure'
  }

  async function runPreview(kind: ChangeKind, search: string, page: number) {
    if (busy) return
    setErrorKind(null)
    setSaved(false)
    setBusy(true)
    try {
      const result = await previewRoleChange({
        data: { workspaceId, roleId, csrf: csrfToken, ...buildBody(kind, search, page) },
      })
      if (result.status === 401) { window.location.href = `/login?return_to=${returnTo}`; return }
      if (result.problem) {
        const kind2 = mapProblem(result.problem.code)
        setErrorKind(kind2)
        if (kind2 === 'stale') {
          setImpact(null)
          await router.invalidate()
        }
        return
      }
      setImpact(result.value)
      setImpactKind(kind)
      setImpactPage(page)
      setConfirm(false)
    } catch {
      setErrorKind('failure')
    } finally {
      setBusy(false)
    }
  }

  async function onApply() {
    if (busy || !impact || !confirm) return
    setErrorKind(null)
    setSaved(false)
    setBusy(true)
    try {
      const result = await applyRoleChange({
        data: {
          workspaceId, roleId, csrf: csrfToken,
          ...buildBody(impactKind, impactSearch, impactPage),
          previewToken: impact.previewToken, confirm: true,
        },
      })
      if (result.status === 401) { window.location.href = `/login?return_to=${returnTo}`; return }
      if (result.problem) {
        const kind2 = mapProblem(result.problem.code)
        setErrorKind(kind2)
        if (kind2 === 'stale') {
          setImpact(null)
          setConfirm(false)
          await router.invalidate()
        }
        return
      }
      if (impactKind === 'update') {
        setBaseline(draftSnapshot)
        setVersion((v) => v + 1)
        setImpact(null)
        setConfirm(false)
        setImpactSearch('')
        setImpactPage(1)
        setSaved(true)
        await router.invalidate()
      } else {
        allowExit.current = true
        window.location.assign(`${base}/settings/roles`)
      }
    } catch {
      setErrorKind('failure')
    } finally {
      setBusy(false)
    }
  }

  function toggleValue(list: string[], value: string, checked: boolean): string[] {
    return checked ? [...list, value] : list.filter((v) => v !== value)
  }

  const groups = catalogGroups(context.catalog)
  const parentChoices = context.roles.filter((r) => r.id !== roleId)
  const hasNext = impact !== null && (impactPage * 20 < impact.memberCount || impactPage * 20 < impact.roleCount)

  return (
    <div className="flex flex-col gap-8">
      <p>
        <a className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} href={`${base}/settings/roles`}>{labels.back}</a>
      </p>

      <header>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1 text-sm opacity-80">{labels.subtitle}</p>
        <p className="mt-2">{labels.intro}</p>
      </header>

      {saved ? (
        <div role="status" className={alertVariants({ variant: 'success' })}><span>{labels.saved}</span></div>
      ) : null}

      {errorKind ? (
        <div ref={errorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'outline-none' })}>
          <span>{errorText}</span>
        </div>
      ) : null}
      {errorKind === 'stale' && context.role ? (
        <section className="rounded-sm border border-border p-4" aria-labelledby="current-role-heading">
          <h2 id="current-role-heading" className="font-semibold">
            {locale === 'es' ? 'Rol guardado actualmente' : 'Currently saved role'}
          </h2>
          <p>{labels.name}: {context.role.name}</p>
          <p>{labels.parents}: {context.role.parentIds.map((id) => context.roles.find((r) => r.id === id)?.name ?? id).join(', ') || '—'}</p>
          <p>{labels.grants}: {context.role.grants.map((g) => grantValue(g.permission, g.conditions)).join(', ') || '—'}</p>
          <p>{locale === 'es' ? 'Tu borrador se ha conservado. Revisa el rol guardado antes de volver a previsualizarlo.' : 'Your draft is preserved. Review the saved role before previewing your changes again.'}</p>
          <button type="button" className={buttonVariants({ variant: 'outline', className: 'mt-3 min-h-11' })} onClick={() => {
            if (context.role) setVersion(context.role.version)
            setErrorKind(null)
          }}>
            {locale === 'es' ? 'Revisar mi borrador con la versión actual' : 'Review my draft against the current version'}
          </button>
        </section>
      ) : null}

      <form
        method="post"
        action={`${base}/settings/roles/${encodeURIComponent(roleId)}/form`}
        aria-busy={busy}
        onSubmit={(event) => {
          event.preventDefault()
          void runPreview(isCreate ? 'create' : 'update', '', 1)
        }}
      >
        <input type="hidden" name="csrf" value={csrfToken} />
        <input type="hidden" name="kind" value={isCreate ? 'create' : 'update'} />
        <input type="hidden" name="expectedVersion" value={isCreate ? 0 : version} />
        <div className={cardClass}>
          <div className="flex flex-col gap-4 p-6 sm:p-8">
            <fieldset disabled={!canEdit || impact !== null} className="flex flex-col gap-4">
              <div>
                <label htmlFor="role-name" className="block font-medium">{labels.name}</label>
                <ShadcnInput
                  id="role-name"
                  name="name"
                  type="text"
                  required
                  maxLength={120}
                  value={name}
                  onChange={(event) => setName(event.target.value)}
                  className="mt-1 min-h-11 w-full max-w-md"
                />
              </div>

              <fieldset className="rounded-sm border border-border p-4">
                <legend className="font-semibold">{labels.parents}</legend>
                <p className="mt-1">{labels.parentsHelp}</p>
                {parentChoices.map((role) => (
                  <label key={role.id} className="mt-2 flex min-h-11 items-center gap-2">
                    <Checkbox
                      name="parent"
                      value={role.id}
                      checked={parentIds.includes(role.id)}
                      onChange={(event) => setParentIds((prev) => toggleValue(prev, role.id, event.target.checked))}
                    />
                    {role.name}
                  </label>
                ))}
              </fieldset>

              <fieldset className="rounded-sm border border-border p-4">
                <legend className="font-semibold">{labels.grants}</legend>
                <p className="mt-1">{labels.grantsHelp}</p>
                {groups.map((group) => {
                  return (
                    <Collapsible
                      key={group.name}
                      className="mt-3 rounded-sm border border-border bg-background"
                      trigger={groupLabel(group.name)}
                      // shortcut: [&>svg:last-child]:hidden hides the wrapper's chevron (no chevron in the old summary); drop when ui/collapsible gains a chevron opt-out.
                      triggerClassName="px-4 font-medium [&>svg:last-child]:hidden"
                    >
                      <div className="px-4 pb-4">
                        {group.entries.map((entry) => (
                          <fieldset key={entry.permission} className="mt-2">
                            <legend className="font-medium">{actionLabel(entry.action)}</legend>
                            {grantOptions(entry).map((conditions) => {
                              const value = grantValue(entry.permission, conditions)
                              return (
                                <label key={value} className="mt-1 flex min-h-11 items-center gap-2">
                                  <Checkbox
                                    name="grant"
                                    value={value}
                                    checked={selected.includes(value)}
                                    onChange={(event) => setSelected((prev) => toggleValue(prev, value, event.target.checked))}
                                  />
                                  {conditions.length === 0
                                    ? labels.unconditional
                                    : conditions.map((c) => conditionLabel(c)).join(' + ')}
                                </label>
                              )
                            })}
                          </fieldset>
                        ))}
                      </div>
                    </Collapsible>
                  )
                })}
              </fieldset>
            </fieldset>

            {lacksRead ? <p role="status">{labels.readWarning}</p> : null}

            {canEdit ? (
              <button type="submit" name="action" value="preview" disabled={busy || impact !== null || errorKind === 'stale'} className={buttonVariants({ variant: 'default', className: 'min-h-11 w-full sm:w-auto' })}>
                {labels.preview}
              </button>
            ) : null}
          </div>
        {impact ? (
          <button type="button" className={buttonVariants({ variant: 'outline', className: 'mt-4 min-h-11' })} onClick={() => { setImpact(null); setConfirm(false) }}>
            {locale === 'es' ? 'Editar borrador' : 'Edit draft'}
          </button>
        ) : null}
        </div>

        {impact ? (
          <section aria-labelledby="role-impact-title" className={`${cardClass} mt-8`}>
            <div className="flex flex-col gap-4 p-6 sm:p-8">
              <h2 id="role-impact-title" ref={impactRef} tabIndex={-1} className="text-xl font-bold outline-none">
                {labels.impact}
              </h2>
              <p>
                {(locale === 'es'
                  ? `Miembros afectados visibles: ${impact.memberCount}. Roles dependientes visibles: ${impact.roleCount}.`
                  : `Visible affected members: ${impact.memberCount}. Visible dependent roles: ${impact.roleCount}.`)}
              </p>
              {impact.uncertain ? <p>{labels.uncertain}</p> : null}

              <div>
                <label htmlFor="impact-search" className="block font-medium">{labels.search}</label>
                <div className="mt-1 flex flex-wrap gap-2">
                  <ShadcnInput
                    id="impact-search"
                    type="search"
                    value={impactSearch}
                    onChange={(event) => setImpactSearch(event.target.value)}
                    className="min-h-11 w-full max-w-md"
                  />
                  <button
                    type="button"
                    disabled={busy}
                    className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}
                    onClick={() => void runPreview(impactKind, impactSearch, 1)}
                  >
                    {labels.searchButton}
                  </button>
                </div>
              </div>

              <h3 className="font-semibold">{labels.members}</h3>
              <ul className="list-disc ps-6">
                {impact.members.map((member) => (
                  <li key={member.id}>
                    <strong>{member.email}</strong>
                    {member.becomesRoleless ? <p>{labels.roleless}</p> : null}
                    {member.becomesPermissionless ? <p>{labels.permissionless}</p> : null}
                    {member.uncertain ? <p>{labels.uncertain}</p> : null}
                    <p>{labels.gains}: {member.gains.join(', ') || '—'}</p>
                    <p>{labels.losses}: {member.losses.join(', ') || '—'}</p>
                  </li>
                ))}
              </ul>

              <h3 className="font-semibold">{labels.dependents}</h3>
              <ul className="list-disc ps-6">
                {impact.dependentRoles.map((role) => (
                  <li key={role.id}>
                    <strong>{role.name}</strong>
                    {role.uncertain ? <p>{labels.uncertain}</p> : null}
                    <p>{labels.gains}: {role.gains.join(', ') || '—'}</p>
                    <p>{labels.losses}: {role.losses.join(', ') || '—'}</p>
                  </li>
                ))}
              </ul>

              <nav aria-label={labels.impact} className="flex items-center gap-2">
                {impactPage > 1 ? (
                  <button
                    type="button"
                    disabled={busy}
                    className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}
                    onClick={() => void runPreview(impactKind, impactSearch, impactPage - 1)}
                  >
                    {labels.previous}
                  </button>
                ) : null}
                <span>{impactPage}</span>
                {hasNext ? (
                  <button
                    type="button"
                    disabled={busy}
                    className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}
                    onClick={() => void runPreview(impactKind, impactSearch, impactPage + 1)}
                  >
                    {labels.next}
                  </button>
                ) : null}
              </nav>

              <label className="flex min-h-11 items-center gap-2">
                <Checkbox
                  required
                  checked={confirm}
                  onChange={(event) => setConfirm(event.target.checked)}
                />
                {labels.confirm}
              </label>
              <button
                type="button"
                disabled={busy || !confirm}
                className={buttonVariants({ variant: 'default', className: 'min-h-11 w-full sm:w-auto' })}
                onClick={() => void onApply()}
              >
                {busy ? labels.applying : labels.apply}
              </button>
            </div>
          </section>
        ) : null}
      </form>

      {!isCreate && context.canDelete ? (
        <form method="post" action={`${base}/settings/roles/${encodeURIComponent(roleId)}/form`} aria-labelledby="role-delete-title" className={cardClass} onSubmit={(event) => { event.preventDefault(); void runPreview('delete', '', 1) }}>
          <div className="flex flex-col gap-4 p-6 sm:p-8">
            <input type="hidden" name="csrf" value={csrfToken} />
            <input type="hidden" name="kind" value="delete" />
            <input type="hidden" name="expectedVersion" value={version} />
            <h2 id="role-delete-title" className="text-xl font-bold">{labels.deletePreview}</h2>
            <p>{labels.deleteWarning}</p>
            <button
              type="submit"
              name="action"
              value="preview"
              disabled={busy || impact !== null}
              className={buttonVariants({ variant: 'destructive', className: 'min-h-11 w-full sm:w-auto' })}
            >
              {labels.deletePreview}
            </button>
          </div>
        </form>
      ) : null}
    </div>
  )
}
