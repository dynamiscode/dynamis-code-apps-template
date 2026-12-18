import { createServerFn, createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { csrfCookieName, fetchAuthed, loadAuthedGet, sessionCookieName } from './private-ui'
import { SECURITY_HEADERS, checkOrigin, escapeHTML, hiddenField, parseWorkspaceParam, requireSessionRedirect, retryPage } from './native-form'

export type Supplier = { id: string; name: string; email: string; phone: string; notes: string; archived: boolean; revision: number }
export type SupplierList = { suppliers: Supplier[]; canRead: boolean; canCreate: boolean; locale: string }
export type SupplierDetail = { supplier: Supplier; links: { clientId: string; name: string }[]; canUpdate: boolean; canLink: boolean; locale: string }
const base = (workspace: number) => `/_internal/ui/v1/workspaces/${workspace}/finance/suppliers`

export const loadSupplierList = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; archived: boolean }) => input)
  .handler(async ({ data, context }) => {
    const result = await loadAuthedGet<SupplierList>(context, { path: `${base(data.workspaceId)}${data.archived ? '?archived=1' : ''}`, deniedStatuses: [403], errorMessage: 'Unable to load suppliers' }, { onUnauthorized: () => clearSessionCookies() })
    return result.status === 'ok' ? { status: 'ok' as const, data: result.data, csrf: context.csrfCookie } : result
  })

export const loadSupplierDetail = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; supplierId: string }) => input)
  .handler(async ({ data, context }) => {
    const result = await loadAuthedGet<SupplierDetail>(context, { path: `${base(data.workspaceId)}/${encodeURIComponent(data.supplierId)}`, deniedStatuses: [403, 404], errorMessage: 'Unable to load supplier' }, { onUnauthorized: () => clearSessionCookies() })
    return result.status === 'ok' ? { status: 'ok' as const, data: result.data, csrf: context.csrfCookie } : result
  })

export const handleSupplierForm = createServerOnlyFn(async (request: Request, workspace: string, supplierId?: string): Promise<Response> => {
  const workspaceId = parseWorkspaceParam(workspace, { safe: true })
  const listPath = `/workspaces/${encodeURIComponent(workspace)}/finance/suppliers`
  const returnPath = supplierId ? `${listPath}/${encodeURIComponent(supplierId)}` : `${listPath}/new`
  const headers = { ...SECURITY_HEADERS, 'Cache-Control': 'private, no-store' }
  const cookies = getCookies()
  const session = cookies[sessionCookieName]
  const signedOut = requireSessionRedirect({ session, returnTo: returnPath, headers })
  if (signedOut) return signedOut
  if (workspaceId === null || !checkOrigin(request)) return new Response('Request denied.', { status: 403, headers })
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid request.', { status: 400, headers }) }
  const value = (name: string) => { const entry = form.get(name); return typeof entry === 'string' ? entry : '' }
  const csrf = value('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Request denied.', { status: 403, headers })
  const archived = value('returnArchived') === '1'
  const query = archived ? '?archived=1' : ''
  const es = value('locale') === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const link = supplierId && value('action') === 'link'
  const body = link ? { revision: Number(value('revision')), clientId: value('clientId') } : { name: value('name'), email: value('email'), phone: value('phone'), notes: value('notes'), archived: value('archived') === '1', revision: Number(value('revision')) }
  const retry = (status: number, message: string) => {
    const fields = link
      ? `<label>${t('Client ID', 'ID de cliente')} <input name="clientId" value="${escapeHTML(value('clientId'))}" required></label>${hiddenField('action', 'link')}`
      : `<label>${t('Name', 'Nombre')} <input name="name" value="${escapeHTML(value('name'))}" required maxlength="200"></label><label>${t('Email', 'Correo electrónico')} <input name="email" type="email" value="${escapeHTML(value('email'))}"></label><label>${t('Phone', 'Teléfono')} <input name="phone" value="${escapeHTML(value('phone'))}"></label><label>${t('Notes', 'Notas')} <textarea name="notes">${escapeHTML(value('notes'))}</textarea></label>${hiddenField('archived', value('archived'))}`
    const submit = status === 409 || (status >= 500 && !supplierId) ? '' : `<button type="submit">${t('Try again', 'Reintentar')}</button>`
    const content = `<p id="supplier-error" role="alert">${escapeHTML(message)}</p><form method="post" action="${escapeHTML(returnPath)}">${hiddenField('csrf', csrf)}${hiddenField('locale', value('locale'))}${hiddenField('returnArchived', value('returnArchived'))}${hiddenField('revision', value('revision'))}${fields}${submit}</form>`
    return retryPage({ lang: es ? 'es' : 'en', title: status >= 500 ? t('Supplier result unknown', 'Resultado del proveedor desconocido') : t('Supplier not saved', 'Proveedor no guardado'), content, backLink: { href: escapeHTML(`${supplierId ? returnPath : listPath}${query}`), label: t('Return and review', 'Volver y revisar') }, status, headers })
  }
  try {
    const path = supplierId ? `${base(workspaceId)}/${encodeURIComponent(supplierId)}${link ? '/clients' : ''}` : base(workspaceId)
    const response = await fetchAuthed({ session, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined }, { path, method: 'POST', csrf, body: JSON.stringify(body) })
    if (!response.ok) return retry(response.status, response.status === 409 ? t('This supplier changed. Return to review current values before retrying.', 'El proveedor cambió. Vuelve para revisar los valores actuales antes de reintentar.') : response.status === 401 ? t('Your session ended. Sign in again before retrying.', 'Tu sesión terminó. Inicia sesión antes de reintentar.') : response.status === 403 ? t('You do not have permission to save this supplier or link this client.', 'No tienes permiso para guardar este proveedor o vincular este cliente.') : response.status >= 500 && !supplierId ? t('The result is unknown. Check the supplier list before submitting again.', 'Se desconoce el resultado. Revisa la lista de proveedores antes de volver a enviar.') : t('Check the details and try again.', 'Revisa los datos e inténtalo de nuevo.'))
    const result: { id?: string } = await response.json()
    const destination = supplierId || result.id
    const params = new URLSearchParams({ saved: '1' })
    if (archived) params.set('archived', '1')
    return new Response(null, { status: 303, headers: { ...headers, Location: `${destination ? `${listPath}/${encodeURIComponent(destination)}` : listPath}?${params}` } })
  } catch { return retry(502, t('The result is unknown. Check the supplier list before submitting again.', 'Se desconoce el resultado. Revisa la lista de proveedores antes de volver a enviar.')) }
})
