import { expect, test } from 'bun:test'
import { readFileSync } from 'node:fs'

const settings = 'routes/workspaces/$workspaceId/settings'
const workspace = 'routes/workspaces/$workspaceId'
const shared = [
  'routes/login', 'routes/setup', 'routes/mfa', 'routes/account/security',
  'routes/password-reset', 'routes/password-reset/$token',
  `${settings}/ownership`, `${settings}/email`,
]

for (const [profile, base, suffix, extra] of [
  ['app', './', '.tsx', ['components/verify-token-form', 'components/CheckInScanner', 'routes/verify-client-email/$workspaceId', `${settings}/ai`, `${workspace}/clients/-new-client-dialog`]],
  ['starter', '../../internal/scaffold/starter/base/frontend/src/', '.tsx.tmpl', ['routes/invitations/$token/verify', 'routes/managed-invitations/verify/$token']],
]) {
  for (const path of [...shared, ...extra]) {
    test(`${profile} ${path} uses native POST before hydration`, () => {
      const source = readFileSync(new URL(base + path + suffix, import.meta.url), 'utf8')
      const forms = source.match(/<form(?=\s|>)[^>]*>/g) ?? []
      expect(forms.length).toBeGreaterThan(0)
      for (const form of forms) expect(form).toMatch(/\smethod=["']post["']/i)
    })
  }
  const mixed = [
    [`${workspace}/scheduling`, 'csrf'],
    [`${settings}/deletion`, 'consequenceToken'],
  ]
  if (profile === 'app') mixed.push(
    [`${settings}/stripe`, 'apiKey'],
    [`${settings}/managed-workspaces/$targetId/limits`, 'reviewToken'],
  )
  for (const [path, field] of mixed) {
    test(`${profile} ${path} submits ${field} by POST`, () => {
      const source = readFileSync(new URL(base + path + suffix, import.meta.url), 'utf8')
      const forms = source.match(/<form\s[\s\S]*?<\/form>/g) ?? []
      const sensitive = forms.filter(form => form.includes(`name="${field}"`))
      expect(sensitive.length).toBeGreaterThan(0)
      for (const form of sensitive) expect(form).toMatch(/^<form\s[^>]*method=["']post["']/i)
    })
  }
}
