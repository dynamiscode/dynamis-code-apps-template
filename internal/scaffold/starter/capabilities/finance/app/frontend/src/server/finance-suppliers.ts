import { createServerFn } from '@tanstack/react-start'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { fetchAuthed, loadAuthedGet, publicOrigin } from './private-ui'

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

export type SupplierSaveInput = {
  workspaceId: number
  supplierId?: string
  csrf: string
  locale: 'en' | 'es'
  returnArchived: boolean
  action: 'save' | 'link'
  revision: number
  name?: string
  email?: string
  phone?: string
  notes?: string
  archived?: boolean
  clientId?: string
}

export type SupplierSaveResult =
  | { status: 'saved'; id: string | null; archived: boolean }
  | { status: 'error' | 'unknown'; statusCode: number; message: string; allowRetry: boolean }
  | { status: 'signed-out' }
  | { status: 'denied'; message: string }

export const saveSupplier = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: SupplierSaveInput) => input)
  .handler(async ({ data, context }): Promise<SupplierSaveResult> => {
    const t = (en: string, spanish: string) => data.locale === 'es' ? spanish : en
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1) return { status: 'denied', message: 'Request denied.' }
    if (!context.session) return { status: 'signed-out' }
    if (!context.csrfCookie || data.csrf !== context.csrfCookie || !context.origin || !publicOrigin || context.origin !== publicOrigin) {
      return { status: 'denied', message: 'Request denied.' }
    }
    const link = Boolean(data.supplierId && data.action === 'link')
    const body = link
      ? { revision: Number(data.revision), clientId: data.clientId ?? '' }
      : { name: data.name ?? '', email: data.email ?? '', phone: data.phone ?? '', notes: data.notes ?? '', archived: data.archived === true, revision: Number(data.revision) }
    const retry = (statusCode: number, message: string, unknown = false): SupplierSaveResult => ({
      status: unknown ? 'unknown' : 'error', statusCode, message,
      allowRetry: !(statusCode === 409 || (statusCode >= 500 && !data.supplierId)),
    })
    try {
      const path = data.supplierId ? `${base(data.workspaceId)}/${encodeURIComponent(data.supplierId)}${link ? '/clients' : ''}` : base(data.workspaceId)
      const response = await fetchAuthed(context, { path, method: 'POST', csrf: data.csrf, body: JSON.stringify(body) })
      if (!response.ok) {
        if (response.status === 401) clearSessionCookies()
        return retry(
          response.status,
          response.status === 409
            ? t('This supplier changed. Return to review current values before retrying.', 'El proveedor cambió. Vuelve para revisar los valores actuales antes de reintentar.')
            : response.status === 401
              ? t('Your session ended. Sign in again before retrying.', 'Tu sesión terminó. Inicia sesión antes de reintentar.')
              : response.status === 403
                ? t('You do not have permission to save this supplier or link this client.', 'No tienes permiso para guardar este proveedor o vincular este cliente.')
                : response.status >= 500 && !data.supplierId
                  ? t('The result is unknown. Check the supplier list before submitting again.', 'Se desconoce el resultado. Revisa la lista de proveedores antes de volver a enviar.')
                  : t('Check the details and try again.', 'Revisa los datos e inténtalo de nuevo.'),
          response.status >= 500,
        )
      }
      let result: { id?: string }
      try { result = await response.json() } catch { return retry(502, t('The result is unknown. Check the supplier list before submitting again.', 'Se desconoce el resultado. Revisa la lista de proveedores antes de volver a enviar.'), true) }
      return { status: 'saved', id: data.supplierId ?? result.id ?? null, archived: data.returnArchived }
    } catch {
      return retry(502, t('The result is unknown. Check the supplier list before submitting again.', 'Se desconoce el resultado. Revisa la lista de proveedores antes de volver a enviar.'), true)
    }
  })
