import { createFileRoute } from '@tanstack/react-router'
import { getCookies } from '@tanstack/react-start/server'
import { privateUIFetch, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from '../../../../server/private-ui'

const escapeHTML = (value: string) => value.replace(/[&<>"']/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[character] ?? character)

export const Route = createFileRoute('/workspaces/$workspaceId/files/actions')({
  server: { handlers: { POST: async ({ request, params }) => {
    const workspaceId = Number(params.workspaceId)
    const page = `/workspaces/${encodeURIComponent(params.workspaceId)}/files`
    const cookies = getCookies()
    if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return new Response('Invalid workspace', { status: 400 })
    if (!cookies[sessionCookieName]) return new Response(null, { status: 303, headers: { Location: `/login?return_to=${encodeURIComponent(page)}`, 'Cache-Control': 'private, no-store' } })
    if (!publicOrigin || request.headers.get('origin') !== publicOrigin || !cookies[csrfCookieName]) return new Response('Request not permitted', { status: 403, headers: { 'Cache-Control': 'private, no-store' } })
    const contentType = request.headers.get('content-type') ?? ''
    let response: Response | undefined
    if (contentType.toLowerCase().startsWith('multipart/form-data;')) {
      if (!request.body) return new Response('Invalid upload', { status: 400 })
      response = await privateUIFetch({
        path: `/_internal/ui/v1/workspaces/${workspaceId}/files`, method: 'POST',
        session: cookies[sessionCookieName], csrf: cookies[csrfCookieName], origin: request.headers.get('origin') ?? undefined,
        requestId: request.headers.get('x-request-id') ?? undefined, rawBody: true, nativeMultipart: contentType, body: request.body,
      }).catch(() => undefined)
    } else {
      const form = await request.formData()
      const csrf = String(form.get('csrf') ?? '')
      const action = String(form.get('action') ?? '')
      const fileId = String(form.get('fileId') ?? '')
      if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Invalid CSRF token', { status: 403, headers: { 'Cache-Control': 'private, no-store' } })
      if ((action !== 'cancel' && action !== 'acknowledge') || !/^[a-zA-Z0-9]+$/.test(fileId)) return new Response('Invalid action', { status: 400 })
      response = await privateUIFetch({
        path: `/_internal/ui/v1/workspaces/${workspaceId}/files/${encodeURIComponent(fileId)}/operation/${action}`, method: 'POST',
        session: cookies[sessionCookieName], csrf, origin: request.headers.get('origin') ?? undefined,
        requestId: request.headers.get('x-request-id') ?? undefined, body: JSON.stringify({}),
      }).catch(() => undefined)
    }
    if (response?.ok) return new Response(null, { status: 303, headers: { Location: page, 'Cache-Control': 'private, no-store' } })
    const problem = response ? await readProblem(response) : undefined
    const shellResponse = await privateUIFetch({
      path: '/_internal/ui/v1/shell-context', method: 'GET', session: cookies[sessionCookieName],
      requestId: request.headers.get('x-request-id') ?? undefined,
    }).catch(() => undefined)
    const shell = shellResponse?.ok ? await shellResponse.json() : null
    const spanish = shell?.user?.locale === 'es'
    const spanishMessages: Record<string, string> = {
      'file-choose': 'Elige un archivo compatible para cargar.',
      'file-invalid': 'El archivo seleccionado no es válido.',
      'file-oversize': 'El archivo supera el límite de tamaño por archivo.',
      'file-workspace-limit': 'Se alcanzó el límite de almacenamiento de archivos. Consulta al propietario o gestor del espacio. La limpieza puede retrasar la liberación de espacio.',
      'file-accounting': 'La contabilidad de almacenamiento no está disponible. Pide al operador que compruebe la seguridad del almacenamiento.',
      'file-pending': 'No podemos confirmar este reintento. Revisa la carga anterior y confírmala antes de iniciar otra.',
    }
    const unknown = spanish ? 'Se desconoce el resultado de la carga. Revisa tus archivos antes de volver a intentarlo; los datos temporales pueden seguir contando.' : 'The upload outcome is unknown. Check your files before retrying; temporary data may remain charged.'
    const message = spanish ? spanishMessages[problem?.code ?? ''] ?? unknown : problem?.detail ?? unknown
    const title = spanish ? 'Error de carga' : 'Upload error'
    const instruction = spanish ? 'Vuelve para revisar la carga anterior. Selecciona el archivo de nuevo si lo intentas otra vez.' : 'Return to check the previous upload. Select the file again if you retry.'
    const back = spanish ? 'Volver a archivos' : 'Return to files'
    return new Response(`<!doctype html><html lang="${spanish ? 'es' : 'en'}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${title}</title></head><body><main><h1>${title}</h1><p role="alert">${escapeHTML(message)}</p><p>${instruction}</p><p><a href="${escapeHTML(page)}">${back}</a></p></main></body></html>`, {
      status: response?.status ?? 503, headers: { 'Content-Type': 'text/html; charset=utf-8', 'Cache-Control': 'private, no-store' },
    })
  } } },
})
