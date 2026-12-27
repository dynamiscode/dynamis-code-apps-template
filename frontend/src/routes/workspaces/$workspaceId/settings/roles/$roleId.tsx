import { defineSettingsPage } from '../../../../../settings/types'
import { Alert } from '../../../../../components/ui/alert'
import { Checkbox } from '../../../../../components/ui/checkbox'
import { Button, buttonVariants } from '../../../../../components/ui/button'
import { Input } from '../../../../../components/ui/input'
import { useEffect, useRef, useState } from 'react'
import { Link, createFileRoute, useNavigate } from '@tanstack/react-router'
import { RoutePending } from '../../../../../lib/route-boundaries'
import { parseRouteId } from '../../../../../lib/route-id'
import { createLabels, withCommonLabels, useLocale, type Locale, useLabels } from '../../../../../lib/locale'
import { useSelector } from '@tanstack/react-form'
import { z } from 'zod'
import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import { useAppForm, FIELD_CLASS } from '../../../../../lib/app-form'
import { applyRoleChange, previewRoleChange, roleDetailOptions, type RoleDetailView } from '../../../../../server/role-detail'
import type {
  RoleChangeRequest,
  RoleDetailCatalogEntry,
  RoleDetailContext,
  RoleDetailGrant,
  RoleDetailImpact,
} from '../../../../../server/private-ui-types'
import { PageHeader } from '../../../../../components/PageHeader'
import { panelVariants } from '../../../../../components/ui/panel'
import { headingPageClass, pageStackClass, textLinkClass } from '../../../../../lib/table-classes'
import { goToLogin } from '../../../../../lib/auth-redirects'
import { DeniedScreen } from '../../../../../lib/status-screen'

type ChangeKind = RoleChangeRequest['kind']
type ErrorKind = 'invalid' | 'stale' | 'denied' | 'confirm-required' | 'not-found' | 'failure'

// Legacy roles.* strings, kept word for word in both locales.
const LABELS = withCommonLabels({
    title: 'Roles', subtitle: 'Access & integrations', back: 'Back to roles',
    intro: 'Manage workspace roles and their access.',
    signedOut: 'Sign in to view this role.',
    notFound: 'Role not found', notFoundBody: 'This role is not available.',
saved: 'Role saved.',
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
    duplicate: 'Duplicate role',
    duplicateHint: 'Prefilled from an existing role. Review the name and grants before previewing.',
    confirmRequired: 'Review and confirm the impact before applying.',
    stale: 'This preview is out of date. Refresh the role and review your changes again.',
    forbidden: 'You no longer have authority for this change. Adjust your draft or ask an administrator.',
    invalid: 'The change is invalid. Review the role name, inheritance and grants.',
    failure: 'Unable to save this role. Please try again.',
    currentlySavedRole: 'Currently saved role',
    draftPreserved: 'Your draft is preserved. Review the saved role before previewing your changes again.',
    reviewDraft: 'Review my draft against the current version',
    editDraft: 'Edit draft',
}, {
    title: 'Roles', subtitle: 'Acceso e integraciones', back: 'Volver a roles',
    intro: 'Administra los roles del espacio de trabajo y sus accesos.',
    signedOut: 'Inicia sesión para ver este rol.',
    notFound: 'Rol no encontrado', notFoundBody: 'Este rol no está disponible.',
saved: 'Rol guardado.',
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
    duplicate: 'Duplicar rol',
    duplicateHint: 'Completado desde un rol existente. Revisa el nombre y los permisos antes de previsualizar.',
    confirmRequired: 'Revisa y confirma el impacto antes de aplicar.',
    stale: 'Esta vista previa está desactualizada. Actualiza el rol y revisa los cambios de nuevo.',
    forbidden: 'Ya no tienes autorización para este cambio. Ajusta el borrador o consulta a un administrador.',
    invalid: 'El cambio no es válido. Revisa el nombre, la herencia y los permisos del rol.',
    failure: 'No se pudo guardar este rol. Inténtalo de nuevo.',
    currentlySavedRole: 'Rol guardado actualmente',
    draftPreserved: 'Tu borrador se ha conservado. Revisa el rol guardado antes de volver a previsualizarlo.',
    reviewDraft: 'Revisar mi borrador con la versión actual',
    editDraft: 'Editar borrador',
  })

const GROUPS = createLabels({
    workspace: 'Workspace settings', members: 'Members', invitations: 'Invitations', roles: 'Roles',
    audit: 'Audit history', exports: 'Exports', member_tokens: "Other members' tokens", provisioning: 'Provisioning',
    clients: 'Clients', client_fields: 'Client fields', engagements: 'Engagements', engagement_stages: 'Engagement stages',
    catalog_entries: 'Catalog entries', prices: 'Prices', currencies: 'Currencies', scheduling_resources: 'Scheduling resources',
    working_hours: 'Working hours', bookings: 'Bookings', transactions: 'Transactions', transaction_totals: 'Transaction totals',
    payment_methods: 'Payment methods', expense_categories: 'Expense categories', files: 'Files',
    public_intake: 'Public intake', webhooks: 'Webhooks', workspace_email: 'Workspace email', shared_views: 'Shared views',
}, {
    workspace: 'Configuración del espacio', members: 'Miembros', invitations: 'Invitaciones', roles: 'Roles',
    audit: 'Historial de auditoría', exports: 'Exportaciones', member_tokens: 'Tokens de otros miembros', provisioning: 'Aprovisionamiento',
    clients: 'Clientes', client_fields: 'Campos de clientes', engagements: 'Gestiones', engagement_stages: 'Etapas de gestión',
    catalog_entries: 'Elementos del catálogo', prices: 'Precios', currencies: 'Monedas', scheduling_resources: 'Recursos de agenda',
    working_hours: 'Horario de trabajo', bookings: 'Reservas', transactions: 'Transacciones', transaction_totals: 'Totales de transacciones',
    payment_methods: 'Métodos de pago', expense_categories: 'Categorías de gastos', files: 'Archivos',
    public_intake: 'Solicitud pública', webhooks: 'Webhooks', workspace_email: 'Correo del espacio', shared_views: 'Vistas compartidas',
  })

const ACTIONS = createLabels({
    read: 'Read', create: 'Create', update: 'Update', archive: 'Archive', restore: 'Restore',
    delete: 'Delete', assign: 'Assign', resend: 'Resend', manage_others: 'Manage', manage: 'Manage',
    void: 'Void', rotate: 'Rotate',
}, {
    read: 'Leer', create: 'Crear', update: 'Actualizar', archive: 'Archivar', restore: 'Restaurar',
    delete: 'Eliminar', assign: 'Asignar', resend: 'Reenviar', manage_others: 'Administrar', manage: 'Administrar',
    void: 'Anular', rotate: 'Rotar',
  })

const CONDITIONS = createLabels({
    created_by_current_member: 'Created by current member',
    assigned_to_current_member: 'Assigned to current member',
}, {
    created_by_current_member: 'Creado por el miembro actual',
    assigned_to_current_member: 'Asignado al miembro actual',
  })



// catch+prefault: missing/invalid -> undefined (same textParam shape as engagements/new).
const roleDetailSearchSchema = z.object({
  from: z.string().min(1).optional().catch(undefined).prefault(undefined),
})

export const settings = defineSettingsPage({ id: 'roleDetail', scope: 'people', path: '/workspaces/$workspaceId/settings/roles/$roleId', label: { en: 'Roles', es: 'Roles' }, order: 704, hidden: true, gate: { anyPermissions: ['roles:read', 'roles:create', 'roles:update', 'roles:delete', 'roles:assign'] } })
export const Route = createFileRoute('/workspaces/$workspaceId/settings/roles/$roleId')({
  head: () => ({ meta: [{ title: 'Roles' }] }),
  validateSearch: roleDetailSearchSchema,
  loaderDeps: ({ search }) => ({ from: search.from }),
  loader: async ({ params, deps, context }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) return { status: 'denied' as const }
    // QUERY-17: role detail is critical page data, so await (no .catch
    // noop); a failed load propagates to the error boundary as before.
    // QUERY-10: this await is the mandatory prefetch for useSuspenseQuery.
    const result = await context.queryClient.query(roleDetailOptions({ workspaceId, roleId: params.roleId }))
    // Duplicate (P3 clone): ?from=<roleId> on the create route prefetches the
    // source role through the same authorized detail read; the component
    // uses it only as create-form initial values. No new endpoint.
    if (params.roleId === 'new' && deps.from && deps.from !== 'new') {
      await context.queryClient.query(roleDetailOptions({ workspaceId, roleId: deps.from }))
    }
    return result
  },
  pendingComponent: RoutePending,
  component: RoleDetailPage,
})

function grantValue(permission: string, conditions: string[]): string {
  return [permission, ...conditions].join('|')
}

type RoleDraftValues = { name: string; parentIds: string[]; grants: string[] }

function draftSnapshotOf(values: RoleDraftValues): string {
  return JSON.stringify({ name: values.name, parents: [...values.parentIds].sort(), grants: [...values.grants].sort() })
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
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const workspaceIdNum = Number(params.workspaceId)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided denied view here instead of querying. Valid ids
  // render via RoleDetailContent (all hooks live there), whose options
  // the loader already prefetched through queryClient.query.
  if (!Number.isInteger(workspaceIdNum) || workspaceIdNum <= 0 || params.roleId.length === 0) {
    return <RoleDetailStatusView data={loaderData} workspaceIdParam={params.workspaceId} />
  }
  return <RoleDetailContent workspaceIdNum={workspaceIdNum} roleId={params.roleId} />
}

function RoleDetailStatusView({ data, workspaceIdParam }: { data: RoleDetailView; workspaceIdParam: string }) {
  const labels = useLabels(LABELS)
  const backLink = (
    <p className="mt-2">
      <Link className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} to="/workspaces/$workspaceId/settings/roles" params={{ workspaceId: workspaceIdParam }}>{labels.back}</Link>
    </p>
  )
  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className={headingPageClass}>{labels.signedOut}</h1>
        {backLink}
        <p className="mt-2">
          <Link className={textLinkClass} to="/">{labels.home}</Link>
        </p>
      </main>
    )
  }
  if (data.status === 'denied') {
    return (
      <DeniedScreen title={labels.denied} body={labels.deniedBody}>
        {backLink}
      </DeniedScreen>
    )
  }
  if (data.status === 'not-found') {
    return (
      <main role="alert">
        <h1 className={headingPageClass}>{labels.notFound}</h1>
        <p className="mt-2">{labels.notFoundBody}</p>
        {backLink}
      </main>
    )
  }
  return null
}

function RoleDetailContent({ workspaceIdNum, roleId: routeRoleId }: { workspaceIdNum: number; roleId: string }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited). signed-out/denied/
  // not-found arrive as resolved values, not throws, so their branches
  // below render unchanged.
  const { data } = useSuspenseQuery(roleDetailOptions({ workspaceId: workspaceIdNum, roleId: routeRoleId }))
  const locale = useLocale()
  const labels = LABELS[locale]
  const queryClient = useQueryClient()
  const navigate = useNavigate()

  const context: RoleDetailContext | null = data.status === 'ok' ? data.context : null
  const isCreate = context?.roleId === 'new'
  // Duplicate (P3 clone): create route + ?from=<id> reads the source role via
  // the same detail options (same query when not duplicating, so no extra
  // fetch). Source only seeds initial form values below; kind stays create
  // with expectedVersion 0, and backend preview/apply re-authorize as usual.
  // Invalid/denied/not-found source -> sourceRole null -> blank create.
  const search = Route.useSearch()
  const duplicateFrom = routeRoleId === 'new' && search.from && search.from !== 'new' ? search.from : null
  const { data: sourceData } = useSuspenseQuery(roleDetailOptions({ workspaceId: workspaceIdNum, roleId: duplicateFrom ?? routeRoleId }))
  const sourceRole = duplicateFrom && sourceData.status === 'ok' ? sourceData.context.role : null
  const initialName = context?.role?.name ?? (sourceRole ? `${sourceRole.name} (${locale === 'es' ? 'copia' : 'copy'})`.slice(0, 120) : '')
  const initialParentIds = context?.role?.parentIds ?? sourceRole?.parentIds ?? []
  const initialGrants = (context?.role?.grants ?? sourceRole?.grants ?? []).map((g) => grantValue(g.permission, g.conditions))
  const [version, setVersion] = useState(() => context?.role?.version ?? 0)
  const [baseline, setBaseline] = useState(() => draftSnapshotOf({
    name: initialName,
    parentIds: initialParentIds,
    grants: initialGrants,
  }))
  // Single app form (no withForm split: preview->apply reuses these values plus
  // previewToken/confirm held outside the form, and delete is confirmation-only,
  // so splitting would only pass the same props through). parentIds/grants are
  // array-valued fields (FORM-18): CheckboxField toggles membership.
  const form = useAppForm({
    defaultValues: {
      name: initialName,
      parentIds: [...initialParentIds],
      grants: initialGrants,
    } satisfies RoleDraftValues,
    onSubmit: async ({ value }) => {
      await runPreview(isCreate ? 'create' : 'update', '', 1, value)
    },
  })
  const values = useSelector(form.store, (state) => state.values)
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


  useEffect(() => { if (errorKind) errorRef.current?.focus() }, [errorKind])
  useEffect(() => { if (impact) impactRef.current?.focus() }, [impact])
  const draftSnapshot = draftSnapshotOf(values)
  const dirty = draftSnapshot !== baseline
  useEffect(() => {
    if (!dirty) return
    const warn = (event: BeforeUnloadEvent) => {
      event.preventDefault()
      event.returnValue = ''
    }
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [dirty])

  const statusBackLink = (
    <p className="mt-2">
      <Link className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} to="/workspaces/$workspaceId/settings/roles" params={{ workspaceId: String(workspaceIdNum) }}>{labels.back}</Link>
    </p>
  )
  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className={headingPageClass}>{labels.signedOut}</h1>
        {statusBackLink}
        <p className="mt-2">
          <Link className={textLinkClass} to="/">{labels.home}</Link>
        </p>
      </main>
    )
  }
  if (data.status === 'denied') {
    return (
      <DeniedScreen title={labels.denied} body={labels.deniedBody}>
        {statusBackLink}
      </DeniedScreen>
    )
  }
  if (data.status === 'not-found' || !context) {
    return (
      <main role="alert">
        <h1 className={headingPageClass}>{labels.notFound}</h1>
        <p className="mt-2">{labels.notFoundBody}</p>
        {statusBackLink}
      </main>
    )
  }

  const workspaceId = context.workspaceId
  const roleId = context.roleId
  const csrfToken = data.status === 'ok' ? (data.csrf ?? '') : ''
  const base = `/workspaces/${workspaceId}`
  const returnTo = `/workspaces/${workspaceId}/settings/roles/${roleId}`
  const canEdit = isCreate ? context.canCreate : context.canUpdate
  const labelsFor = (map: Record<Locale, Record<string, string>>, value: string) =>
    map[locale][value] ?? value.replaceAll('_', ' ')
  const groupLabel = (value: string) => labelsFor(GROUPS, value)
  const actionLabel = (value: string) => labelsFor(ACTIONS, value)
  const conditionLabel = (value: string) => labelsFor(CONDITIONS, value)

  const draftGrants = (grants: string[]): RoleDetailGrant[] =>
    grants.map((value) => {
      const [permission = '', ...conditions] = value.split('|')
      return { permission, conditions }
    })

  function buildBody(kind: ChangeKind, search: string, page: number, draft: RoleDraftValues): RoleChangeRequest {
    if (kind === 'delete') {
      return { kind, expectedVersion: version, name: '', parentIds: [], grants: [], search, page }
    }
    return {
      kind: isCreate ? 'create' : 'update',
      expectedVersion: isCreate ? 0 : version,
      name: draft.name, parentIds: draft.parentIds, grants: draftGrants(draft.grants), search, page,
    }
  }

  const selectedPermissions = new Set(draftGrants(values.grants).map((g) => g.permission))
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

  async function runPreview(kind: ChangeKind, search: string, page: number, draft: RoleDraftValues = form.state.values) {
    if (busy) return
    setErrorKind(null)
    setSaved(false)
    setBusy(true)
    try {
      const result = await previewRoleChange({
        data: { workspaceId, roleId, csrf: csrfToken, ...buildBody(kind, search, page, draft) },
      })
      if (result.status === 401) { goToLogin(returnTo); return }
      if (result.problem) {
        const kind2 = mapProblem(result.problem.code)
        setErrorKind(kind2)
        if (kind2 === 'stale') {
          setImpact(null)
          await queryClient.invalidateQueries({ queryKey: ['role-detail', { workspaceId: workspaceIdNum, roleId }] })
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
      const draft = form.state.values
      const result = await applyRoleChange({
        data: {
          workspaceId, roleId, csrf: csrfToken,
          ...buildBody(impactKind, impactSearch, impactPage, draft),
          previewToken: impact.previewToken, confirm: true,
        },
      })
      if (result.status === 401) { goToLogin(returnTo); return }
      if (result.problem) {
        const kind2 = mapProblem(result.problem.code)
        setErrorKind(kind2)
        if (kind2 === 'stale') {
          setImpact(null)
          setConfirm(false)
          await queryClient.invalidateQueries({ queryKey: ['role-detail', { workspaceId: workspaceIdNum, roleId }] })
        }
        return
      }
      if (impactKind === 'update') {
        setBaseline(draftSnapshotOf(draft))
        setVersion((v) => v + 1)
        setImpact(null)
        setConfirm(false)
        setImpactSearch('')
        setImpactPage(1)
        setSaved(true)
        await queryClient.invalidateQueries({ queryKey: ['role-detail', { workspaceId: workspaceIdNum, roleId }] })
      } else {
        await navigate({ to: '/workspaces/$workspaceId/settings/roles', params: { workspaceId: String(workspaceId) } })
      }
    } catch {
      setErrorKind('failure')
    } finally {
      setBusy(false)
    }
  }

  const groups = catalogGroups(context.catalog)
  const parentChoices = context.roles.filter((r) => r.id !== roleId)
  const hasNext = impact !== null && (impactPage * 20 < impact.memberCount || impactPage * 20 < impact.roleCount)

  return (
    <div className={pageStackClass}>
      <p>
        <Link className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} to="/workspaces/$workspaceId/settings/roles" params={{ workspaceId: String(workspaceId) }}>{labels.back}</Link>
      </p>

      <PageHeader title={labels.title} description={labels.subtitle} />
      <p>{labels.intro}</p>
        {isCreate && sourceRole ? <p className="mt-2" role="status">{labels.duplicateHint}</p> : null}
        {!isCreate && context.canCreate ? (
          <p className="mt-3">
            <Link className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} to="/workspaces/$workspaceId/settings/roles/$roleId" params={{ workspaceId: String(workspaceId), roleId: 'new' }} search={{ from: roleId }}>
              {labels.duplicate}
            </Link>
          </p>
        ) : null}

      {saved ? (
        <Alert variant="success" role="status" ><span>{labels.saved}</span></Alert>
      ) : null}

      {errorKind ? (
        <Alert variant="destructive" ref={errorRef} tabIndex={-1} role="alert" className="outline-none">
          <span>{errorText}</span>
        </Alert>
      ) : null}
      {errorKind === 'stale' && context.role ? (
        <section className="min-w-0 border-t border-border py-3" aria-labelledby="current-role-heading">
          <h2 id="current-role-heading" className="font-semibold">
            {labels.currentlySavedRole}
          </h2>
          <p>{labels.name}: {context.role.name}</p>
          <p>{labels.parents}: {context.role.parentIds.map((id) => context.roles.find((r) => r.id === id)?.name ?? id).join(', ') || '—'}</p>
          <p>{labels.grants}: {context.role.grants.map((g) => grantValue(g.permission, g.conditions)).join(', ') || '—'}</p>
          <p>{labels.draftPreserved}</p>
          <Button type="button" className="mt-3 min-h-11" onClick={() => {
            if (context.role) setVersion(context.role.version)
            setErrorKind(null)
          }}>
            {labels.reviewDraft}
          </Button>
        </section>
      ) : null}

      <form
        aria-busy={busy}
        onSubmit={(event) => {
          event.preventDefault()
          void form.handleSubmit()
        }}
      >
        <input type="hidden" name="kind" value={isCreate ? 'create' : 'update'} />
        <input type="hidden" name="expectedVersion" value={isCreate ? 0 : version} />
        <div className={panelVariants({ className: 'p-0' })}>
          <div className="flex flex-col gap-4 p-3 sm:p-5">
            <fieldset disabled={!canEdit || impact !== null} className="flex flex-col gap-4">
              <div>
                <form.AppField name="name">
                  {(field) => (
                    <field.TextField
                      id="role-name"
                      name="name"
                      type="text"
                      required
                      maxLength={120}
                      label={labels.name}
                      labelClassName="block font-medium"
                      className={FIELD_CLASS}
                    />
                  )}
                </form.AppField>
              </div>

              <fieldset className="min-w-0 border-t border-border py-3">
                <legend className="font-semibold">{labels.parents}</legend>
                <p className="mt-1">{labels.parentsHelp}</p>
                <form.AppField name="parentIds">
                  {(field) => parentChoices.map((role) => (
                    <field.CheckboxField
                      key={role.id}
                      id={`role-parent-${role.id}`}
                      name="parent"
                      value={role.id}
                      label={role.name}
                      wrapperClassName="mt-2 flex min-h-11 items-center gap-2"
                    />
                  ))}
                </form.AppField>
              </fieldset>

              <fieldset className="min-w-0 border-t border-border py-3">
                <legend className="font-semibold">{labels.grants}</legend>
                <p className="mt-1">{labels.grantsHelp}</p>
                <label className="mt-3 flex flex-wrap items-center gap-2 text-sm font-medium">
                  {locale === 'es' ? 'Ir a permisos de' : 'Jump to permissions for'}
                  <select className="min-h-11 min-w-0 max-w-full rounded-md border border-input bg-background px-3"
                    value="" onChange={event => document.getElementById(event.target.value)?.focus()}>
                    <option value="">{locale === 'es' ? 'Elegir sección' : 'Choose section'}</option>
                    {groups.map((group, index) => (
                      <option key={group.name} value={`role-grants-group-${index}`}>{groupLabel(group.name)}</option>
                    ))}
                  </select>
                </label>
                {groups.map((group, groupIndex) => {
                  return (
                    <section
                      key={group.name}
                      aria-labelledby={`role-grants-group-${groupIndex}`}
                      className="mt-3 border-t border-border pb-3"
                    >
                      <h3 id={`role-grants-group-${groupIndex}`} tabIndex={-1} className="flex min-h-11 items-center font-semibold">{groupLabel(group.name)}</h3>
                      <div className="grid gap-x-6 gap-y-2 lg:grid-cols-2">
                        {group.entries.map((entry) => (
                          <fieldset key={entry.permission} className="mt-2">
                            <legend className="font-medium">{actionLabel(entry.action)}</legend>
                            <form.AppField name="grants">
                              {(field) => grantOptions(entry).map((conditions) => {
                                const value = grantValue(entry.permission, conditions)
                                return (
                                  <field.CheckboxField
                                    key={value}
                                    id={`role-grant-${value.replace(/[^a-zA-Z0-9_-]/g, '-')}`}
                                    name="grant"
                                    value={value}
                                    label={conditions.length === 0
                                      ? labels.unconditional
                                      : conditions.map((c) => conditionLabel(c)).join(' + ')}
                                    wrapperClassName="mt-1 flex min-h-11 items-center gap-2"
                                  />
                                )
                              })}
                            </form.AppField>
                          </fieldset>
                        ))}
                      </div>
                    </section>
                  )
                })}
              </fieldset>
            </fieldset>

            {lacksRead ? <p role="status">{labels.readWarning}</p> : null}

            {canEdit ? (
              <Button type="submit" name="action" value="preview" disabled={busy || impact !== null || errorKind === 'stale'} className="min-h-11 w-full sm:w-auto">
                {labels.preview}
              </Button>
            ) : null}
          </div>
        {impact ? (
          <Button type="button" className="mt-4 min-h-11" onClick={() => { setImpact(null); setConfirm(false) }}>
            {labels.editDraft}
          </Button>
        ) : null}
        </div>

        {impact ? (
          <section aria-labelledby="role-impact-title" className={panelVariants({ className: 'p-0 mt-8' })}>
            <div className="flex flex-col gap-2 flex flex-col gap-4 p-6 sm:p-8">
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
                  <Input
                    id="impact-search"
                    type="search"
                    value={impactSearch}
                    onChange={(event) => setImpactSearch(event.target.value)}
                    className="min-h-11 w-full max-w-md"
                  />
                  <Button
                    type="button"
                    disabled={busy}
                    className="min-h-11"
                    onClick={() => void runPreview(impactKind, impactSearch, 1)}
                  >
                    {labels.searchButton}
                  </Button>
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
                  <Button
                    type="button"
                    disabled={busy}
                    className="min-h-11"
                    onClick={() => void runPreview(impactKind, impactSearch, impactPage - 1)}
                  >
                    {labels.previous}
                  </Button>
                ) : null}
                <span>{impactPage}</span>
                {hasNext ? (
                  <Button
                    type="button"
                    disabled={busy}
                    className="min-h-11"
                    onClick={() => void runPreview(impactKind, impactSearch, impactPage + 1)}
                  >
                    {labels.next}
                  </Button>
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
              <Button
                type="button"
                disabled={busy || !confirm}
                className="min-h-11 w-full sm:w-auto"
                onClick={() => void onApply()}
              >
                {busy ? labels.applying : labels.apply}
              </Button>
            </div>
          </section>
        ) : null}
      </form>

      {!isCreate && context.canDelete ? (
        <form aria-labelledby="role-delete-title" className={panelVariants({ className: 'p-0' })} onSubmit={(event) => { event.preventDefault(); void runPreview('delete', '', 1) }}>
          <div className="flex flex-col gap-2 flex flex-col gap-4 p-6 sm:p-8">
            <input type="hidden" name="kind" value="delete" />
            <input type="hidden" name="expectedVersion" value={version} />
            <h2 id="role-delete-title" className="text-xl font-bold">{labels.deletePreview}</h2>
            <p>{labels.deleteWarning}</p>
            <Button
              type="submit"
              name="action"
              value="preview"
              disabled={busy || impact !== null}
              variant="destructive" className="min-h-11 w-full sm:w-auto"
            >
              {labels.deletePreview}
            </Button>
          </div>
        </form>
      ) : null}
    </div>
  )
}
