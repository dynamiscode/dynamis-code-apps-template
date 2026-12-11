import { createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { fetchAuthed, publicOrigin, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import type { PresetAction, PresetControls, PresetInvitationContext, PresetInvitationReviewResult, PresetInvitationSendResult, ShellContext } from './private-ui-types'

const limits = ['descendants', 'memberships', 'clients', 'retainedBytes'] as const
const categories = ['limits', 'features', 'connections'] as const
const escape = (value: string) => value.replace(/[&<>"']/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[character] ?? character)
const hidden = (name: string, value: string) => `<input type="hidden" name="${escape(name)}" value="${escape(value)}">`

export const handlePresetInvitationForm = createServerOnlyFn(async (request: Request, workspace: string): Promise<Response> => {
  const id = Number(workspace)
  const page = `/workspaces/${encodeURIComponent(workspace)}/settings/managed-workspaces/presets/invitations/new`
  const headers = { 'Cache-Control': 'private, no-store', 'Content-Type': 'text/html; charset=utf-8', 'X-Content-Type-Options': 'nosniff', 'Referrer-Policy': 'same-origin', 'Content-Security-Policy': "default-src 'none'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'" }
  let es = false
  const t = (en: string, spanish: string) => es ? spanish : en
  const render = (body: string, status = 200) => new Response(`<!doctype html><html lang="${es ? 'es' : 'en'}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${t('Send a preset invitation', 'Enviar una invitación con preajuste')}</title></head><body><main><h1>${t('Send a preset invitation', 'Enviar una invitación con preajuste')}</h1>${body}<p><a href="${escape(page)}">${t('Start again', 'Empezar de nuevo')}</a></p></main></body></html>`, { status, headers })
  const fail = (status: number) => render(`<p role="alert">${t('Request not permitted.', 'Solicitud no permitida.')}</p>`, status)
  if (!Number.isSafeInteger(id) || id < 1) return fail(400)
  const cookies = getCookies()
  const session = cookies[sessionCookieName]
  if (!session) return new Response(null, { status: 303, headers: { 'Cache-Control': 'private, no-store', Location: `/login?return_to=${encodeURIComponent(page)}` } })
  if (!publicOrigin || request.headers.get('origin') !== publicOrigin) return fail(403)
  let form: FormData
  try { form = await request.formData() } catch { return fail(400) }
  const value = (key: string) => { const entry = form.get(key); return typeof entry === 'string' ? entry : '' }
  const csrf = value('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return fail(403)
  const command = value('action') || 'review'
  if (!['load', 'detach', 'edit', 'review', 'send'].includes(command)) return fail(400)
  const base = `/_internal/ui/v1/workspaces/${id}/settings/managed-workspaces/preset-invitations`
  const requestId = request.headers.get('x-request-id') ?? undefined
  const authContext = { session, origin: request.headers.get('origin') ?? undefined, requestId }
  const fetchRead = (path: string) => fetchAuthed(authContext, { path, method: 'GET' })
  const [contextResponse, shellResponse] = await Promise.all([fetchRead(base).catch(() => null), fetchRead('/_internal/ui/v1/shell-context').catch(() => null)])
  if (shellResponse?.ok) {
    const shell: ShellContext = await shellResponse.json()
    es = shell.user.locale === 'es'
  }
  if (contextResponse?.status === 401) return new Response(null, { status: 303, headers: { 'Cache-Control': 'private, no-store', Location: `/login?return_to=${encodeURIComponent(page)}` } })
  if (contextResponse?.status === 403 || contextResponse?.status === 404) return fail(contextResponse.status)
  if (!contextResponse?.ok) {
    const draft = [...form.entries()].filter(([name, entry]) => name !== 'csrf' && name !== 'reviewToken' && typeof entry === 'string').map(([name, entry]) => `<p><label>${escape(name)} <input value="${escape(String(entry))}" readonly></label></p>`).join('')
    return render(`<p role="alert">${t('The editor is unavailable. Copy your draft before leaving this page.', 'El editor no está disponible. Copia tu borrador antes de salir de esta página.')}</p>${draft}`, 502)
  }
  const context: PresetInvitationContext = await contextResponse.json()
  const names = ['email', 'selectedPresetId', 'attachedPresetId', 'confirmReplace', 'preset-grants-action', ...categories.flatMap((category) => [`${category}Exercise`, `${category}Delegate`]), ...limits.flatMap((key) => [`preset-${key}`, `preset-${key}-value`]), ...context.features.map((name) => `preset-feature-${name}`), 'preset-connection-action']
  const draft: Record<string, string> = Object.fromEntries(names.map((name) => [name, value(name)]))
  const actionOptions = (name: string, label: string, allowReset = true) => `<label>${escape(label)} <select name="${escape(name)}">${[['', t('Unchanged', 'Sin cambios')], ['set', t('Set', 'Establecer')], ...(allowReset ? [['reset', t('Reset', 'Restablecer')]] : [])].map(([key, text]) => `<option value="${key}"${draft[name] === key ? ' selected' : ''}>${escape(text)}</option>`).join('')}</select></label>`
  const editor = (message = '', fields: Record<string, string> = {}) => {
    const fieldError = (name: string) => fields[name] ? `<p role="alert">${escape(fields[name])}</p>` : ''
    const presets = context.presets.map((preset) => `<option value="${escape(preset.id)}"${draft.selectedPresetId === preset.id ? ' selected' : ''}>${escape(preset.name)}</option>`).join('')
    const grants = categories.map((category) => `<fieldset><legend>${escape(category)}</legend>${['Exercise', 'Delegate'].map((suffix) => { const key = `${category}${suffix}`; return `<label><input type="checkbox" name="${key}" value="yes"${draft[key] === 'yes' ? ' checked' : ''}> ${escape(key)}</label>` }).join(' ')}</fieldset>`).join('')
    const limitFields = limits.map((key) => `<p>${actionOptions(`preset-${key}`, key)} <label>${t('Value', 'Valor')} <input name="preset-${key}-value" inputmode="numeric" value="${escape(draft[`preset-${key}-value`] ?? '')}"></label>${fieldError(key)}</p>`).join('')
    const features = context.features.map((name) => `<p>${actionOptions(`preset-feature-${name}`, name)}</p>`).join('')
    return `${message ? `<p role="alert">${escape(message)}</p>` : ''}<form method="post" action="${escape(page)}">${hidden('csrf', csrf)}${hidden('attachedPresetId', draft.attachedPresetId ?? '')}<p><label>${t('Email', 'Correo electrónico')} <input name="email" type="email" value="${escape(draft.email ?? '')}"></label>${fieldError('email')}</p><p><label>${t('Saved preset', 'Preajuste guardado')} <select name="selectedPresetId"><option value="">${t('Choose a preset', 'Elige un preajuste')}</option>${presets}</select></label> <label><input type="checkbox" name="confirmReplace" value="yes"${draft.confirmReplace === 'yes' ? ' checked' : ''}> ${t('Replace current customization', 'Reemplazar la personalización actual')}</label> <button name="action" value="load" formnovalidate>${t('Load preset', 'Cargar preajuste')}</button>${draft.attachedPresetId ? ` <button name="action" value="detach" formnovalidate>${t('Detach preset', 'Desvincular preajuste')}</button>` : ''}</p><details open><summary>${t('Management grants', 'Permisos de gestión')}</summary>${actionOptions('preset-grants-action', t('Grants', 'Permisos'), false)}${grants}</details><details open><summary>${t('Limits', 'Límites')}</summary>${limitFields}</details><details open><summary>${t('Features', 'Funciones')}</summary>${features}${fieldError('features')}</details><details open><summary>${t('Connection', 'Conexión')}</summary>${actionOptions('preset-connection-action', t('Connection', 'Conexión'))}${fieldError('connection')}</details>${context.modeEnabled ? `<button name="action" value="review">${t('Review', 'Revisar')}</button>` : `<p>${t('Workspace creation is disabled.', 'La creación de espacios está deshabilitada.')}</p>`}</form>`
  }
  if (command === 'load') {
    const preset = context.presets.find((item) => item.id === draft.selectedPresetId)
    if (!preset || draft.confirmReplace !== 'yes') return render(editor(!preset ? t('Choose a preset to load.', 'Elige un preajuste para cargarlo.') : t('Confirm replacing the current customization first.', 'Primero confirma que reemplazarás la personalización actual.')), 400)
    const controls = preset.controls
    draft.attachedPresetId = preset.id
    draft['preset-grants-action'] = controls.grants ? 'set' : ''
    for (const category of categories) for (const suffix of ['Exercise', 'Delegate'] as const) draft[`${category}${suffix}`] = controls.grants?.[category][suffix === 'Exercise' ? 'exercise' : 'delegate'] ? 'yes' : ''
    for (const key of limits) { draft[`preset-${key}`] = controls[key]?.action ?? ''; draft[`preset-${key}-value`] = String(controls[key]?.value ?? '') }
    for (const name of context.features) draft[`preset-feature-${name}`] = controls.features?.[name] ?? ''
    draft['preset-connection-action'] = controls.connection ?? ''
    return render(editor())
  }
  if (command === 'detach') { draft.attachedPresetId = ''; draft.selectedPresetId = ''; return render(editor()) }
  if (command === 'edit') return render(editor())
  if (!context.modeEnabled) return render(editor(t('Workspace creation is disabled.', 'La creación de espacios está deshabilitada.')), 403)
  const choice = (name: string): PresetAction | '' | null => draft[name] === '' ? '' : draft[name] === 'set' || draft[name] === 'reset' ? draft[name] : null
  const grantAction = choice('preset-grants-action')
  const connection = choice('preset-connection-action')
  if (grantAction === null || grantAction === 'reset' || connection === null || limits.some((key) => choice(`preset-${key}`) === null) || context.features.some((name) => choice(`preset-feature-${name}`) === null)) return render(editor(t('Check the fields and try again.', 'Revisa los campos e inténtalo de nuevo.')), 400)
  const controls: PresetControls = {}
  if (draft.attachedPresetId) controls.preset_id = draft.attachedPresetId
  if (grantAction === 'set') controls.grants = { limits: { exercise: draft.limitsExercise === 'yes', delegate: draft.limitsDelegate === 'yes' }, features: { exercise: draft.featuresExercise === 'yes', delegate: draft.featuresDelegate === 'yes' }, connections: { exercise: draft.connectionsExercise === 'yes', delegate: draft.connectionsDelegate === 'yes' } }
  for (const key of limits) {
    const action = choice(`preset-${key}`)
    if (action === 'reset') controls[key] = { action }
    if (action === 'set') { const raw = draft[`preset-${key}-value`] ?? ''; const number = Number(raw); controls[key] = { action, value: raw.trim() !== '' && Number.isSafeInteger(number) && number >= 0 ? number : -1 } }
  }
  const features: Record<string, PresetAction> = {}
  for (const name of context.features) { const action = choice(`preset-feature-${name}`); if (action) features[name] = action }
  if (Object.keys(features).length) controls.features = features
  if (connection) controls.connection = connection
  const email = draft.email ?? ''
  if (command === 'send' && !value('reviewToken')) return render(editor(t('Review the invitation again before sending.', 'Revisa la invitación de nuevo antes de enviarla.')), 400)
  const unknownOutcome = () => {
    const saved = names.filter((name) => name !== 'confirmReplace' && draft[name]).map((name) => `<p><label>${escape(name)} <input readonly value="${escape(draft[name] ?? '')}"></label></p>`).join('')
    return render(`<p role="alert">${t('The outcome is unknown. Check existing invitations before trying again. Copy your draft before leaving.', 'Se desconoce el resultado. Revisa las invitaciones existentes antes de intentarlo de nuevo. Copia tu borrador antes de salir.')}</p>${saved}`, 502)
  }
  let response: Response
  try {
    response = await fetchAuthed(authContext, { path: `${base}/${command}`, method: 'POST', csrf, body: { email, controls, ...(command === 'send' ? { reviewToken: value('reviewToken') } : {}) } })
  } catch {
    if (command === 'send') return unknownOutcome()
    return render(editor(t('The review could not be completed. Try again.', 'No se pudo completar la revisión. Inténtalo de nuevo.')), 502)
  }
  if (command === 'send' && response.status >= 500) return unknownOutcome()
  if (!response.ok) {
    const problem = await readProblem(response)
    const fields = problem && 'fields' in problem && typeof problem.fields === 'object' && problem.fields ? problem.fields as Record<string, string> : {}
    return render(editor(problem?.code === 'review-stale' ? t('This review is no longer valid. Review the invitation again.', 'Esta revisión ya no es válida. Revisa la invitación de nuevo.') : problem?.detail ?? t('The invitation could not be processed.', 'No se pudo procesar la invitación.'), fields), response.status)
  }
  if (command === 'send') {
    const result: PresetInvitationSendResult | null = await response.json().catch(() => null)
    if (!result || typeof result.link !== 'string') return unknownOutcome()
    return render(`<h2>${t('Invitation link ready', 'Enlace de invitación listo')}</h2>${result.deliveryWarning ? `<p role="alert">${escape(result.deliveryWarning)}</p>` : ''}<label>${t('Invitation link', 'Enlace de invitación')} <input readonly value="${escape(result.link)}"></label>`)
  }
  const review: PresetInvitationReviewResult = await response.json()
  const snapshot = names.map((name) => hidden(name, draft[name] ?? '')).join('')
  const summary = [`${t('Email', 'Correo electrónico')}: ${email}`, ...categories.flatMap((category) => controls.grants ? [`${category}: exercise ${controls.grants[category].exercise}, delegate ${controls.grants[category].delegate}`] : []), ...limits.map((key) => `${key}: ${controls[key]?.action ?? t('Unchanged', 'Sin cambios')}${controls[key]?.action === 'set' ? ` (${controls[key]?.value})` : ''}`), ...Object.entries(controls.features ?? {}).map(([name, action]) => `${name}: ${action}`), `${t('Connection', 'Conexión')}: ${controls.connection ?? t('Unchanged', 'Sin cambios')}`]
  if (review.connection) {
    summary.push(`${t('Provider', 'Proveedor')}: ${review.connection.provider}`)
    summary.push(`${t('Sender', 'Remitente')}: ${review.connection.senderName} <${review.connection.senderAddress}>`)
  }
  return render(`<h2>${t('Review invitation', 'Revisar invitación')}</h2><p>${t('Changing the invitation requires a new review.', 'Cambiar la invitación requiere una nueva revisión.')}</p><ul>${summary.map((item) => `<li>${escape(item)}</li>`).join('')}</ul><form method="post" action="${escape(page)}">${hidden('csrf', csrf)}${snapshot}${hidden('reviewToken', review.reviewToken)}<button name="action" value="edit">${t('Edit', 'Editar')}</button> <button name="action" value="send">${t('Send invitation', 'Enviar invitación')}</button></form>`)
})
