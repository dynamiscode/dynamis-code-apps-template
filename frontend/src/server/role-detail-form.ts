import { fetchAuthed, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import type { RoleChangeRequest, RoleDetailApplyResult, RoleDetailContext, RoleDetailImpact, ShellContext } from './private-ui-types'

type Locale = 'en' | 'es'
type Draft = RoleChangeRequest

const text = {
  en: {
    title: 'Role changes', draft: 'Your draft', name: 'Name', parents: 'Parent roles', grants: 'Permissions',
    preview: 'Preview changes', edit: 'Edit draft', apply: 'Apply changes', confirm: 'I have reviewed these changes and confirm',
    impact: 'Impact', members: 'Affected members', roles: 'Dependent roles', gains: 'Gains', losses: 'Losses',
    uncertain: 'Impact may be uncertain', roleless: 'Will have no roles', permissionless: 'Will have no permissions',
    search: 'Search members', page: 'Page', searchButton: 'Update impact', unconditional: 'Unconditional',
    stale: 'This role changed since your draft was opened. Compare the saved role before reviewing your draft again.',
    current: 'Currently saved role', version: 'Version', review: 'Review draft against current version',
    invalid: 'The role change is invalid. Review your draft and try again.', denied: 'You do not have permission to make this change.',
    signedOut: 'Your session has expired. Sign in and try again.', missing: 'This role is no longer available.',
    failed: 'The request could not be completed. Try again.', confirmRequired: 'Confirm the reviewed changes before applying.',
    back: 'Back to roles', delete: 'Delete role', noValues: 'None',
  },
  es: {
    title: 'Cambios del rol', draft: 'Tu borrador', name: 'Nombre', parents: 'Roles superiores', grants: 'Permisos',
    preview: 'Previsualizar cambios', edit: 'Editar borrador', apply: 'Aplicar cambios', confirm: 'He revisado y confirmo estos cambios',
    impact: 'Impacto', members: 'Miembros afectados', roles: 'Roles dependientes', gains: 'Permisos obtenidos', losses: 'Permisos perdidos',
    uncertain: 'El impacto puede ser incierto', roleless: 'No tendrá roles', permissionless: 'No tendrá permisos',
    search: 'Buscar miembros', page: 'Página', searchButton: 'Actualizar impacto', unconditional: 'Sin condiciones',
    stale: 'Este rol cambió desde que abriste el borrador. Compara el rol guardado antes de volver a revisar tu borrador.',
    current: 'Rol guardado actualmente', version: 'Versión', review: 'Revisar borrador con la versión actual',
    invalid: 'El cambio del rol no es válido. Revisa el borrador e inténtalo de nuevo.', denied: 'No tienes permiso para realizar este cambio.',
    signedOut: 'Tu sesión ha caducado. Inicia sesión e inténtalo de nuevo.', missing: 'Este rol ya no está disponible.',
    failed: 'No se pudo completar la solicitud. Inténtalo de nuevo.', confirmRequired: 'Confirma los cambios revisados antes de aplicarlos.',
    back: 'Volver a roles', delete: 'Eliminar rol', noValues: 'Ninguno',
  },
}

const escape = (value: string | number) => String(value).replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;').replaceAll("'", '&#39;')
const hidden = (name: string, value: string | number) => `<input type="hidden" name="${escape(name)}" value="${escape(value)}">`
const grantValue = (grant: Draft['grants'][number]) => [grant.permission, ...grant.conditions].join('|')

function draftFields(draft: Draft, csrf: string): string {
  return hidden('csrf', csrf) + hidden('kind', draft.kind) + hidden('expectedVersion', draft.expectedVersion) +
    hidden('name', draft.name) + draft.parentIds.map((parent) => hidden('parent', parent)).join('') +
    draft.grants.map((grant) => hidden('grant', grantValue(grant))).join('')
}

function document(locale: Locale, title: string, body: string, status = 200): Response {
  return new Response(`<!doctype html><html lang="${locale}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>${escape(title)}</title></head><body><main><h1>${escape(title)}</h1>${body}</main></body></html>`, {
    status, headers: { 'Content-Type': 'text/html; charset=utf-8', 'Cache-Control': 'private, no-store', 'X-Content-Type-Options': 'nosniff', 'Content-Security-Policy': "default-src 'none'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'" },
  })
}

function editor(context: RoleDetailContext, draft: Draft, csrf: string, action: string, locale: Locale): string {
  const t = text[locale]
  const selectedParents = new Set(draft.parentIds)
  const selectedGrants = new Set(draft.grants.map(grantValue))
  const parents = context.roles.filter((role) => role.id !== context.roleId).map((role) =>
    `<label><input type="checkbox" name="parent" value="${escape(role.id)}"${selectedParents.has(role.id) ? ' checked' : ''}> ${escape(role.name)}</label><br>`).join('')
  const knownParents = new Set(context.roles.map((role) => role.id))
  const extraParents = draft.parentIds.filter((id) => !knownParents.has(id) || id === context.roleId).map((id) =>
    `<label><input type="checkbox" name="parent" value="${escape(id)}" checked> ${escape(id)}</label><br>`).join('')
  const rendered = new Set<string>()
  const grants = context.catalog.map((entry) => {
    let options: string[][] = [[]]
    for (const condition of entry.conditions) options = [...options, ...options.map((option) => [...option, condition])]
    return `<fieldset><legend>${escape(entry.group)}: ${escape(entry.action)} (${escape(entry.permission)})</legend>${options.map((conditions) => {
      const value = grantValue({ permission: entry.permission, conditions })
      rendered.add(value)
      return `<label><input type="checkbox" name="grant" value="${escape(value)}"${selectedGrants.has(value) ? ' checked' : ''}> ${escape(conditions.length ? conditions.join(' + ') : t.unconditional)}</label><br>`
    }).join('')}</fieldset>`
  }).join('')
  const extraGrants = [...selectedGrants].filter((value) => !rendered.has(value)).map((value) =>
    `<label><input type="checkbox" name="grant" value="${escape(value)}" checked> ${escape(value)}</label><br>`).join('')
  const fields = draft.kind === 'delete' ? `<p>${escape(t.delete)}</p>${hidden('name', draft.name)}${draft.parentIds.map((id) => hidden('parent', id)).join('')}${draft.grants.map((grant) => hidden('grant', grantValue(grant))).join('')}` :
    `<label>${escape(t.name)} <input name="name" value="${escape(draft.name)}" required maxlength="120"></label><fieldset><legend>${escape(t.parents)}</legend>${parents}${extraParents}</fieldset><fieldset><legend>${escape(t.grants)}</legend>${grants}${extraGrants}</fieldset>`
  return `<form method="post" action="${escape(action)}"><h2>${escape(t.draft)}</h2>${hidden('csrf', csrf)}${hidden('kind', draft.kind)}${hidden('expectedVersion', draft.expectedVersion)}${fields}<button name="action" value="preview">${escape(t.preview)}</button></form>`
}

function impactHTML(impact: RoleDetailImpact, draft: Draft, csrf: string, action: string, locale: Locale): string {
  const t = text[locale]
  const list = (values: string[]) => escape(values.join(', ') || t.noValues)
  const item = (value: { gains: string[]; losses: string[]; uncertain: boolean }) =>
    `<p>${escape(t.gains)}: ${list(value.gains)}</p><p>${escape(t.losses)}: ${list(value.losses)}</p>${value.uncertain ? `<p>${escape(t.uncertain)}</p>` : ''}`
  const members = impact.members.map((member) => `<li><strong>${escape(member.email)}</strong>${item(member)}${member.becomesRoleless ? `<p>${escape(t.roleless)}</p>` : ''}${member.becomesPermissionless ? `<p>${escape(t.permissionless)}</p>` : ''}</li>`).join('')
  const roles = impact.dependentRoles.map((role) => `<li><strong>${escape(role.name)}</strong>${item(role)}</li>`).join('')
  const fields = draftFields(draft, csrf)
  return `<section><h2>${escape(t.impact)}</h2>${impact.uncertain ? `<p>${escape(t.uncertain)}</p>` : ''}<h3>${escape(t.members)} (${impact.memberCount})</h3><ul>${members}</ul><h3>${escape(t.roles)} (${impact.roleCount})</h3><ul>${roles}</ul></section>` +
    `<form method="post" action="${escape(action)}">${fields}<label>${escape(t.search)} <input name="search" value="${escape(draft.search ?? '')}"></label><label>${escape(t.page)} <input name="page" type="number" min="1" value="${escape(draft.page ?? 1)}"></label><button name="action" value="preview">${escape(t.searchButton)}</button></form>` +
    `<form method="post" action="${escape(action)}">${fields}${hidden('search', draft.search ?? '')}${hidden('page', draft.page ?? 1)}${hidden('previewToken', impact.previewToken)}<label><input type="checkbox" name="confirm" value="yes" required> ${escape(t.confirm)}</label><button name="action" value="apply">${escape(t.apply)}</button></form>` +
    `<form method="post" action="${escape(action)}">${fields}<button name="action" value="edit">${escape(t.edit)}</button></form>`
}

export async function handleRoleDetailForm(request: Request, workspaceId: number, roleId: string): Promise<Response> {
  const cookies: Record<string, string> = {}
  for (const part of (request.headers.get('cookie') ?? '').split(';')) {
    const separator = part.indexOf('=')
    if (separator < 0) continue
    const name = part.slice(0, separator).trim()
    if ((name !== sessionCookieName && name !== csrfCookieName) || name in cookies) continue
    const raw = part.slice(separator + 1).trim()
    try { cookies[name] = decodeURIComponent(raw.startsWith('"') && raw.endsWith('"') ? raw.slice(1, -1) : raw) } catch { continue }
  }
  const session = cookies[sessionCookieName]
  const base = `/workspaces/${workspaceId}/settings/roles`
  const action = `${base}/${encodeURIComponent(roleId)}/form`
  const path = `/_internal/ui/v1/workspaces/${workspaceId}/settings/roles/${encodeURIComponent(roleId)}/detail`
  const requestId = request.headers.get('x-request-id') ?? undefined
  let locale: Locale = 'en'
  const fail = (message: string, status: number) => document(locale, text[locale].title, `<p role="alert">${escape(message)}</p><p><a href="${escape(base)}">${escape(text[locale].back)}</a></p>`, status)
  if (!session) return fail(text[locale].signedOut, 401)
  if (request.method !== 'POST' || !publicOrigin || request.headers.get('origin') !== publicOrigin) return fail(text[locale].denied, 403)
  let form: FormData
  try { form = await request.formData() } catch { return fail(text[locale].invalid, 400) }
  const value = (key: string) => { const entry = form.get(key); return typeof entry === 'string' ? entry : '' }
  const values = (key: string) => form.getAll(key).filter((entry): entry is string => typeof entry === 'string')
  const csrf = value('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return fail(text[locale].denied, 403)
  const kind = value('kind')
  const command = value('action') || 'preview'
  const version = Number(value('expectedVersion'))
  const page = Number(value('page') || '1')
  if ((kind !== 'create' && kind !== 'update' && kind !== 'delete') || !['preview', 'apply', 'edit', 'delete', 'review'].includes(command) || !Number.isSafeInteger(version) || version < 0 || !Number.isSafeInteger(page) || page < 1) return fail(text[locale].invalid, 400)
  const draft: Draft = { kind: command === 'delete' ? 'delete' : kind, expectedVersion: version, name: value('name'), parentIds: values('parent'), grants: values('grant').map((grant) => { const [permission = '', ...conditions] = grant.split('|'); return { permission, conditions } }), search: value('search'), page }
  const fetchRead = (readPath: string) => fetchAuthed({ session, origin: undefined, requestId }, { path: readPath, method: 'GET' })
  const [contextResponse, shellResponse] = await Promise.all([fetchRead(path), fetchRead(`/_internal/ui/v1/shell-context?workspaceId=${workspaceId}`)])
  if (shellResponse.ok) {
    const shell = (await shellResponse.json()) as ShellContext
    locale = shell.user.locale === 'es' ? 'es' : 'en'
  }
  const t = text[locale]
  if (contextResponse.status === 401) return fail(t.signedOut, 401)
  if (contextResponse.status === 403) return fail(t.denied, 403)
  if (contextResponse.status === 404) return fail(t.missing, 404)
  if (!contextResponse.ok) return fail(t.failed, 502)
  const context = (await contextResponse.json()) as RoleDetailContext
  const render = (body: string, status = 200) => document(locale, t.title, `${body}<p><a href="${escape(base)}">${escape(t.back)}</a></p>`, status)
  if (command === 'edit' || command === 'review') return render(editor(context, draft, csrf, action, locale))
  if (command === 'apply' && (value('confirm') !== 'yes' || !value('previewToken'))) return render(`<p role="alert">${escape(t.confirmRequired)}</p>${editor(context, draft, csrf, action, locale)}`, 400)
  const body: Draft = command === 'apply' ? { ...draft, previewToken: value('previewToken'), confirm: true } : draft
  const response = await fetchAuthed({ session, origin: request.headers.get('origin') ?? undefined, requestId }, { path: `${path}/${command === 'apply' ? 'apply' : 'preview'}`, method: 'POST', csrf, body: JSON.stringify(body) })
  if (response.status === 401) return fail(t.signedOut, 401)
  if (!response.ok) {
    const problem = await readProblem(response)
    if (problem?.code === 'role-change-stale') {
      const fresh = await fetchRead(path)
      if (!fresh.ok) return fail(fresh.status === 401 ? t.signedOut : fresh.status === 403 ? t.denied : fresh.status === 404 ? t.missing : t.failed, fresh.status)
      const current = (await fresh.json()) as RoleDetailContext
      const role = current.role
      const facts = role ? `<section><h2>${escape(t.current)}</h2><p>${escape(t.name)}: ${escape(role.name)}</p><p>${escape(t.version)}: ${role.version}</p><p>${escape(t.parents)}: ${escape(role.parentIds.map((id) => current.roles.find((option) => option.id === id)?.name ?? id).join(', ') || t.noValues)}</p><p>${escape(t.grants)}: ${escape(role.grants.map(grantValue).join(', ') || t.noValues)}</p></section>` : ''
      const review = role || draft.kind === 'create' ? `<form method="post" action="${escape(action)}">${draftFields({ ...draft, expectedVersion: role?.version ?? 0 }, csrf)}<button name="action" value="review">${escape(t.review)}</button></form>` : ''
      return render(`<p role="alert">${escape(t.stale)}</p>${facts}${review}`, 409)
    }
    const message = response.status === 403 ? t.denied : response.status === 404 ? t.missing : problem?.code === 'role-change-confirm-required' ? t.confirmRequired : problem?.code === 'role-change-invalid' ? t.invalid : t.failed
    return render(`<p role="alert">${escape(message)}</p>${editor(context, draft, csrf, action, locale)}`, response.status)
  }
  if (command === 'apply') {
    const result = (await response.json()) as RoleDetailApplyResult
    if (!result.saved) return render(`<p role="alert">${escape(t.failed)}</p>${editor(context, draft, csrf, action, locale)}`, 502)
    return new Response(null, { status: 303, headers: { Location: base, 'Cache-Control': 'private, no-store' } })
  }
  return render(impactHTML((await response.json()) as RoleDetailImpact, draft, csrf, action, locale))
}
