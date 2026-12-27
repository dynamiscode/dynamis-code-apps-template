import type { ComponentProps } from 'react'
import { Link } from '@tanstack/react-router'
import type { WorkspaceRoutePath } from './types'

type RouterLinkProps = ComponentProps<typeof Link>

export type SettingsLinkProps = Omit<RouterLinkProps, 'to' | 'params'> & {
  workspaceId: string
  path: WorkspaceRoutePath
  params?: Record<string, string | undefined>
}

// Single typed cast: workspace route paths are strings, TanStack Link wants
// its generated route ID union.
export function SettingsLink({ workspaceId, path, params, ...props }: SettingsLinkProps) {
  const target = { to: path, params: { workspaceId, ...params } } as unknown as Pick<RouterLinkProps, 'to' | 'params'>
  return <Link {...props} {...target} />
}
