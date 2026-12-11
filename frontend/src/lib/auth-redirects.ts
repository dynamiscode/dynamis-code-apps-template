import { redirect } from '@tanstack/react-router'

const DUMMY_ORIGIN = 'http://sign-in.local'

// Defense in depth before any full-page navigation: Go already sanitizes
// return targets, but the browser rechecks that only a local path is used.
export function safeReturnTo(
  raw: string | undefined,
  options?: { blockMfa?: boolean },
): string {
  if (!raw || raw.length > 2048 || raw.includes('\\')) return '/'
  for (const char of raw) {
    if (char < ' ' || char === '\x7f') return '/'
  }
  let parsed: URL
  try {
    parsed = new URL(raw, DUMMY_ORIGIN)
  } catch {
    return '/'
  }
  if (parsed.origin !== DUMMY_ORIGIN) return '/'
  if (
    parsed.pathname === '/login' ||
    parsed.pathname === '/setup' ||
    (options?.blockMfa && parsed.pathname === '/mfa')
  ) {
    return '/'
  }
  return `${parsed.pathname}${parsed.search}`
}

export function loginReturnTo(returnTo: string): string {
  return `/login?return_to=${encodeURIComponent(returnTo)}`
}

export function throwSignedOut({ returnTo }: { returnTo: string }): never {
  throw redirect({ href: loginReturnTo(returnTo) })
}
