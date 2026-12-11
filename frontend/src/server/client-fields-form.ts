import { getCookies } from '@tanstack/react-start/server'
import { publicOrigin, csrfCookieName, sessionCookieName } from './private-ui'
import { archiveClientField, createClientField, createClientFieldBatch, createClientFieldOption, deleteClientField, deleteClientFieldOption, restoreClientField } from './client-fields'

const escape = (value: string) => value.replace(/[&<>"']/g, (char) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[char] ?? char)

export async function handleClientFieldsForm(request: Request, workspace: string): Promise<Response> {
  const headers = { 'Cache-Control': 'private, no-store', 'Content-Type': 'text/html; charset=utf-8', 'Content-Security-Policy': "default-src 'none'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'", 'X-Content-Type-Options': 'nosniff', 'Referrer-Policy': 'same-origin' }
  const workspaceId = Number(workspace)
  const page = `/workspaces/${encodeURIComponent(workspace)}/settings/client-fields`
  const cookies = getCookies()
  if (!Number.isSafeInteger(workspaceId) || workspaceId < 1) return new Response('Invalid workspace', { status: 400, headers })
  if (!cookies[sessionCookieName]) return new Response(null, { status: 303, headers: { ...headers, Location: `/login?return_to=${encodeURIComponent(page)}` } })
  if (!publicOrigin || request.headers.get('origin') !== publicOrigin) return new Response('Forbidden', { status: 403, headers })
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid form', { status: 400, headers }) }
  const value = (key: string) => { const item = form.get(key); return typeof item === 'string' ? item : '' }
  const csrf = value('csrf'), action = value('action'), fieldId = value('fieldId'), optionId = value('optionId'), label = value('label'), type = value('type')
  if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Forbidden', { status: 403, headers })
  if (!['create', 'batch', 'option', 'archive', 'restore', 'delete', 'delete-option'].includes(action) || (!['create', 'batch'].includes(action) && !fieldId) || (action === 'delete-option' && !optionId) || (['delete', 'delete-option'].includes(action) && value('confirm') !== 'yes')) return new Response('Invalid action', { status: 400, headers })
  // Batch options ride as repeated options[] (options accepted too); blank
  // rows are dropped, and non-choice types never send options (Go refuses).
  const rawOptions = [...form.getAll('options[]'), ...form.getAll('options')].filter((item): item is string => typeof item === 'string')
  const options = type === 'single_choice' ? rawOptions.filter((option) => option.trim() !== '') : []
  let outcome
  try {
    if (action === 'batch') outcome = await createClientFieldBatch({ data: { workspaceId, label, type, options, csrf } })
    else if (action === 'create') outcome = await createClientField({ data: { workspaceId, label, type, csrf } })
    else if (action === 'option') outcome = await createClientFieldOption({ data: { workspaceId, fieldId, label, csrf } })
    else if (action === 'archive') outcome = await archiveClientField({ data: { workspaceId, fieldId, csrf } })
    else if (action === 'restore') outcome = await restoreClientField({ data: { workspaceId, fieldId, csrf } })
    else if (action === 'delete') outcome = await deleteClientField({ data: { workspaceId, fieldId, csrf } })
    else outcome = await deleteClientFieldOption({ data: { workspaceId, fieldId, optionId, csrf } })
  } catch { /* Preserve the submitted draft below. */ }
  if (outcome?.result && (outcome.status === 200 || outcome.status === 201)) return new Response(null, { status: 303, headers: { ...headers, Location: page } })
  if (outcome?.status === 401) return new Response(null, { status: 303, headers: { ...headers, Location: `/login?return_to=${encodeURIComponent(page)}` } })
  const messages: Record<string, string> = { 'field-invalid': 'Enter a valid field label and type.', 'option-invalid': 'Enter a valid option label.', 'field-limit': 'The custom field limit has been reached.', 'option-limit': 'The option limit has been reached.', 'field-not-archived': 'Archive the field before deleting it.', 'field-archived': 'This field is archived.' }
  const message = messages[outcome?.problem?.code ?? ''] ?? 'The request could not be completed. Review the current information before retrying.'
  const types: Record<string, string> = { text: 'Text', number: 'Number', date: 'Date', yes_no: 'Yes/no', single_choice: 'Single choice' }
  const batchOptions = (rawOptions.length > 0 ? rawOptions : ['']).map((option) => `<label>Option <input name="options[]" maxlength="100" value="${escape(option)}"></label>`).join('')
  const fields = ['create', 'batch', 'option'].includes(action) ? `<label>Label <input name="label" maxlength="100" required value="${escape(label)}"></label>${action !== 'option' ? `<label>Type <select name="type">${Object.entries(types).map(([key, name]) => `<option value="${key}"${key === type ? ' selected' : ''}>${name}</option>`).join('')}</select></label>${action === 'batch' ? batchOptions : ''}` : ''}` : '<p>Confirm this action.</p>'
  const retry = outcome?.status === 403 ? '' : `<form method="post" action="${escape(page)}"><input type="hidden" name="csrf" value="${escape(csrf)}"><input type="hidden" name="fieldId" value="${escape(fieldId)}"><input type="hidden" name="optionId" value="${escape(optionId)}"><input type="hidden" name="confirm" value="yes">${fields}<button name="action" value="${escape(action)}">Retry</button></form>`
  return new Response(`<!doctype html><html><head><meta charset="utf-8"><title>Custom field error</title></head><body><main><h1>Custom field error</h1><p role="alert">${escape(message)}</p>${retry}<p><a href="${escape(page)}">Back to custom fields</a></p></main></body></html>`, { status: outcome?.status ?? 503, headers })
}
