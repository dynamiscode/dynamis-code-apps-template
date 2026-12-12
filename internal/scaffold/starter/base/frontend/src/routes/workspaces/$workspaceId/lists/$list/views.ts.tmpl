import { createFileRoute } from '@tanstack/react-router'
import { getCookies } from '@tanstack/react-start/server'
import { privateUIFetch, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from '../../../../../server/private-ui'

const destinations: Record<string, string> = {
  clients: 'clients', files: 'files', members: 'settings/members', transactions: 'transactions',
}

function escapeHTML(value: string): string {
  return value.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;').replaceAll("'", '&#39;')
}

export const Route = createFileRoute('/workspaces/$workspaceId/lists/$list/views')({
  server: {
    handlers: {
      POST: async ({ request, params }) => {
        const workspaceId = Number(params.workspaceId)
        const segment = destinations[params.list]
        if (!Number.isSafeInteger(workspaceId) || workspaceId <= 0 || !segment) return new Response('Invalid list', { status: 400 })
        const page = `/workspaces/${workspaceId}/${segment}`
        const session = getCookies()[sessionCookieName]
        if (!session) return Response.redirect(new URL(`/login?return_to=${encodeURIComponent(page)}`, request.url), 303)
        if (!publicOrigin || request.headers.get('origin') !== publicOrigin) return new Response('Origin not allowed', { status: 403 })
        const form = await request.formData()
        const text = (key: string) => String(form.get(key) ?? '')
        const action = text('action')
        const id = text('viewId')
        const csrf = text('csrf')
        const spanish = text('locale') === 'es'
        const back = `${page}?${text('returnQuery') || 'all=1'}`
        const labels = spanish
          ? { title: 'No se pudo guardar la vista', retry: 'Intentar de nuevo', back: 'Volver a la lista', name: 'Nombre', confirm: '¿Eliminar esta vista guardada?', warning: 'Esta acción no se puede deshacer.', remove: 'Eliminar vista', cancel: 'Cancelar', error: 'Inténtalo de nuevo.' }
          : { title: 'Unable to save the view', retry: 'Try again', back: 'Back to list', name: 'Name', confirm: 'Delete this saved view?', warning: 'This cannot be undone.', remove: 'Delete view', cancel: 'Cancel', error: 'Please try again.' }
        if (!csrf || csrf !== getCookies()[csrfCookieName]) return new Response('Invalid CSRF token', { status: 403 })
        if (action === 'confirm-delete') {
          if (!/^[1-9][0-9]*$/.test(id)) return new Response('Invalid view', { status: 400 })
          const fields = [...form.entries()].filter(([key]) => key !== 'action').map(([key, value]) =>
            `<input type="hidden" name="${escapeHTML(key)}" value="${escapeHTML(String(value))}">`,
          ).join('')
          return new Response(`<!doctype html><html lang="${spanish ? 'es' : 'en'}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${labels.confirm}</title></head><body><main><h1>${labels.confirm}</h1><p>${escapeHTML(text('viewName'))}</p><p>${labels.warning}</p><form method="post">${fields}<input type="hidden" name="action" value="delete"><button type="submit">${labels.remove}</button></form><a href="${escapeHTML(back)}">${labels.cancel}</a></main></body></html>`, {
            headers: { 'Content-Type': 'text/html; charset=utf-8', 'Cache-Control': 'private, no-store' },
          })
        }
        const base = `/_internal/ui/v1/workspaces/${workspaceId}/lists/${params.list}/views`
        let path = base
        let body: unknown = {}
        switch (action) {
          case 'create': body = { name: text('name'), shared: form.has('shared'), query: text('query') }; break
          case 'columns': {
            const columns = form.getAll('column').map(String)
            const selected = new Set(form.getAll('visible').map(String))
            const visible = Object.fromEntries(columns.map((key) => [key, selected.has(key)]))
            const order = [...columns]
            const move = text('move')
            if (move) {
              const [direction, key] = move.split(':', 2)
              const from = order.indexOf(key)
              const to = from + (direction === 'up' ? -1 : 1)
              if (from >= 0 && to >= 0 && to < order.length && (direction === 'up' || direction === 'down')) {
                ;[order[from], order[to]] = [order[to], order[from]]
              }
            }
            path += '/columns'
            body = { visible, order }
            break
          }
          case 'clear-default': path += '/clear/default'; break
          case 'update': case 'rename': case 'delete': case 'default': case 'apply':
            if (!/^[1-9][0-9]*$/.test(id)) return new Response('Invalid view', { status: 400 })
            path += `/${id}/${action}`
            if (action === 'update') body = { query: text('query') }
            if (action === 'rename') body = { name: text('name') }
            if (action === 'apply') body = { q: text('q') }
            break
          default: return new Response('Invalid action', { status: 400 })
        }
        const response = await privateUIFetch({
          path, method: 'POST', session, csrf, origin: request.headers.get('origin') ?? undefined,
          requestId: request.headers.get('x-request-id') ?? undefined, body: JSON.stringify(body),
        })
        if (!response.ok) {
          const problem = await readProblem(response)
          const fields = [...form.entries()].filter(([key]) => key !== 'name').map(([key, value]) =>
            `<input type="hidden" name="${escapeHTML(key)}" value="${escapeHTML(String(value))}">`,
          ).join('')
          const name = action === 'create' || action === 'rename'
            ? `<label>${labels.name} <input name="name" value="${escapeHTML(text('name'))}" required maxlength="60"></label>` : ''
          return new Response(`<!doctype html><html lang="${spanish ? 'es' : 'en'}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${labels.title}</title></head><body><main><h1>${labels.title}</h1><p role="alert">${escapeHTML(spanish ? labels.error : problem?.detail ?? labels.error)}</p><form method="post">${fields}${name}<button type="submit">${labels.retry}</button></form><p><a href="${escapeHTML(back)}">${labels.back}</a></p></main></body></html>`, {
            status: response.status, headers: { 'Content-Type': 'text/html; charset=utf-8', 'Cache-Control': 'private, no-store' },
          })
        }
        const result = await response.json()
        const query = action === 'apply' && typeof result.query === 'string' ? result.query : text('returnQuery')
        return new Response(null, { status: 303, headers: { Location: `${page}?${query || 'all=1'}`, 'Cache-Control': 'private, no-store' } })
      },
    },
  },
})
