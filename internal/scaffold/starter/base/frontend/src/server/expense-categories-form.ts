import { getCookies } from '@tanstack/react-start/server'
import { publicOrigin, csrfCookieName, sessionCookieName } from './private-ui'
import { archiveExpenseCategory, createExpenseCategory, renameExpenseCategory } from './expense-categories'
import { loadShellContext } from './shell'

const escape = (value: string) => value.replace(/[&<>"']/g, (char) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[char] ?? char)

export async function handleExpenseCategoryForm(request: Request, workspace: string): Promise<Response> {
  const headers = { 'Cache-Control': 'private, no-store', 'Content-Type': 'text/html; charset=utf-8', 'Content-Security-Policy': "default-src 'none'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'", 'X-Content-Type-Options': 'nosniff' }
  const workspaceId = Number(workspace)
  const page = `/workspaces/${encodeURIComponent(workspace)}/settings/transactions/categories`
  const cookies = getCookies()
  if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return new Response('Invalid workspace', { status: 400, headers })
  if (!cookies[sessionCookieName]) return new Response(null, { status: 303, headers: { ...headers, Location: `/login?return_to=${encodeURIComponent(page)}` } })
  if (!publicOrigin || request.headers.get('origin') !== publicOrigin) return new Response('Forbidden', { status: 403, headers })
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid form', { status: 400, headers }) }
  const value = (key: string) => { const item = form.get(key); return typeof item === 'string' ? item : '' }
  const csrf = value('csrf'), action = value('action'), id = value('id'), name = value('name')
  if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Forbidden', { status: 403, headers })
  if (!['create', 'rename', 'archive'].includes(action) || (action !== 'create' && !id)) return new Response('Invalid action', { status: 400, headers })
  let outcome
  try {
    outcome = action === 'create' ? await createExpenseCategory({ data: { workspaceId, name, csrf } }) : action === 'rename' ? await renameExpenseCategory({ data: { workspaceId, categoryId: id, name, csrf } }) : await archiveExpenseCategory({ data: { workspaceId, categoryId: id, csrf } })
  } catch { /* Preserve the submitted draft below. */ }
  if (outcome?.result && (outcome.status === 200 || outcome.status === 201)) return new Response(null, { status: 303, headers: { ...headers, Location: page } })
  if (outcome?.status === 401) return new Response(null, { status: 303, headers: { ...headers, Location: `/login?return_to=${encodeURIComponent(page)}` } })
  const locale = (await loadShellContext({ data: { workspaceId } }).catch(() => null))?.shell?.user.locale === 'es' ? 'es' : 'en'
  const t = locale === 'es'
    ? { title: 'Error de categoría', duplicate: 'Ya existe una categoría con este nombre.', invalid: 'Introduce un nombre de categoría válido.', failure: 'No se pudo completar la solicitud. Revisa la información actual antes de volver a intentarlo.', confirm: 'Confirma que quieres archivar esta categoría.', name: 'Nombre', retry: 'Volver a intentar', back: 'Volver a categorías' }
    : { title: 'Category error', duplicate: 'A category with this name already exists.', invalid: 'Enter a valid category name.', failure: 'The request could not be completed. Review the current information before retrying.', confirm: 'Confirm that you want to archive this category.', name: 'Name', retry: 'Retry', back: 'Back to categories' }
  const message = outcome?.problem?.code === 'category-duplicate' ? t.duplicate : outcome?.problem?.code === 'category-invalid' ? t.invalid : t.failure
  const fields = action === 'archive' ? `<p>${t.confirm}</p>` : `<label>${t.name} <input name="name" maxlength="64" required value="${escape(name)}"></label>`
  const retry = outcome?.status === 403 ? '' : `<form method="post" action="${escape(page)}"><input type="hidden" name="csrf" value="${escape(csrf)}"><input type="hidden" name="id" value="${escape(id)}">${fields}<button name="action" value="${escape(action)}">${t.retry}</button></form>`
  return new Response(`<!doctype html><html lang="${locale}"><head><meta charset="utf-8"><title>${t.title}</title></head><body><main><h1>${t.title}</h1><p role="alert">${escape(message)}</p>${retry}<p><a href="${escape(page)}">${t.back}</a></p></main></body></html>`, { status: outcome?.status ?? 503, headers })
}
