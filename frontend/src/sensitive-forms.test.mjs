import { expect, test } from 'bun:test'
import { readFileSync } from 'node:fs'

const workspace = 'routes/workspaces/$workspaceId'
const settings = `${workspace}/settings`
const shared = [
  'routes/login', 'routes/setup', 'routes/mfa', 'routes/account/security',
  'routes/password-reset', 'routes/password-reset/$token',
  `${settings}/ownership`, `${settings}/email`,
]
const starter = '../../internal/scaffold/starter/'

function checkPost(path, field) {
  test(`${path} uses native POST for ${field ?? 'all forms'}`, () => {
    const source = readFileSync(new URL(path, import.meta.url), 'utf8')
    const forms = source.match(/<form(?=\s|>)[\s\S]*?<\/form>/g) ?? []
    const sensitive = field ? forms.filter(form => form.includes(`name="${field}"`)) : forms
    expect(sensitive.length).toBeGreaterThan(0)
    for (const form of sensitive) expect(form).toMatch(/^<form\s[^>]*\bmethod=["']post["']/i)
  })
}

for (const [base, suffix] of [['./', '.tsx'], [starter + 'base/frontend/src/', '.tsx.tmpl']]) {
  for (const path of shared) checkPost(base + path + suffix)
  checkPost(base + workspace + '/scheduling' + suffix, 'csrf')
  checkPost(base + settings + '/deletion' + suffix, 'consequenceToken')
}

checkPost('components/AppearanceSettings.tsx')
checkPost('components/review-apply-shell.tsx')
checkPost('components/verify-token-form.tsx')
checkPost(`${workspace}/clients/-new-client-dialog.tsx`)
checkPost(`${settings}/managed-workspaces/$targetId/limits.tsx`, 'reviewToken')
checkPost(starter + 'base/frontend/src/routes/invitations/$token/verify.tsx.tmpl')
checkPost(starter + 'base/frontend/src/routes/managed-invitations/verify/$token.tsx.tmpl')

for (const [capability, path, field] of [
  ['group-sessions', 'components/CheckInScanner.tsx'],
  ['clients', 'routes/verify-client-email/$workspaceId.tsx'],
  ['ai', `${settings}/ai.tsx`],
  ['finance', `${settings}/stripe.tsx`, 'apiKey'],
]) {
  checkPost(path, field)
  checkPost(`${starter}capabilities/${capability}/app/frontend/src/${path}${capability === 'clients' ? '.tmpl' : ''}`, field)
}
