export function actionQueueReturn(value: string | undefined, workspaceId: string): string | null {
  if (!value || !value.startsWith('/') || value.startsWith('//')) return null
  try {
    const url = new URL(value, 'https://queue.invalid')
    const path = `/workspaces/${encodeURIComponent(workspaceId)}/engagements/actions`
    return url.origin === 'https://queue.invalid' && url.pathname === path && !url.hash
      ? `${path}${url.search}`
      : null
  } catch {
    return null
  }
}

export function actionQueueSource(href: string, workspaceId: string, category: 'actions' | 'reviewCases' | 'bookings', returnTo: string): string | null {
  if (!href.startsWith('/') || href.startsWith('//')) return null
  try {
    const url = new URL(href, 'https://queue.invalid')
    const root = `/workspaces/${encodeURIComponent(workspaceId)}`
    const engagementPrefix = `${root}/engagements/`
    const valid = category === 'actions'
      ? url.pathname.startsWith(engagementPrefix) &&
        url.pathname.length > engagementPrefix.length &&
        !url.pathname.slice(engagementPrefix.length).includes('/')
      : category === 'reviewCases'
        ? url.pathname.startsWith(`${root}/review-cases/`) && url.pathname.slice(`${root}/review-cases/`.length).length > 0
        : url.pathname === `${root}/scheduling`
    if (url.origin !== 'https://queue.invalid' || !valid) return null
    url.searchParams.set('returnTo', returnTo)
    return `${url.pathname}${url.search}${url.hash}`
  } catch {
    return null
  }
}
