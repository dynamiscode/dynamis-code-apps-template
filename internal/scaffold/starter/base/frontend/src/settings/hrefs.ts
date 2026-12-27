import { settingsPageById } from '../settings-manifest.gen'

const PARAM_PREFIX = '/workspaces/$workspaceId'

export function settingsHref(workspaceId: string, path: string): string {
  const suffix = path.startsWith(PARAM_PREFIX)
    ? path.slice(PARAM_PREFIX.length)
    : path.startsWith('/')
      ? path
      : `/${path}`
  return `/workspaces/${workspaceId}${suffix}`
}

export function settingsPageHref(workspaceId: string, pageId: string): string | null {
  const page = settingsPageById[pageId]
  if (!page) return null
  return settingsHref(workspaceId, page.path)
}
