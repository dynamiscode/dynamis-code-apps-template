import assert from 'node:assert/strict'
import { test } from 'node:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { createMemoryHistory, createRootRoute, createRouter, RouterContextProvider } from '@tanstack/react-router'
import { activeSettings, isGateVisible, scopeTarget, settingsPageForPath, settingsScopeForPath, visiblePages, visibleScopeGroups, visibleScopes } from './facts.ts'
import { settingsHref, settingsPageHref } from './hrefs.ts'
import { settingsPageById, settingsPages, settingsScopeById, settingsScopes } from '../settings-manifest.gen.ts'
import { SettingsNav } from '../components/SettingsNav.tsx'
import { AccountNav } from '../components/AccountNav.tsx'
import { SettingsTabs } from './SettingsTabs.tsx'
import { FeatureSettingsLink } from './FeatureSettingsLink.tsx'
import { settings as followUpSettings, ClientFollowUpSettingsPageContent, followUpSettingsAllowed } from '../routes/workspaces/$workspaceId/settings/client-followups.tsx'
import { ClientsSettingsHub, settingsScope as clientsScope } from '../routes/workspaces/$workspaceId/settings/clients/index.tsx'
import { FinanceSettingsHub, settingsScope as financeScope } from '../routes/workspaces/$workspaceId/settings/finance/index.tsx'
import { settings as aiSettings, settingsScope as aiScope } from '../routes/workspaces/$workspaceId/settings/ai.tsx'

const ALL_FEATURES = ['clients', 'transactions', 'files', 'ai', 'finance']

function facts({ role = 'owner', permissions = [], features = ALL_FEATURES } = {}) {
  const activeFeatures = new Set(features)
  return {
    permissions: new Set(permissions),
    hasFeature: (feature) => activeFeatures.has(feature),
    role,
  }
}

test('gate truth table follows always > feature > roles > any-of permissions', () => {
  const member = facts({ role: 'member', permissions: ['workspace:read'], features: [] })
  assert.equal(isGateVisible(undefined, member), true)
  assert.equal(isGateVisible({}, member), true)
  assert.equal(isGateVisible({ always: true, feature: 'clients', roles: ['owner'], anyPermissions: ['missing'] }, member), true)
  assert.equal(isGateVisible({ feature: 'clients' }, member), false)
  assert.equal(isGateVisible({ feature: 'clients' }, facts({ role: 'member', features: ['clients'] })), true)
  assert.equal(isGateVisible({ feature: 'clients', roles: ['owner'] }, facts({ role: 'admin', features: ['clients'] })), false)
  assert.equal(isGateVisible({ roles: ['owner', 'admin'], anyPermissions: ['missing'] }, facts({ role: 'admin' })), false)
  assert.equal(isGateVisible({ roles: ['owner', 'admin'], anyPermissions: ['workspace:read'] }, facts({ role: 'admin', permissions: ['workspace:read'] })), true)
  assert.equal(isGateVisible({ anyPermissions: ['workspace:read', 'workspace:update'] }, member), true)
  assert.equal(isGateVisible({ anyPermissions: ['currencies:read'] }, member), false)
  assert.equal(isGateVisible({ anyPermissions: [] }, member), false)
})

test('visible pages exclude hidden routes and danger stays owner-only', () => {
  const allPermissions = ['workspace:read', 'currencies:read', 'roles:read', 'ownership:transfer', 'invitations:read', 'webhooks:read', 'exports:create', 'files:read']
  const owner = facts({ role: 'owner', permissions: allPermissions })
  const ownerPages = visiblePages(owner)
  assert.ok(ownerPages.some((page) => page.id === 'roles'))
  assert.ok(!ownerPages.some((page) => page.id === 'roleDetail'))
  assert.ok(!ownerPages.some((page) => page.id === 'webhookDeliveries'))
  assert.ok(!ownerPages.some((page) => page.id === 'filesExportDownload'))
  assert.ok(ownerPages.some((page) => page.id === 'deletion'))

  const admin = facts({ role: 'admin', permissions: allPermissions })
  assert.ok(!visiblePages(admin).some((page) => page.scope === 'danger'))
  assert.equal(scopeTarget('danger', admin), null)
  assert.ok(visibleScopes(admin).every((scope) => scope.id !== 'danger'))
  assert.equal(scopeTarget('danger', owner), '/workspaces/$workspaceId/settings/ownership')
})

test('visible scopes group feature, admin, and separated scopes in manifest order', () => {
  const allPermissions = [...new Set(settingsPages.flatMap((page) => page.gate?.anyPermissions ?? []))]
  const groups = visibleScopeGroups(facts({ permissions: allPermissions }))
  assert.deepEqual(groups.feature.map((scope) => scope.id), ['clients', 'transactions', 'finance', 'files', 'ai'])
  assert.deepEqual(groups.admin.map((scope) => scope.id), ['workspace', 'people', 'communications', 'integrations', 'data'])
  assert.deepEqual(groups.separated.map((scope) => scope.id), ['managed', 'danger'])
  const order = (scopes) => scopes.map((scope) => scope.order)
  assert.deepEqual(order(groups.feature), [...order(groups.feature)].sort((a, b) => a - b))
  assert.deepEqual(order(groups.admin), [...order(groups.admin)].sort((a, b) => a - b))
  assert.deepEqual(visibleScopes(facts({ role: 'viewer', permissions: [] })).map((scope) => scope.id), ['integrations'])
})

test('scopeTarget picks hub, first visible page, or null', () => {
  const workspaceOnly = facts({ permissions: ['workspace:read'] })
  assert.equal(scopeTarget('workspace', workspaceOnly), '/workspaces/$workspaceId/settings/general')
  assert.equal(scopeTarget('workspace', facts({ permissions: ['currencies:read'] })), '/workspaces/$workspaceId/settings/currencies')
  assert.equal(scopeTarget('workspace', facts({ permissions: [] })), null)

  assert.equal(scopeTarget('files', facts({ permissions: ['exports:create'], features: ['files'] })), '/workspaces/$workspaceId/settings/files/export')
  assert.equal(scopeTarget('files', facts({ permissions: ['exports:create'], features: [] })), null)

  assert.equal(
    scopeTarget('clients', facts({ permissions: ['client_fields:read'], features: ['clients'] })),
    '/workspaces/$workspaceId/settings/clients',
  )
  assert.equal(
    scopeTarget('clients', facts({ permissions: [], features: ['clients'] })),
    null,
  )
})

test('active matching uses the longest prefix including hidden detail pages', () => {
  const roleDetail = activeSettings('/workspaces/1/settings/roles/7')
  assert.equal(roleDetail.scope, 'people')
  assert.equal(roleDetail.page?.id, 'roles')
  const deliveries = activeSettings('/workspaces/1/settings/webhooks/9/deliveries')
  assert.equal(deliveries.scope, 'integrations')
  assert.equal(deliveries.page?.id, 'webhooks')
  const download = activeSettings('/workspaces/1/settings/files/export/file-1/download')
  assert.equal(download.scope, 'files')
  assert.equal(download.page?.id, 'filesExport')
  assert.equal(activeSettings('/workspaces/1/settings').scope, null)
  assert.equal(activeSettings('/workspaces/1/settings/general').page?.id, 'general')

  const clientsHub = activeSettings('/workspaces/1/settings/clients')
  assert.equal(clientsHub.scope, 'clients')
  assert.equal(clientsHub.page, null)
})

test('href helpers expand the workspace parameter and look up pages by id', () => {
  assert.equal(settingsHref('42', '/workspaces/$workspaceId/settings/general'), '/workspaces/42/settings/general')
  assert.equal(settingsHref('42', '/settings/roles'), '/workspaces/42/settings/roles')
  assert.equal(settingsPageHref('42', 'roles'), '/workspaces/42/settings/roles')
  assert.equal(settingsPageHref('42', 'missing'), null)
  assert.equal(settingsPageForPath('/workspaces/1/settings/roles')?.id, 'roles')
  assert.equal(settingsScopeForPath('/workspaces/1/settings/roles'), undefined)
  assert.equal(settingsPageHref('42', 'clientFollowups'), '/workspaces/42/settings/client-followups')
  assert.equal(settingsScopeForPath('/workspaces/1/settings/clients')?.id, 'clients')
})

async function renderWithShell(element, pathname, currentWorkspace) {
  const shell = { currentWorkspace, user: { locale: 'en' } }
  const rootRoute = createRootRoute({ loader: () => ({ shell }) })
  const router = createRouter({ routeTree: rootRoute, history: createMemoryHistory({ initialEntries: [pathname] }) })
  await router.load()
  return renderToStaticMarkup(createElement(RouterContextProvider, { router }, element))
}

test('compact menus expose current location and preserve gated navigation groups', async () => {
  const admin = { id: 1, features: [], permissions: ['workspace:read', 'roles:read'], role: 'admin' }
  const settings = await renderWithShell(createElement(SettingsNav, { workspaceId: '1', variant: 'compact' }), '/workspaces/1/settings/roles', admin)
  assert.match(settings, /<summary[^>]*>Settings<span[^>]*> \/ Roles<\/span>/)
  assert.match(settings, /<h2 id="settings-nav-compact-/)
  assert.doesNotMatch(settings, /Danger zone|overflow-x-auto/)
  const account = await renderWithShell(createElement(AccountNav, { variant: 'compact' }), '/account/security', admin)
  assert.match(account, /<summary[^>]*>Account<span[^>]*> \/ Security<\/span>/)
  assert.match(account, /href="\/account\/sessions"/)
  assert.doesNotMatch(account, /AI preferences|overflow-x-auto/)
})

test('nav renders visible scopes and pages, hides hidden pages, and keeps danger owner-only', async () => {
  const admin = { id: 1, features: ['clients'], permissions: ['workspace:read', 'roles:read', 'client_fields:read', 'ownership:transfer'], role: 'admin' }
  const adminHtml = await renderWithShell(createElement(SettingsNav, { workspaceId: '1' }), '/workspaces/1/settings/general', admin)
  assert.match(adminHtml, /href="\/workspaces\/1\/settings\/general"/)
  assert.match(adminHtml, /href="\/workspaces\/1\/settings\/roles"/)
  assert.match(adminHtml, /href="\/workspaces\/1\/settings\/client-fields"/)
  assert.doesNotMatch(adminHtml, /href="\/workspaces\/1\/settings\/roles\/\$roleId"/)
  assert.doesNotMatch(adminHtml, /href="\/workspaces\/1\/settings\/ownership"/)
  assert.doesNotMatch(adminHtml, /Danger zone/)

  const owner = { ...admin, role: 'owner' }
  const ownerHtml = await renderWithShell(createElement(SettingsNav, { workspaceId: '1' }), '/workspaces/1/settings/roles/7', owner)
  assert.match(ownerHtml, /href="\/workspaces\/1\/settings\/ownership"/)
  assert.match(ownerHtml, /Danger zone/)
  assert.match(ownerHtml, /aria-current="page"[^>]*href="\/workspaces\/1\/settings\/roles"|href="\/workspaces\/1\/settings\/roles"[^>]*aria-current="page"/)
})

test('tabs render only visible non-hidden pages and hide for a single page', async () => {
  const owner = { id: 1, features: ['clients', 'files'], permissions: ['client_fields:read', 'exports:create'], role: 'owner' }
  const clientsHtml = await renderWithShell(
    createElement(SettingsTabs, { workspaceId: '1', scope: 'clients', facts: facts({ permissions: ['client_fields:read', 'engagement_stages:read'], features: ['clients'] }), navLabel: 'Clients' }),
    '/workspaces/1/settings/client-fields',
    owner,
  )
  assert.match(clientsHtml, /href="\/workspaces\/1\/settings\/client-fields"/)
  assert.match(clientsHtml, /href="\/workspaces\/1\/settings\/engagement-stages"/)
  assert.doesNotMatch(clientsHtml, /href="\/workspaces\/1\/settings\/intake"/)
  const filesHtml = await renderWithShell(
    createElement(SettingsTabs, { workspaceId: '1', scope: 'files', facts: facts({ permissions: ['exports:create'], features: ['files'] }), navLabel: 'Files' }),
    '/workspaces/1/settings/files/export',
    owner,
  )
  assert.equal(filesHtml, '')
})

test('clients scope metadata, pages, follow-ups gate, and hub render are wired', async () => {
  assert.equal(settingsScopeById.clients.path, '/workspaces/$workspaceId/settings/clients')
  assert.equal(settingsScopeById.clients.feature, 'clients')
  assert.equal(settingsScopeById.clients.icon, 'clients')
  assert.equal(settingsScopeById.clients.label.en, 'Clients')
  assert.ok(settingsScopeById.clients.job?.en.length > 0)
  assert.equal(clientsScope.feature, 'clients')
  assert.equal(settingsScopeById.clients.order, clientsScope.order)

  const followUps = settingsPageById.clientFollowups
  assert.equal(followUps.scope, 'clients')
  assert.equal(followUps.order, 70)
  assert.deepEqual(followUps.gate, { feature: 'clients', roles: ['owner', 'admin'], anyPermissions: ['workspace:update'] })

  const followers = (options) => visiblePages(facts(options), 'clients').map((page) => page.id)
  const allClientPermissions = ['client_fields:read', 'engagement_stages:read', 'public_intake:manage', 'workspace:update']
  assert.deepEqual(followers({ role: 'owner', permissions: allClientPermissions, features: ['clients'] }), [
    'engagementStages', 'clientFields', 'intake', 'replySources', 'clientFollowups',
  ])
  assert.ok(followers({ role: 'admin', permissions: ['workspace:update', 'engagement_stages:read'], features: ['clients'] }).includes('clientFollowups'))
  assert.ok(!followers({ role: 'admin', permissions: ['workspace:update', 'engagement_stages:read'], features: ['clients'] }).includes('intake'))
  assert.ok(!followers({ role: 'member', permissions: ['workspace:update', 'engagement_stages:read'], features: ['clients'] }).includes('clientFollowups'))
  assert.ok(!followers({ role: 'owner', permissions: ['engagement_stages:read'], features: ['clients'] }).includes('clientFollowups'))
  assert.ok(!followers({ role: 'owner', permissions: ['workspace:update'], features: [] }).includes('clientFollowups'))

  assert.equal(followUpSettings.gate.feature, 'clients')
  const ownerWorkspace = { id: 1, features: ['clients'], permissions: ['workspace:update'], role: 'owner' }
  assert.equal(followUpSettingsAllowed('1', ownerWorkspace), true)
  assert.equal(followUpSettingsAllowed('1', { ...ownerWorkspace, role: 'admin' }), true)
  assert.equal(followUpSettingsAllowed('1', { ...ownerWorkspace, role: 'member' }), false)
  assert.equal(followUpSettingsAllowed('1', { ...ownerWorkspace, permissions: [] }), false)
  assert.equal(followUpSettingsAllowed('1', { ...ownerWorkspace, features: [] }), false)
  assert.equal(followUpSettingsAllowed('2', ownerWorkspace), false)

  const owner = { id: 1, features: ['clients'], permissions: ['client_fields:read', 'engagement_stages:read', 'workspace:update'], role: 'owner' }
  const hubHtml = await renderWithShell(createElement(ClientsSettingsHub, { workspaceId: '1' }), '/workspaces/1/settings/clients', owner)
  assert.match(hubHtml, /href="\/workspaces\/1\/clients"/)
  assert.match(hubHtml, />Clients</)
  assert.match(hubHtml, /Client fields, intake, reply sources, engagement stages and follow-ups\./)
  assert.match(hubHtml, /href="\/workspaces\/1\/settings\/client-fields"/)
  assert.match(hubHtml, /href="\/workspaces\/1\/settings\/engagement-stages"/)
  assert.match(hubHtml, /href="\/workspaces\/1\/settings\/reply-sources"/)
  assert.match(hubHtml, /href="\/workspaces\/1\/settings\/client-followups"/)
  assert.doesNotMatch(hubHtml, /href="\/workspaces\/1\/settings\/intake"/)
  assert.doesNotMatch(hubHtml, /Client settings pages/)

  const member = { ...owner, role: 'member', permissions: ['client_fields:read'], features: [] }
  const memberHub = await renderWithShell(createElement(ClientsSettingsHub, { workspaceId: '1' }), '/workspaces/1/settings/clients', member)
  assert.match(memberHub, /No client settings are available/)
  assert.doesNotMatch(memberHub, /href="\/workspaces\/1\/settings\/client-fields"/)

  const allowedPage = await renderWithShell(
    createElement(ClientFollowUpSettingsPageContent, { workspaceId: '1', current: ownerWorkspace }),
    '/workspaces/1/settings/client-followups',
    ownerWorkspace,
  )
  assert.match(allowedPage, /Client follow-ups/)
  const deniedPage = await renderWithShell(
    createElement(ClientFollowUpSettingsPageContent, { workspaceId: '1', current: { ...ownerWorkspace, role: 'member' } }),
    '/workspaces/1/settings/client-followups',
    { ...ownerWorkspace, role: 'member' },
  )
  assert.doesNotMatch(deniedPage, /Client follow-ups/)
})

test('tabs render clients follow-ups only for owner/admin with workspace:update', async () => {
  const owner = { id: 1, features: ['clients'], permissions: ['client_fields:read', 'engagement_stages:read', 'workspace:update'], role: 'owner' }
  const html = await renderWithShell(
    createElement(SettingsTabs, { workspaceId: '1', scope: 'clients', facts: facts({ permissions: ['client_fields:read', 'engagement_stages:read', 'workspace:update'], features: ['clients'], role: 'owner' }), navLabel: 'Clients' }),
    '/workspaces/1/settings/client-fields',
    owner,
  )
  assert.match(html, /href="\/workspaces\/1\/settings\/client-followups"/)
  assert.match(html, /href="\/workspaces\/1\/settings\/client-fields"/)
  assert.match(html, /href="\/workspaces\/1\/settings\/engagement-stages"/)
  const memberHtml = await renderWithShell(
    createElement(SettingsTabs, { workspaceId: '1', scope: 'clients', facts: facts({ permissions: ['client_fields:read', 'engagement_stages:read', 'workspace:update'], features: ['clients'], role: 'member' }), navLabel: 'Clients' }),
    '/workspaces/1/settings/client-fields',
    { ...owner, role: 'member' },
  )
  assert.doesNotMatch(memberHtml, /href="\/workspaces\/1\/settings\/client-followups"/)
  assert.match(memberHtml, /href="\/workspaces\/1\/settings\/client-fields"/)
  const noFeatureHtml = await renderWithShell(
    createElement(SettingsTabs, { workspaceId: '1', scope: 'clients', facts: facts({ permissions: ['client_fields:read', 'engagement_stages:read', 'workspace:update'], features: [], role: 'owner' }), navLabel: 'Clients' }),
    '/workspaces/1/settings/client-fields',
    { ...owner, features: [] },
  )
  assert.doesNotMatch(noFeatureHtml, /href="\/workspaces\/1\/settings\/client-followups"/)
  assert.doesNotMatch(noFeatureHtml, /href="\/workspaces\/1\/settings\/client-fields"/)
})

test('feature settings link renders the scope target or nothing', async () => {
  const owner = { id: 1, features: ['clients'], permissions: ['client_fields:read'], role: 'owner' }
  const html = await renderWithShell(createElement(FeatureSettingsLink, { workspaceId: '1', scope: 'clients' }), '/workspaces/1/clients', owner)
  assert.match(html, /href="\/workspaces\/1\/settings\/clients"/)
  assert.match(html, />Clients</)
  const hidden = await renderWithShell(createElement(FeatureSettingsLink, { workspaceId: '1', scope: 'clients' }), '/workspaces/1/clients', { ...owner, permissions: [] })
  assert.equal(hidden, '')
  const noFeature = await renderWithShell(createElement(FeatureSettingsLink, { workspaceId: '1', scope: 'clients' }), '/workspaces/1/clients', { ...owner, features: [] })
  assert.equal(noFeature, '')
  const wrongWorkspace = await renderWithShell(createElement(FeatureSettingsLink, { workspaceId: '2', scope: 'clients' }), '/workspaces/1/clients', owner)
  assert.equal(wrongWorkspace, '')
})

test('transactions scope metadata, hub target, and page gates', () => {
  const scope = settingsScopeById.transactions
  assert.equal(scope.path, '/workspaces/$workspaceId/settings/transactions')
  assert.equal(scope.feature, 'transactions')
  assert.equal(scope.icon, 'transactions')
  assert.equal(scope.order, 30)
  assert.equal(scope.label.en, 'Transactions')
  assert.ok(scope.job?.en.length > 0)
  assert.equal(settingsScopeForPath('/workspaces/1/settings/transactions')?.id, 'transactions')

  const overview = settingsPageById.transactions
  assert.equal(overview.scope, 'transactions')
  assert.equal(overview.path, scope.path)
  assert.equal(settingsPageById.expenseCategories.scope, 'transactions')
  assert.equal(settingsPageById.expenseCategories.path, '/workspaces/$workspaceId/settings/transactions/categories')
  assert.equal(settingsPageById.paymentMethods.scope, 'transactions')
  assert.equal(settingsPageById.paymentMethods.path, '/workspaces/$workspaceId/settings/transactions/payment-methods')

  assert.equal(
    scopeTarget('transactions', facts({ permissions: ['payment_methods:read'], features: ['transactions'] })),
    '/workspaces/$workspaceId/settings/transactions',
  )
  assert.equal(scopeTarget('transactions', facts({ permissions: [], features: ['transactions'] })), null)
  assert.equal(scopeTarget('transactions', facts({ permissions: ['expense_categories:read'], features: [] })), null)
})

test('transactions tabs filter by payment-method and expense-category permissions', async () => {
  const shell = { id: 1, features: ['transactions'], permissions: ['payment_methods:read'], role: 'member' }
  const renderTabs = (factsOptions) => renderWithShell(
    createElement(SettingsTabs, { workspaceId: '1', scope: 'transactions', facts: facts(factsOptions), navLabel: 'Money' }),
    '/workspaces/1/settings/transactions',
    shell,
  )
  const methodsOnly = await renderTabs({ permissions: ['payment_methods:read'], features: ['transactions'] })
  assert.match(methodsOnly, /href="\/workspaces\/1\/settings\/transactions"/)
  assert.match(methodsOnly, /href="\/workspaces\/1\/settings\/transactions\/payment-methods"/)
  assert.doesNotMatch(methodsOnly, /href="\/workspaces\/1\/settings\/transactions\/categories"/)

  const categoriesOnly = await renderTabs({ permissions: ['expense_categories:read'], features: ['transactions'] })
  assert.match(categoriesOnly, /href="\/workspaces\/1\/settings\/transactions\/categories"/)
  assert.doesNotMatch(categoriesOnly, /href="\/workspaces\/1\/settings\/transactions\/payment-methods"/)

  const both = await renderTabs({ permissions: ['payment_methods:read', 'expense_categories:read'], features: ['transactions'] })
  assert.match(both, /href="\/workspaces\/1\/settings\/transactions\/categories"/)
  assert.match(both, /href="\/workspaces\/1\/settings\/transactions\/payment-methods"/)

  const noFeature = await renderTabs({ permissions: ['payment_methods:read', 'expense_categories:read'], features: [] })
  assert.equal(noFeature, '')
})

test('transactions feature settings link renders the hub only when permitted', async () => {
  const owner = { id: 1, features: ['transactions'], permissions: ['payment_methods:read'], role: 'owner' }
  const html = await renderWithShell(createElement(FeatureSettingsLink, { workspaceId: '1', scope: 'transactions' }), '/workspaces/1/transactions', owner)
  assert.match(html, /href="\/workspaces\/1\/settings\/transactions"/)
  assert.match(html, />Transactions</)
  const hidden = await renderWithShell(createElement(FeatureSettingsLink, { workspaceId: '1', scope: 'transactions' }), '/workspaces/1/transactions', { ...owner, permissions: [] })
  assert.equal(hidden, '')
  const noFeature = await renderWithShell(createElement(FeatureSettingsLink, { workspaceId: '1', scope: 'transactions' }), '/workspaces/1/transactions', { ...owner, features: [] })
  assert.equal(noFeature, '')
})

test('finance scope metadata, pages, and hub target', () => {
  const scope = settingsScopeById.finance
  assert.equal(scope.path, '/workspaces/$workspaceId/settings/finance')
  assert.equal(scope.feature, 'finance')
  assert.equal(scope.icon, 'finance')
  assert.equal(scope.order, 40)
  assert.equal(scope.label.en, 'Finance')
  assert.ok(scope.job?.en.length > 0)
  assert.equal(settingsScopeForPath('/workspaces/1/settings/finance')?.id, 'finance')
  assert.equal(financeScope.feature, 'finance')

  const stripe = settingsPageById.stripe
  assert.equal(stripe.scope, 'finance')
  assert.equal(stripe.path, '/workspaces/$workspaceId/settings/stripe')
  const reminders = settingsPageById.receivableReminders
  assert.equal(reminders.scope, 'finance')
  assert.equal(reminders.path, '/workspaces/$workspaceId/settings/receivable-reminders')

  assert.equal(scopeTarget('finance', facts({ permissions: ['finance_accounts:read'], features: ['finance'] })), '/workspaces/$workspaceId/settings/finance')
  assert.equal(scopeTarget('finance', facts({ permissions: ['finance_accounts:read'], features: [] })), null)
  assert.equal(scopeTarget('finance', facts({ permissions: [], features: ['finance'] })), null)
})

test('finance tabs follow finance permissions and owner/admin reminder gate', async () => {
  const shell = { id: 1, features: ['finance'], permissions: ['finance_accounts:read'], role: 'owner' }
  const renderTabs = (factsOptions) => renderWithShell(
    createElement(SettingsTabs, { workspaceId: '1', scope: 'finance', facts: facts(factsOptions), navLabel: 'Finance' }),
    '/workspaces/1/settings/stripe',
    shell,
  )
  const owner = await renderTabs({ role: 'owner', permissions: ['finance_accounts:read'], features: ['finance'] })
  assert.match(owner, /href="\/workspaces\/1\/settings\/stripe"/)
  assert.match(owner, /href="\/workspaces\/1\/settings\/receivable-reminders"/)
  const admin = await renderTabs({ role: 'admin', permissions: ['finance_accounts:read'], features: ['finance'] })
  assert.match(admin, /href="\/workspaces\/1\/settings\/stripe"/)
  assert.match(admin, /href="\/workspaces\/1\/settings\/receivable-reminders"/)
  const member = await renderTabs({ role: 'member', permissions: ['finance_accounts:read'], features: ['finance'] })
  assert.equal(member, '')
  const webhooksOnly = await renderTabs({ role: 'owner', permissions: ['webhooks:manage'], features: ['finance'] })
  assert.equal(webhooksOnly, '')
  const noFeature = await renderTabs({ role: 'owner', permissions: ['finance_accounts:read'], features: [] })
  assert.equal(noFeature, '')
})

test('finance hub renders back link, heading, job, and visible pages', async () => {
  const owner = { id: 1, features: ['finance'], permissions: ['finance_accounts:read'], role: 'owner' }
  const html = await renderWithShell(createElement(FinanceSettingsHub, { workspaceId: '1' }), '/workspaces/1/settings/finance', owner)
  assert.match(html, /href="\/workspaces\/1\/finance\/accounts"/)
  assert.match(html, />Finance</)
  assert.match(html, /Stripe connections and overdue receivable reminders\./)
  assert.match(html, /href="\/workspaces\/1\/settings\/stripe"/)
  assert.match(html, /href="\/workspaces\/1\/settings\/receivable-reminders"/)
  assert.doesNotMatch(html, /Finance settings pages/)

  const member = { ...owner, role: 'member' }
  const memberHtml = await renderWithShell(createElement(FinanceSettingsHub, { workspaceId: '1' }), '/workspaces/1/settings/finance', member)
  assert.doesNotMatch(memberHtml, /href="\/workspaces\/1\/settings\/stripe"/)
  assert.doesNotMatch(memberHtml, /href="\/workspaces\/1\/settings\/receivable-reminders"/)

  const empty = { ...owner, permissions: [] }
  const emptyHtml = await renderWithShell(createElement(FinanceSettingsHub, { workspaceId: '1' }), '/workspaces/1/settings/finance', empty)
  assert.match(emptyHtml, /No finance settings are available/)
  assert.doesNotMatch(emptyHtml, /href="\/workspaces\/1\/settings\/stripe"/)
})

test('finance feature settings link renders the hub only when permitted', async () => {
  const owner = { id: 1, features: ['finance'], permissions: ['finance_accounts:read'], role: 'owner' }
  const html = await renderWithShell(createElement(FeatureSettingsLink, { workspaceId: '1', scope: 'finance' }), '/workspaces/1/finance/accounts', owner)
  assert.match(html, /href="\/workspaces\/1\/settings\/finance"/)
  assert.match(html, />Finance</)
  const hidden = await renderWithShell(createElement(FeatureSettingsLink, { workspaceId: '1', scope: 'finance' }), '/workspaces/1/finance/accounts', { ...owner, permissions: [] })
  assert.equal(hidden, '')
  const noFeature = await renderWithShell(createElement(FeatureSettingsLink, { workspaceId: '1', scope: 'finance' }), '/workspaces/1/finance/accounts', { ...owner, features: [] })
  assert.equal(noFeature, '')
})

test('files scope is a single leaf target and excludes the hidden download', async () => {
  const scope = settingsScopeById.files
  assert.equal(scope.path, '/workspaces/$workspaceId/settings/files/export')
  assert.equal(scope.feature, 'files')
  assert.equal(scope.label.en, 'Files')
  assert.equal(scope.label.es, 'Archivos')
  assert.equal(scope.order, 50)
  assert.equal(scope.icon, 'files')
  assert.ok(scope.job?.en.length > 0)

  const permitted = facts({ permissions: ['exports:create'], features: ['files'] })
  assert.equal(scopeTarget('files', permitted), '/workspaces/$workspaceId/settings/files/export')
  assert.equal(scopeTarget('files', facts({ permissions: [], features: ['files'] })), null)
  assert.equal(scopeTarget('files', facts({ permissions: ['exports:create'], features: [] })), null)
  assert.deepEqual(visiblePages(permitted, 'files').map((page) => page.id), ['filesExport'])

  const download = settingsPageById.filesExportDownload
  assert.equal(download.hidden, true)
  assert.equal(download.scope, 'files')
  assert.equal(isGateVisible(download.gate, permitted), true)
  assert.equal(isGateVisible(settingsPageById.filesExport.gate, facts({ permissions: [], features: ['files'] })), false)
  assert.equal(isGateVisible(settingsPageById.filesExport.gate, facts({ permissions: ['exports:create'], features: [] })), false)
  assert.equal(activeSettings('/workspaces/1/settings/files/export/file-1/download').page?.id, 'filesExport')
  assert.equal(activeSettings('/workspaces/1/settings/files/export/file-1/download').scope, 'files')

  const shell = { id: 1, features: ['files'], permissions: ['exports:create'], role: 'owner' }
  const nav = await renderWithShell(createElement(SettingsNav, { workspaceId: '1' }), '/workspaces/1/settings/files/export', shell)
  assert.match(nav, /href="\/workspaces\/1\/settings\/files\/export"/)
  assert.doesNotMatch(nav, /\/settings\/files\/export\/\$fileId\/download/)
  assert.doesNotMatch(nav, /filesExportDownload/)

  const tabs = await renderWithShell(
    createElement(SettingsTabs, { workspaceId: '1', scope: 'files', facts: permitted, navLabel: 'Files' }),
    '/workspaces/1/settings/files/export',
    shell,
  )
  assert.equal(tabs, '')
})

test('files feature settings link renders the leaf page only when permitted', async () => {
  const owner = { id: 1, features: ['files'], permissions: ['exports:create'], role: 'owner' }
  const html = await renderWithShell(createElement(FeatureSettingsLink, { workspaceId: '1', scope: 'files' }), '/workspaces/1/files', owner)
  assert.match(html, /href="\/workspaces\/1\/settings\/files\/export"/)
  assert.match(html, />Files</)

  const noPermission = await renderWithShell(createElement(FeatureSettingsLink, { workspaceId: '1', scope: 'files' }), '/workspaces/1/files', { ...owner, permissions: [] })
  assert.equal(noPermission, '')
  const noFeature = await renderWithShell(createElement(FeatureSettingsLink, { workspaceId: '1', scope: 'files' }), '/workspaces/1/files', { ...owner, features: [] })
  assert.equal(noFeature, '')
  const wrongWorkspace = await renderWithShell(createElement(FeatureSettingsLink, { workspaceId: '2', scope: 'files' }), '/workspaces/1/files', owner)
  assert.equal(wrongWorkspace, '')
})

test('ai scope is a single owner-only leaf target and hides the feature link from non-owners', async () => {
  const scope = settingsScopeById.ai
  assert.equal(scope.path, '/workspaces/$workspaceId/settings/ai')
  assert.equal(scope.feature, 'ai')
  assert.equal(scope.icon, 'ai')
  assert.equal(scope.order, 60)
  assert.equal(scope.label.en, 'AI assistant')
  assert.equal(scope.label.es, 'Asistente de IA')
  assert.ok(scope.job?.en.length > 0)
  assert.equal(aiScope.feature, 'ai')
  assert.equal(settingsScopeForPath('/workspaces/1/settings/ai')?.id, 'ai')

  const page = settingsPageById.ai
  assert.equal(page.scope, 'ai')
  assert.equal(page.path, '/workspaces/$workspaceId/settings/ai')
  assert.deepEqual(aiSettings.gate, { feature: 'ai', roles: ['owner'] })
  assert.deepEqual(page.gate, { feature: 'ai', roles: ['owner'] })

  const owner = facts({ role: 'owner', features: ['ai'] })
  assert.equal(scopeTarget('ai', owner), '/workspaces/$workspaceId/settings/ai')
  assert.deepEqual(visiblePages(owner, 'ai').map((item) => item.id), ['ai'])
  assert.equal(isGateVisible(page.gate, owner), true)
  assert.equal(scopeTarget('ai', facts({ role: 'admin', features: ['ai'] })), null)
  assert.equal(scopeTarget('ai', facts({ role: 'member', features: ['ai'] })), null)
  assert.equal(scopeTarget('ai', facts({ role: 'owner', features: [] })), null)
  assert.equal(isGateVisible(page.gate, facts({ role: 'admin', features: ['ai'] })), false)
  assert.equal(isGateVisible(page.gate, facts({ role: 'member', features: ['ai'] })), false)
  assert.equal(isGateVisible(page.gate, facts({ role: 'owner', features: [] })), false)
  assert.deepEqual(visiblePages(facts({ role: 'member', features: ['ai'] }), 'ai'), [])

  const shellOwner = { id: 1, features: ['ai'], permissions: [], role: 'owner' }
  const html = await renderWithShell(createElement(FeatureSettingsLink, { workspaceId: '1', scope: 'ai' }), '/workspaces/1/conversations', shellOwner)
  assert.match(html, /href="\/workspaces\/1\/settings\/ai"/)
  assert.match(html, />AI assistant</)
  for (const nonOwner of ['admin', 'member']) {
    const hidden = await renderWithShell(createElement(FeatureSettingsLink, { workspaceId: '1', scope: 'ai' }), '/workspaces/1/conversations', { ...shellOwner, role: nonOwner })
    assert.equal(hidden, '')
  }
  const noFeature = await renderWithShell(createElement(FeatureSettingsLink, { workspaceId: '1', scope: 'ai' }), '/workspaces/1/conversations', { ...shellOwner, features: [] })
  assert.equal(noFeature, '')
  const wrongWorkspace = await renderWithShell(createElement(FeatureSettingsLink, { workspaceId: '2', scope: 'ai' }), '/workspaces/1/conversations', shellOwner)
  assert.equal(wrongWorkspace, '')
})
