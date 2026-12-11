import { publicOrigin } from './private-ui'

// Native (no-JS) form helpers shared by the server-only POST handlers
// (DC-V9/V10 pilot). Each helper reproduces the guard/shell semantics the
// pilot handlers already had; callers keep their own guard order, status
// mapping, and escaping of dynamic text.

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
  const html = `<!doctype html><html lang="${options.lang}"><head>${head}</head><body><main>${backBefore}<h1>${options.title}</h1>${alert}${options.content ?? ''}${backAfter}</main></body></html>`
  return new Response(html, { status: options.status, headers: options.headers })
}
