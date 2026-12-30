import { expect, test } from 'bun:test'
import { readFileSync } from 'node:fs'
import ts from 'typescript'

const workspace = 'routes/workspaces/$workspaceId'
const settings = `${workspace}/settings`
const shared = [
  'routes/login', 'routes/setup', 'routes/mfa', 'routes/account/security',
  'routes/password-reset', 'routes/password-reset/$token',
  `${settings}/ownership`, `${settings}/email`,
]
const starter = '../../internal/scaffold/starter/'

function literal(element, key) {
  const attr = element.attributes.properties.find(a => ts.isJsxAttribute(a) && a.name.text?.toLowerCase() === key)
  if (!attr) return undefined
  const value = attr.initializer
  if (!value) return ''
  const expr = ts.isJsxExpression(value) ? value.expression : value
  return expr && ts.isStringLiteralLike(expr) ? expr.text.toLowerCase() : ''
}

const credentials = new Set([
  'password', 'currentpassword', 'newpassword', 'passwordconfirmation', 'smtppassword',
  'apikey', 'apisecret', 'apitoken', 'webhooksecret', 'secretaccesskey', 'clientsecret',
  'code', 'token', 'accounttoken', 'servertoken', 'resendwebhooksecret',
  'csrf', 'csrftoken', 'reviewtoken', 'consequencetoken', 'setuptoken',
])

function unsafeForms(source) {
  const file = ts.createSourceFile('forms.tsx', source, ts.ScriptTarget.Latest)
  const lines = new Set()
  function visit(node, form) {
    if (ts.isJsxOpeningElement(node) || ts.isJsxSelfClosingElement(node)) {
      if (!form) return
      const name = literal(node, 'name')?.replace(/[-_]/g, '')
      const type = literal(node, 'type')
      form.sensitive ||= type === 'password' || credentials.has(name)
      const override = literal(node, 'formmethod')
      if (override !== undefined && override !== 'post') {
        const tag = node.tagName.getText(file).toLowerCase()
        form.unsafe ||= (tag === 'button' && type !== 'button' && type !== 'reset') ||
          (tag === 'input' && (type === 'submit' || type === 'image'))
      }
      if (form.sensitive && form.unsafe) lines.add(form.line)
      return
    }
    if (ts.isJsxElement(node) && node.openingElement.tagName.getText(file) === 'form') {
      form = {
        line: file.getLineAndCharacterOfPosition(node.getStart(file)).line + 1,
        unsafe: literal(node.openingElement, 'method') !== 'post',
        sensitive: false,
      }
    }
    ts.forEachChild(node, child => visit(child, form))
  }
  visit(file)
  return [...lines]
}

test('only a literal POST on the enclosing form protects sensitive fields', () => {
  expect(unsafeForms(`<>
    <Input type="password" />
    <form method="get"><input name="tokenId"/><input name="token_id"/><input name="query"/></form>
    <form onSubmit={() => save()} method={'POST'}><Input name="apiKey"/></form>
    <form data-method="post"><Input type='password'/></form>
    <form method={method}><form.AppField name={'api_key'} /></form>
    <form method="get"><input name="csrf" method="post"/></form>
    <form>{ready && <input name="reviewToken"/>}</form>
  </>`)).toEqual([5, 6, 7, 8])
})

test('submit overrides apply to sensitive fields in either order', () => {
  expect(unsafeForms(`<>
    <form method="post"><button formMethod="get"/><input type="password"/></form>
    <form method="post"><input type="password"/><input type="submit" formMethod="get"/></form>
    <form method="post"><Button formMethod={method}/><input type="password"/></form>
    <form method="post"><button formMethod="POST"/><input type="password"/></form>
    <form method="post"><button type="button" formMethod="get"/><input type="password"/></form>
    <form><input name="newCode"/><input name="setupTokenFormat"/><button formMethod="get"/></form>
  </>`)).toEqual([2, 3, 4])
})

test('credential fields require POST even when rendered as text', () => {
  for (const name of ['code', 'token', 'account_token', 'serverToken', 'resend_webhook_secret']) {
    expect(unsafeForms(`<form><input name="${name}"/></form>`), name).toEqual([1])
  }
})

test('new sensitive forms in the app and scaffold require native POST', () => {
  const failures = []
  for (const root of ['frontend/src', 'internal/scaffold/starter/base/frontend/src', 'internal/scaffold/starter/capabilities/*/app/frontend/src']) {
    const files = new Bun.Glob(root + '/**/*.{tsx,tsx.tmpl}')
    let count = 0
    for (const path of files.scanSync(import.meta.dir + '/../..')) {
      const source = readFileSync(new URL('../../' + path, import.meta.url), 'utf8')
      if (!/<form[\s>]/.test(source)) continue
      count++
      for (const line of unsafeForms(source)) failures.push(`${path}:${line}`)
    }
    expect(count, root).toBeGreaterThan(0)
  }
  expect(failures).toEqual([])
})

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
  checkPost(base + settings + '/deletion' + suffix, 'consequenceToken')
}

checkPost(`${workspace}/scheduling.tsx`, 'csrf')
test('weekly scheduling editors keep CSRF out of native form fields', () => {
  const generated = starter + 'base/frontend/src/'
  for (const path of [
    'components/WeeklyHoursEditor.tsx',
    generated + 'components/WeeklyHoursEditor.tsx',
    generated + workspace + '/scheduling.tsx.tmpl',
  ]) {
    const source = readFileSync(new URL(path, import.meta.url), 'utf8')
    expect(source, path).not.toMatch(/\bname\s*=\s*\{?\s*['"]csrf['"]/i)
  }
})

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
