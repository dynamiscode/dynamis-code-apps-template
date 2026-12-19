import { fetchAuthed, publicOrigin } from './private-ui'
import type { PrivateUIContext } from './private-ui'
import type { ShellContext } from './private-ui-types'
import type { Locale } from '../lib/locale'

// Native (no-JS) form helpers shared by the server-only POST handlers
// (DC-V9/V10 pilot). Each helper reproduces the guard/shell semantics the
// pilot handlers already had; callers keep their own guard order, status
// mapping, and escaping of dynamic text.

// Canonical native-page security headers (DC-V14): the full set every
// native retry/error page should send. Sites that previously sent a
// subset gain the missing CSP/nosniff/Referrer-Policy headers deliberately.
export const SECURITY_HEADERS = {
  'Cache-Control': 'private, no-store',
  'Content-Type': 'text/html; charset=utf-8',
  'Content-Security-Policy': "default-src 'none'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'",
  'X-Content-Type-Options': 'nosniff',
  'Referrer-Policy': 'same-origin',
} as const

// Native locale detection (DC-V12): the source is semantic per site —
// submitted form field, signed-in shell preference, or Accept-Language —
// so each source keeps its own named helper instead of one heuristic.
export function localeFromForm(form: FormData): Locale {
  return form.get('locale') === 'es' ? 'es' : 'en'
}

export function localeFromShell(shell: unknown): Locale {
  if (!shell || typeof shell !== 'object') return 'en'
  const source = shell as { shell?: unknown; user?: { locale?: unknown } }
  const inner = source.shell && typeof source.shell === 'object'
    ? source.shell as { user?: { locale?: unknown } }
    : source
  return inner.user?.locale === 'es' ? 'es' : 'en'
}

export function localeFromHeader(request: Request): Locale {
  return request.headers.get('accept-language')?.toLowerCase().startsWith('es') ? 'es' : 'en'
}

// Native retry-page re-fetch (DC-V19): parse a response body or degrade
// to null so the retry page still renders when the read fails.
export async function jsonOrNull<T>(response: Response | null | undefined): Promise<T | null> {
  if (!response?.ok) return null
  try {
    return (await response.json()) as T
  } catch {
    return null
  }
}

export async function fetchRetryContext<T>(response: Promise<Response | null | undefined>): Promise<T | null> {
  try {
    return await jsonOrNull<T>(await response)
  } catch {
    return null
  }
}

export async function getShellOrNull(context: PrivateUIContext, workspaceId?: number): Promise<ShellContext | null> {
  const query = workspaceId === undefined ? '' : `?workspaceId=${workspaceId}`
  try {
    return await jsonOrNull<ShellContext>(await fetchAuthed(context, { path: `/_internal/ui/v1/shell-context${query}`, method: 'GET' }))
  } catch {
    return null
  }
}

export function parseWorkspaceParam(param: string, options?: { safe?: boolean }): number | null {
  const id = Number(param)
  const valid = options?.safe ? Number.isSafeInteger(id) : Number.isInteger(id)
  return valid && id >= 1 ? id : null
}

export function checkOrigin(request: Request, expectedOrigin: string | null | undefined = publicOrigin): boolean {
  return expectedOrigin != null && request.headers.get('origin') === expectedOrigin
}

export function escapeHTML(value: string | number): string {
  return String(value).replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;').replaceAll("'", '&#39;')
}

export function hiddenField(name: string, value: string | number): string {
  return `<input type="hidden" name="${escapeHTML(name)}" value="${escapeHTML(value)}">`
}

export function loginRedirect(returnTo: string, headers?: Record<string, string>): Response {
  return new Response(null, { status: 303, headers: { ...headers, Location: `/login?return_to=${encodeURIComponent(returnTo)}` } })
}

export function requireSessionRedirect(ctx: { session: string | null | undefined; returnTo: string; headers?: Record<string, string> }): Response | null {
  return ctx.session ? null : loginRedirect(ctx.returnTo, ctx.headers)
}

// HTML shell for native retry/error pages. Title, message, content, and the
// back-link href/label are inserted verbatim: callers escape dynamic text
// (e.g. upstream problem details) before passing it in, as they did inline.
export function retryPage(options: {
  lang: string
  title: string
  message?: string
  content?: string
  backLink?: { href: string; label: string }
  backLinkPosition?: 'before-title' | 'after-content'
  backLinkWrapped?: boolean
  focusTitle?: boolean
  viewport?: string | null
  status: number
  headers: Record<string, string>
}): Response {
  const viewport = options.viewport === undefined ? 'width=device-width, initial-scale=1' : options.viewport
  const head = `<meta charset="utf-8">${viewport === null ? '' : `<meta name="viewport" content="${viewport}">`}<title>${options.title}</title>`
  const alert = options.message === undefined ? '' : `<p role="alert">${options.message}</p>`
  const back = options.backLink ? `<a href="${options.backLink.href}">${options.backLink.label}</a>` : ''
  const backBefore = options.backLinkPosition === 'before-title' ? back : ''
  const backAfter = options.backLink && options.backLinkPosition !== 'before-title'
    ? (options.backLinkWrapped === false ? back : `<p>${back}</p>`)
    : ''
  const html = `<!doctype html><html lang="${options.lang}"><head>${head}</head><body><main>${backBefore}<h1${options.focusTitle ? ' tabindex="-1" autofocus' : ''}>${options.title}</h1>${alert}${options.content ?? ''}${backAfter}</main></body></html>`
  return new Response(html, { status: options.status, headers: options.headers })
}
