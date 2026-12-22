import type { ComponentProps } from 'react'
import { Link } from '@tanstack/react-router'

type InternalLinkProps = Omit<ComponentProps<typeof Link>, 'to' | 'href'> & { href: string }

// `href` carries the already-built path, search and hash; Link's `to` is
// overwritten by `href` during location building and only satisfies its type.
export function InternalLink({ href, ...props }: InternalLinkProps) {
  return <Link to={href} href={href} activeOptions={{ exact: true }} {...props} />
}
