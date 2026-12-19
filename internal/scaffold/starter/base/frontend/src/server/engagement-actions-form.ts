import { getCookies } from '@tanstack/react-start/server'
import type { ShellContext } from './private-ui-types'
import { privateUIFetch, publicOrigin, sessionCookieName } from './private-ui'

const escapeHTML = (value: string) => value.replace(/[&<>"']/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[character] ?? character)

const labels = {
  en: {
    title: 'Reschedule action',
    back: 'Back to action queue',
    conflict: 'This action changed. Review the current action and your date before retrying.',
    invalid: 'Enter a valid due date.',
    unavailable: 'This action is no longer available. Your submitted date is shown below.',
    engagement: 'Engagement',
    action: 'Current action',
    due: 'Current due date',
    submitted: 'Submitted date',
    date: 'Due date (optional)',
    hint: 'Enter a date as YYYY-MM-DD, or leave it empty.',
    retry: 'Reschedule current action',
    failed: 'Action not saved.',
  },
  es: {
    title: 'Reprogramar acción',
    back: 'Volver a la cola de acciones',
    conflict: 'Esta acción cambió. Revisa la acción actual y tu fecha antes de volver a intentarlo.',
    invalid: 'Introduce una fecha válida.',
    unavailable: 'Esta acción ya no está disponible. Tu fecha enviada aparece abajo.',
    engagement: 'Gestión',
    action: 'Acción actual',
    due: 'Fecha límite actual',
    submitted: 'Fecha enviada',
    date: 'Fecha límite (opcional)',
    hint: 'Introduce una fecha en formato AAAA-MM-DD o déjala vacía.',
    retry: 'Reprogramar la acción actual',
    failed: 'No se guardó la acción.',
  },
}

export async function submitDueActionForm(request: Request, workspaceId: string): Promise<Response> {
  const id = Number(workspaceId)
  const origin = request.headers.get('origin')
  const cookies = getCookies()
  if (origin !== publicOrigin || !Number.isInteger(id) || id < 1 || !cookies[sessionCookieName]) {
    return new Response('Request not permitted.', { status: 403, headers: { 'Cache-Control': 'private, no-store' } })
  }
  const form = await request.formData()
  const field = (name: string) => typeof form.get(name) === 'string' ? String(form.get(name)) : ''
  const operation = field('operation')
  if (!['complete', 'reschedule', 'reopen'].includes(operation) || !field('csrf')) {
    return new Response('Invalid request.', { status: 400, headers: { 'Cache-Control': 'private, no-store' } })
  }
  const base = `/_internal/ui/v1/workspaces/${id}/engagements/actions`
  const queue = `/workspaces/${encodeURIComponent(workspaceId)}/engagements/actions`
  const query = new URLSearchParams()
  if (field('filter')) query.set('filter', field('filter'))
  if (field('owner')) query.set('owner', field('owner'))
  if (['actions', 'reviewCases', 'bookings'].includes(field('category'))) query.set('category', field('category'))
  if (field('page')) query.set('page', field('page'))
  const returnTo = queue + (query.size ? `?${query}` : '')
  const response = await privateUIFetch({
    path: `${base}/${operation}`, method: 'POST', session: cookies[sessionCookieName], csrf: field('csrf'), origin,
    body: JSON.stringify({ engagementId: field('engagementId'), version: Number(field('version')), dueDate: operation === 'reschedule' ? field('dueDate') : undefined, historyId: operation === 'reopen' ? Number(field('historyId')) : undefined }),
  })
  if (response.ok) {
    query.set('status', operation)
    return new Response(null, { status: 303, headers: { Location: `${queue}?${query}`, 'Cache-Control': 'private, no-store' } })
  }

  const shellResponse = await privateUIFetch({
    path: `/_internal/ui/v1/shell-context?workspaceId=${id}`,
    method: 'GET',
    session: cookies[sessionCookieName],
  })
  const shell: ShellContext | null = shellResponse.ok ? await shellResponse.json() : null
  const locale = shell?.user.locale === 'es' ? 'es' : 'en'
  const text = labels[locale]
  const theme = shell?.user.theme === 'light' ? ' data-theme="brand-light"' : shell?.user.theme === 'dark' ? ' data-theme="brand-dark"' : ' data-theme="brand"'
  const workspaceName = shell?.currentWorkspace?.name ?? ''
  const hidden = (name: string, value: string) => `<input type="hidden" name="${name}" value="${escapeHTML(value)}">`
  let detail = ''
  let message = text.failed
  if (operation === 'reschedule' && (response.status === 409 || response.status === 422)) {
    message = response.status === 409 ? text.conflict : text.invalid
    const currentResponse = await privateUIFetch({
      path: `${base}/${encodeURIComponent(field('engagementId'))}/recovery`,
      method: 'GET',
      session: cookies[sessionCookieName],
    })
    if (currentResponse.ok) {
      const current: { engagementId: string; name: string; actionText: string; dueDate: string; version: number } = await currentResponse.json()
      detail = `<dl class="grid gap-2"><div><dt class="font-semibold">${text.engagement}</dt><dd>${escapeHTML(current.name)}</dd></div><div><dt class="font-semibold">${text.action}</dt><dd>${escapeHTML(current.actionText)}</dd></div><div><dt class="font-semibold">${text.due}</dt><dd>${escapeHTML(current.dueDate || '—')}</dd></div><div><dt class="font-semibold">${text.submitted}</dt><dd>${escapeHTML(field('dueDate') || '—')}</dd></div></dl>`
      if (current.actionText) {
        const version = response.status === 409 ? current.version : Number(field('version'))
        detail += `<form method="post" action="${escapeHTML(queue)}" class="mt-4 flex flex-col items-start gap-3">${hidden('csrf', field('csrf'))}${hidden('operation', 'reschedule')}${hidden('engagementId', current.engagementId)}${hidden('version', String(version))}${hidden('filter', field('filter'))}${hidden('owner', field('owner'))}${hidden('page', field('page'))}<label for="dueDate" class="font-semibold">${text.date}</label><input id="dueDate" name="dueDate" value="${escapeHTML(field('dueDate'))}" aria-describedby="due-hint" class="flex min-h-11 w-full max-w-xs rounded-sm border border-input bg-surface px-3 py-2 text-base text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"><p id="due-hint" class="text-sm">${text.hint}</p><button type="submit" class="inline-flex min-h-11 items-center justify-center rounded-sm bg-primary px-4 py-2 text-sm font-semibold text-primary-foreground transition-colors hover:brightness-90 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring">${text.retry}</button></form>`
      } else {
        detail += `<p class="mt-4">${text.unavailable}</p>`
      }
    } else {
      detail = `<p>${text.unavailable}</p><p>${text.submitted}: ${escapeHTML(field('dueDate') || '—')}</p>`
    }
  }
  const body = `<!doctype html><html lang="${locale}"${theme}><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>${text.title}</title><link rel="stylesheet" href="/workspaces/${id}/engagements/actions/recovery-style"></head><body class="min-h-screen bg-background text-foreground"><header class="border-b border-border bg-surface px-4 py-4"><a class="font-semibold text-primary underline underline-offset-4" href="/workspaces/${id}">${escapeHTML(workspaceName || 'Workspace')}</a></header><main id="main-content" class="mx-auto flex w-full max-w-4xl flex-col gap-4 p-4"><a class="w-fit text-primary underline underline-offset-4" href="${escapeHTML(returnTo)}">${text.back}</a><h1 class="text-2xl font-bold">${text.title}</h1><div role="alert" class="flex w-full items-start gap-3 rounded-sm border border-destructive bg-destructive p-4 text-sm text-destructive-foreground"><span>${message}</span></div><section class="min-w-0 rounded-sm border border-border bg-surface p-5">${detail}</section></main></body></html>`
  return new Response(body, { status: response.status, headers: { 'Content-Type': 'text/html; charset=utf-8', 'Cache-Control': 'private, no-store' } })
}
