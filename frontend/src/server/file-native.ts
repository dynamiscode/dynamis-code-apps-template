import { createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { fetchAuthed, privateUIFetch, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

const escapeHTML = (value: string) => value.replace(/[&<>"']/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[character] ?? character)

export const handleFileNativePost = createServerOnlyFn(async (request: Request, workspace: string, fileId: string, kind: 'copy' | 'versions'): Promise<Response> => {
  const headers = { 'Cache-Control': 'private, no-store' }
  const workspaceId = Number(workspace)
  const page = `/workspaces/${encodeURIComponent(workspace)}/files/${encodeURIComponent(fileId)}/${kind}`
  const cookies = getCookies()
  if (!Number.isSafeInteger(workspaceId) || workspaceId < 1 || !/^[a-zA-Z0-9]+$/.test(fileId)) return new Response('Invalid file', { status: 400, headers })
  if (!cookies[sessionCookieName]) return new Response(null, { status: 303, headers: { ...headers, Location: `/login?return_to=${encodeURIComponent(page)}` } })
  if (!publicOrigin || request.headers.get('origin') !== publicOrigin || !cookies[csrfCookieName]) return new Response('Request not permitted', { status: 403, headers })

  const contentType = request.headers.get('content-type') ?? ''
  let operationId = ''
  let csrf = ''
  let path = `/_internal/ui/v1/workspaces/${workspaceId}/files/${encodeURIComponent(fileId)}/${kind}`
  let body: BodyInit
  let multipart = false
  if (kind === 'versions' && contentType.toLowerCase().startsWith('multipart/form-data;')) {
    if (!request.body) return new Response('Invalid upload', { status: 400, headers })
    body = request.body
    multipart = true
    csrf = cookies[csrfCookieName]
  } else {
    const form = await request.formData()
    csrf = String(form.get('csrf') ?? '')
    if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Invalid CSRF token', { status: 403, headers })
    if (kind === 'copy') {
      operationId = String(form.get('operationId') ?? '')
      if (!operationId || operationId.length > 128) return new Response('Invalid operation', { status: 400, headers })
      body = JSON.stringify({ operationId })
    } else {
      const action = String(form.get('action') ?? '')
      const recoveryId = String(form.get('recoveryId') ?? '')
      if ((action !== 'cancel' && action !== 'acknowledge') || !/^[a-zA-Z0-9]+$/.test(recoveryId)) return new Response('Invalid action', { status: 400, headers })
      path = `/_internal/ui/v1/workspaces/${workspaceId}/files/${encodeURIComponent(recoveryId)}/operation/${action}`
      body = JSON.stringify({})
    }
  }
  // Direct privateUIFetch (not fetchAuthed): raw multipart body (rawBody/nativeMultipart) has no fetchAuthed path.
  const response = await privateUIFetch({ path, method: 'POST', session: cookies[sessionCookieName], csrf, origin: request.headers.get('origin') ?? undefined, requestId: request.headers.get('x-request-id') ?? undefined, body, rawBody: multipart, nativeMultipart: multipart ? contentType : undefined }).catch(() => undefined)
  if (response?.status === 401) {
    clearSessionCookies()
    return new Response(null, { status: 303, headers: { ...headers, Location: `/login?return_to=${encodeURIComponent(page)}` } })
  }
  if (kind === 'versions' && response?.ok) return new Response(null, { status: 303, headers: { ...headers, Location: page } })

  const shellResponse = await fetchAuthed({ session: cookies[sessionCookieName], origin: undefined, requestId: request.headers.get('x-request-id') ?? undefined }, { path: '/_internal/ui/v1/shell-context', method: 'GET' }).catch(() => undefined)
  const shell = shellResponse?.ok ? await shellResponse.json() : null
  const es = shell?.user?.locale === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const problem = response && !response.ok ? await readProblem(response) : undefined
  const result = kind === 'copy' && response?.ok ? await response.json() : null
  const ready = result?.status === 'ready'
  const denied = response?.status === 403 || response?.status === 404
  const terminal = denied || ['workspace-limit', 'copy-failed', 'operation-conflict', 'invalid-operation', 'file-not-found'].includes(problem?.code ?? '')
  const messages: Record<string, string> = {
    'workspace-limit': t('The file storage limit was reached. Cleanup may delay releasing space.', 'Se alcanzó el límite de almacenamiento. La limpieza puede retrasar la liberación de espacio.'),
    'copy-failed': t('The copy did not complete. Temporary data may remain charged until cleanup finishes.', 'La copia no se completó. Los datos temporales pueden seguir contando hasta que termine la limpieza.'),
    'operation-conflict': t('This operation belongs to a different copy request. Start a new copy.', 'Esta operación pertenece a otra solicitud. Inicia una copia nueva.'),
    'file-choose': t('Choose a supported file to upload.', 'Elige un archivo compatible para cargar.'),
    'file-invalid': t('The selected file is invalid.', 'El archivo seleccionado no es válido.'),
    'file-oversize': t('The file exceeds the per-file size limit.', 'El archivo supera el límite de tamaño por archivo.'),
    'file-workspace-limit': t('The file storage limit was reached.', 'Se alcanzó el límite de almacenamiento de archivos.'),
    'file-accounting': t('Storage accounting is unavailable.', 'La contabilidad de almacenamiento no está disponible.'),
    'file-pending': t('Check and acknowledge the previous upload before starting another.', 'Revisa y confirma la carga anterior antes de iniciar otra.'),
  }
  const message = ready ? t('File copied successfully.', 'Archivo copiado correctamente.') : denied ? t('The file is unavailable or you do not have permission.', 'El archivo no está disponible o no tienes permiso.') : messages[problem?.code ?? ''] ?? (kind === 'copy' ? t('The copy outcome is unknown. Check this operation before starting another copy.', 'Se desconoce el resultado de la copia. Comprueba esta operación antes de iniciar otra copia.') : t('The upload outcome is unknown. Check the previous upload before retrying; temporary data may remain charged.', 'Se desconoce el resultado de la carga. Revisa la carga anterior antes de reintentar; los datos temporales pueden seguir contando.'))
  const retry = kind === 'copy' && !ready && !terminal ? `<form method="post" action="${escapeHTML(page)}"><input type="hidden" name="csrf" value="${escapeHTML(csrf)}"><input type="hidden" name="operationId" value="${escapeHTML(operationId)}"><button type="submit">${t('Check copy', 'Comprobar copia')}</button></form>` : ''
  const back = kind === 'copy' && ready ? `/workspaces/${encodeURIComponent(workspace)}/files` : page
  const title = kind === 'copy' ? t('Copy file', 'Copiar archivo') : t('Upload error', 'Error de carga')
  return new Response(`<!doctype html><html lang="${es ? 'es' : 'en'}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${title}</title></head><body><main><h1>${title}</h1><p role="${ready ? 'status' : 'alert'}">${escapeHTML(message)}</p>${ready && typeof result.name === 'string' ? `<p>${escapeHTML(result.name)}</p>` : ''}${retry}<p><a href="${escapeHTML(back)}">${kind === 'copy' && terminal && !denied ? t('Start a new copy', 'Iniciar una copia nueva') : t('Return', 'Volver')}</a></p></main></body></html>`, { status: response?.ok ? 200 : response?.status ?? 503, headers: { ...headers, 'Content-Type': 'text/html; charset=utf-8' } })
})
