import { createServerOnlyFn } from '@tanstack/react-start'
import { getCookies } from '@tanstack/react-start/server'
import { fetchAuthed, readProblem, csrfCookieName, sessionCookieName } from './private-ui'
import { checkOrigin, parseWorkspaceParam, requireSessionRedirect } from './native-form'
import type { ManagementPresetControls, PresetApplyContext, PresetPreviewResult } from './private-ui-types'

const limits = ['descendants', 'memberships', 'clients', 'retainedBytes'] as const
const categories = ['limits', 'features', 'connections'] as const
const escape = (value: string) => value.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;').replaceAll("'", '&#39;')

export const handleNativePresetApply = createServerOnlyFn(async (request: Request, workspace: string, target: string): Promise<Response> => {
  const headers = { 'Cache-Control': 'private, no-store', 'Content-Type': 'text/html; charset=utf-8', 'Referrer-Policy': 'same-origin' }
  const workspaceId = parseWorkspaceParam(workspace, { safe: true }), targetId = parseWorkspaceParam(target, { safe: true })
  if (workspaceId === null || targetId === null) return new Response('Invalid workspace', { status: 400, headers })
  if (!checkOrigin(request)) return new Response('Forbidden', { status: 403, headers })
  const page = `/workspaces/${workspaceId}/settings/managed-workspaces/presets/apply/${targetId}`
  const cookies = getCookies()
  const signedOut = requireSessionRedirect({ session: cookies[sessionCookieName], returnTo: page, headers })
  if (signedOut) return signedOut
  let form: FormData
  try { form = await request.formData() } catch { return new Response('Invalid form', { status: 400, headers }) }
  const value = (key: string) => { const item = form.get(key); return typeof item === 'string' ? item : '' }
  const csrf = value('csrf')
  if (!csrf || csrf !== cookies[csrfCookieName]) return new Response('Forbidden', { status: 403, headers })
  const path = `/_internal/ui/v1/workspaces/${workspaceId}/settings/managed-workspaces/presets/apply/${targetId}`
  const authContext = {
    session: cookies[sessionCookieName],
    origin: request.headers.get('origin') ?? undefined,
    requestId: request.headers.get('x-request-id') ?? undefined,
  }
  const fetchUI = (suffix: string, body?: object) => fetchAuthed(authContext, { path: path + suffix, method: body ? 'POST' : 'GET', csrf: body ? csrf : undefined, body })
  const contextResponse = await fetchUI('')
  if (!contextResponse.ok) return new Response('Unable to access the preset editor.', { status: contextResponse.status, headers })
  const context: PresetApplyContext = await contextResponse.json()
  const intent = value('intent')
  const es = value('locale') === 'es'
  const t = (en: string, spanish: string) => es ? spanish : en
  const draft = new Map<string, string>()
  for (const [key, item] of form.entries()) if (typeof item === 'string') draft.set(key, item)
  const get = (key: string) => draft.get(key) ?? ''
  let message = ''
  let status = 200
  let review: PresetPreviewResult | null = null
  if (intent === 'load') {
    const preset = context.presets.find((item) => item.key === get('selected'))
    if (!preset || get('replace') !== 'on') message = t('Choose a preset and confirm replacement.', 'Elige un preajuste y confirma el reemplazo.')
    else {
      const controls = preset.controls
      draft.set('presetId', preset.key)
      draft.set('grantsAction', controls.grants ? 'set' : '')
      for (const category of categories) for (const right of ['exercise', 'delegate'] as const) draft.set(`${category}.${right}`, controls.grants?.[category][right] ? 'on' : '')
      for (const key of limits) { draft.set(`${key}.action`, controls[key]?.action ?? ''); draft.set(`${key}.value`, String(controls[key]?.value ?? '')) }
      for (const feature of context.features) draft.set(`feature.${feature}`, controls.features?.[feature] ?? '')
      draft.set('connection', controls.connection ?? '')
    }
  } else if (intent === 'detach') draft.set('presetId', '')
  else if (intent === 'review' || intent === 'apply') {
    const controls: ManagementPresetControls = {}
    if (get('presetId')) controls.preset_id = get('presetId')
    if (get('grantsAction') === 'set') controls.grants = {
      limits: { exercise: get('limits.exercise') === 'on', delegate: get('limits.delegate') === 'on' },
      features: { exercise: get('features.exercise') === 'on', delegate: get('features.delegate') === 'on' },
      connections: { exercise: get('connections.exercise') === 'on', delegate: get('connections.delegate') === 'on' },
    }
    let valid = ['', 'set'].includes(get('grantsAction'))
    for (const key of limits) {
      const action = get(`${key}.action`), raw = get(`${key}.value`)
      if (action === 'reset') controls[key] = { action: 'reset' }
      else if (action === 'set' && /^\d+$/.test(raw) && Number.isSafeInteger(Number(raw))) controls[key] = { action: 'set', value: Number(raw) }
      else if (action !== '') valid = false
    }
    const features: NonNullable<ManagementPresetControls['features']> = {}
    for (const feature of context.features) {
      const action = get(`feature.${feature}`)
      if (action === 'set' || action === 'reset') features[feature] = action
      else if (action !== '') valid = false
    }
    if (Object.keys(features).length) controls.features = features
    const connection = get('connection')
    if (connection === 'set' || connection === 'reset') controls.connection = connection
    else if (connection !== '') valid = false
    if (intent === 'apply' && (get('confirm') !== 'on' || !get('reviewToken'))) valid = false
    if (!valid) { status = 400; message = t('Check the draft and try again.', 'Revisa el borrador e inténtalo de nuevo.') }
    else {
      try {
        const result = await fetchUI(intent === 'review' ? '/preview' : '/apply', intent === 'review' ? { controls } : { controls, reviewToken: get('reviewToken') })
        if (!result.ok) { status = result.status; const problem = await readProblem(result); message = problem?.detail ?? t('The change could not be completed. Review your draft.', 'No se pudo completar el cambio. Revisa el borrador.') }
        else if (intent === 'review') {
          const preview: PresetPreviewResult = await result.json()
          review = preview
          const reviewed = preview.controls
          draft.set('presetId', reviewed.preset_id ?? '')
          draft.set('grantsAction', reviewed.grants ? 'set' : '')
          for (const category of categories) for (const right of ['exercise', 'delegate'] as const) draft.set(`${category}.${right}`, reviewed.grants?.[category][right] ? 'on' : '')
          for (const key of limits) { draft.set(`${key}.action`, reviewed[key]?.action ?? ''); draft.set(`${key}.value`, String(reviewed[key]?.value ?? '')) }
          for (const feature of context.features) draft.set(`feature.${feature}`, reviewed.features?.[feature] ?? '')
          draft.set('connection', reviewed.connection ?? '')
        }
        else {
          const resultBody: { status: 'applied' | 'pending-approval' } = await result.json()
          const text = resultBody.status === 'pending-approval' ? t('The change is pending approval.', 'El cambio está pendiente de aprobación.') : t('The change was applied.', 'Se aplicó el cambio.')
          return new Response(`<!doctype html><html lang="${es ? 'es' : 'en'}"><meta charset="utf-8"><title>${escape(text)}</title><main><h1>${escape(text)}</h1><a href="${page}">${t('Return', 'Volver')}</a></main></html>`, { headers })
        }
      } catch { status = 502; message = t('The outcome is unknown. Check the workspace before retrying.', 'Se desconoce el resultado. Revisa el espacio antes de reintentar.') }
    }
  } else if (intent !== 'edit') return new Response('Invalid action', { status: 400, headers })
  const hidden = (name: string, val: string) => `<input type="hidden" name="${escape(name)}" value="${escape(val)}">`
  const preserved = [...draft.entries()].filter(([key]) => !['intent', 'reviewToken', 'confirm'].includes(key)).map(([key, val]) => hidden(key, val)).join('')
  const select = (name: string, label: string, choices: string[] = ['', 'set', 'reset']) => `<label>${escape(label)} <select name="${escape(name)}">${choices.map((choice) => `<option value="${choice}"${get(name) === choice ? ' selected' : ''}>${choice === '' ? t('Unchanged', 'Sin cambios') : choice === 'set' ? t('Set', 'Establecer') : t('Reset', 'Restablecer')}</option>`).join('')}</select></label>`
  const checkbox = (name: string, label: string) => `<label><input type="checkbox" name="${escape(name)}"${get(name) === 'on' ? ' checked' : ''}> ${escape(label)}</label>`
  const title = t('Apply a management preset', 'Aplicar un preajuste de gestión')
  const editor = `<form method="post" action="${page}">${hidden('csrf', csrf)}${hidden('locale', es ? 'es' : 'en')}${hidden('presetId', get('presetId'))}<p>${t('Target', 'Destino')}: ${escape(context.targetName)}</p><label>${t('Preset', 'Preajuste')} <select name="selected"><option value="">${t('Choose', 'Elegir')}</option>${context.presets.map((preset) => `<option value="${escape(preset.key)}"${preset.key === get('selected') ? ' selected' : ''}>${escape(preset.name)}</option>`).join('')}</select></label>${checkbox('replace', t('Replace the current draft', 'Reemplazar el borrador actual'))}<button name="intent" value="load">${t('Load preset', 'Cargar preajuste')}</button>${get('presetId') ? `<p>${t('Attached preset', 'Preajuste asociado')}: ${escape(get('presetId'))} <button name="intent" value="detach">${t('Detach', 'Desvincular')}</button></p>` : ''}<fieldset><legend>${t('Grants', 'Permisos')}</legend>${select('grantsAction', t('Grants', 'Permisos'), ['', 'set'])}${categories.map((category) => `<fieldset><legend>${escape(category)}</legend>${checkbox(`${category}.exercise`, t('Exercise', 'Ejercer'))}${checkbox(`${category}.delegate`, t('Delegate', 'Delegar'))}</fieldset>`).join('')}</fieldset><fieldset><legend>${t('Limits', 'Límites')}</legend>${limits.map((key) => `${select(`${key}.action`, key)}<label>${t('Value', 'Valor')} <input name="${key}.value" type="number" min="0" step="1" value="${escape(get(`${key}.value`))}"></label>`).join('')}</fieldset><fieldset><legend>${t('Features', 'Funciones')}</legend>${context.features.map((feature) => select(`feature.${feature}`, feature)).join('')}</fieldset>${select('connection', t('Connection', 'Conexión'))}<button name="intent" value="review">${t('Review', 'Revisar')}</button></form>`
  const reviewForm = review ? `<h2>${t('Review changes', 'Revisar cambios')}</h2><p>${review.requiresApproval ? t('This change requires approval.', 'Este cambio requiere aprobación.') : ''}</p><pre>${escape(JSON.stringify(review.controls, null, 2))}</pre>${review.connection ? `<pre>${escape(JSON.stringify(review.connection, null, 2))}</pre>` : ''}<form method="post" action="${page}">${preserved}${hidden('reviewToken', review.reviewToken)}${checkbox('confirm', t('Confirm these changes', 'Confirmar estos cambios'))}<button name="intent" value="apply">${t('Apply', 'Aplicar')}</button><button name="intent" value="edit" formnovalidate>${t('Edit draft', 'Editar borrador')}</button></form>` : editor
  return new Response(`<!doctype html><html lang="${es ? 'es' : 'en'}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>${title}</title><style>body{font:1rem system-ui}main{max-width:48rem;margin:auto;padding:1rem}label{display:block;margin:.75rem 0}fieldset{margin:1rem 0}input,select,button{font:inherit;padding:.4rem}pre{white-space:pre-wrap;overflow-wrap:anywhere}</style></head><body><main><a href="${page}">${t('Back', 'Volver')}</a><h1>${title}</h1>${message ? `<p role="alert">${escape(message)}</p>` : ''}${reviewForm}</main></body></html>`, { status, headers })
})
