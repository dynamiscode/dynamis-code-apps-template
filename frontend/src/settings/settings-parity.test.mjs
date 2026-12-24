import assert from 'node:assert/strict'
import { test } from 'node:test'
import { isGateVisible } from './facts.ts'
import { settingsPages } from '../settings-manifest.gen.ts'

// Frozen copy of GROUPS from the legacy settings catalog at 6202a70f
// (frontend/src/lib/settings-catalog.ts). Manifest visibility must stay
// equivalent to these gates across permissions, features, and roles.
const LEGACY_SECTIONS = Object.freeze([
  { key: 'general', to: '/workspaces/$workspaceId/settings/general', permissions: ['workspace:read', 'workspace:update'] },
  { key: 'currencies', to: '/workspaces/$workspaceId/settings/currencies', permissions: ['currencies:read', 'currencies:update'] },
  { key: 'engagementStages', to: '/workspaces/$workspaceId/settings/engagement-stages', permissions: ['engagement_stages:read'] },
  { key: 'clientFields', to: '/workspaces/$workspaceId/settings/client-fields', permissions: ['client_fields:read', 'client_fields:create'], feature: 'clients' },
  { key: 'intake', to: '/workspaces/$workspaceId/settings/intake', permissions: ['public_intake:manage'], feature: 'clients' },
  { key: 'replySources', to: '/workspaces/$workspaceId/settings/reply-sources', permissions: ['workspace:update'], roles: ['owner', 'admin'], feature: 'clients' },
  { key: 'members', to: '/workspaces/$workspaceId/settings/members', permissions: ['members:read', 'members:delete'] },
  { key: 'invitations', to: '/workspaces/$workspaceId/settings/invitations', permissions: ['invitations:read', 'invitations:create', 'invitations:resend', 'invitations:delete'] },
  { key: 'roles', to: '/workspaces/$workspaceId/settings/roles', permissions: ['roles:read', 'roles:create', 'roles:update', 'roles:delete', 'roles:assign'] },
  { key: 'email', to: '/workspaces/$workspaceId/settings/email', permissions: ['workspace_email:read', 'workspace_email:update'] },
  { key: 'ai', to: '/workspaces/$workspaceId/settings/ai', feature: 'ai', roles: ['owner'] },
  { key: 'intakeEmailAuthority', to: '/workspaces/$workspaceId/settings/authorities/intake-email', permissions: ['workspace_email:update'] },
  { key: 'reminderAuthority', to: '/workspaces/$workspaceId/settings/authorities/reminders', permissions: ['workspace:update'] },
  { key: 'webhooks', to: '/workspaces/$workspaceId/settings/webhooks', permissions: ['webhooks:read', 'webhooks:create', 'webhooks:delete', 'webhooks:rotate'] },
  { key: 'stripe', to: '/workspaces/$workspaceId/settings/stripe', permissions: ['finance_accounts:read', 'webhooks:manage'], feature: 'finance' },
  { key: 'receivableReminders', to: '/workspaces/$workspaceId/settings/receivable-reminders', permissions: ['finance_accounts:read', 'finance_accounts:update'], roles: ['owner', 'admin'], feature: 'finance' },
  { key: 'provisioning', to: '/workspaces/$workspaceId/settings/provisioning', permissions: ['provisioning:manage'] },
  { key: 'tokens', to: '/workspaces/$workspaceId/settings/tokens', always: true },
  { key: 'memberTokens', to: '/workspaces/$workspaceId/settings/member-tokens', permissions: ['member_tokens:manage_others'] },
  { key: 'transactionSettings', to: '/workspaces/$workspaceId/settings/transactions', permissions: ['payment_methods:read', 'payment_methods:create', 'payment_methods:update', 'expense_categories:read', 'expense_categories:create', 'expense_categories:update', 'expense_categories:archive'], feature: 'transactions' },
  { key: 'expenseCategories', to: '/workspaces/$workspaceId/settings/transactions/categories', permissions: ['expense_categories:read', 'expense_categories:create'], feature: 'transactions' },
  { key: 'paymentMethods', to: '/workspaces/$workspaceId/settings/transactions/payment-methods', permissions: ['payment_methods:read', 'payment_methods:create'], feature: 'transactions' },
  { key: 'export', to: '/workspaces/$workspaceId/settings/export', permissions: ['exports:create'] },
  { key: 'filesExport', to: '/workspaces/$workspaceId/settings/files/export', permissions: ['exports:create'], feature: 'files' },
  { key: 'audit', to: '/workspaces/$workspaceId/settings/audit', permissions: ['audit:read'] },
  { key: 'ownership', to: '/workspaces/$workspaceId/settings/ownership', permissions: ['ownership:transfer'] },
  { key: 'managedWorkspaces', to: '/workspaces/$workspaceId/settings/managed-workspaces', permissions: ['invitations:read'], roles: ['owner', 'admin'] },
  { key: 'deletion', to: '/workspaces/$workspaceId/settings/deletion', roles: ['owner'] },
])

// Intentional correction: the legacy catalog showed engagement stages without
// the clients feature gate. The plan requires feature: clients plus the
// engagement_stages:read permission, matching Clients scope ownership.
const CORRECTED_FEATURES = Object.freeze({
  '/workspaces/$workspaceId/settings/engagement-stages': 'clients',
})

function legacyVisible(section, facts) {
  if (section.always) return true
  if (section.feature && !facts.hasFeature(section.feature)) return false
  if (section.roles && !section.roles.includes(facts.role)) return false
  return section.permissions?.some((permission) => facts.permissions.has(permission)) ?? true
}

function expectedSection(section) {
  const feature = CORRECTED_FEATURES[section.to]
  return feature ? { ...section, feature } : section
}

function manifestGate(section) {
  const gate = {}
  if (section.always !== undefined) gate.always = section.always
  if (section.feature !== undefined) gate.feature = section.feature
  if (section.roles !== undefined) gate.roles = section.roles
  if (section.permissions !== undefined) gate.anyPermissions = section.permissions
  return gate
}

function facts({ permissions = [], features = [], role = 'owner' } = {}) {
  const activeFeatures = new Set(features)
  return {
    permissions: new Set(permissions),
    hasFeature: (feature) => activeFeatures.has(feature),
    role,
  }
}

test('every legacy catalog section has a manifest page', () => {
  const pageByPath = new Map(settingsPages.map((page) => [page.path, page]))
  for (const section of LEGACY_SECTIONS) {
    const page = pageByPath.get(section.to)
    assert.ok(page, `legacy section ${section.key} (${section.to}) has no manifest page`)
  }
  assert.equal(new Set(LEGACY_SECTIONS.map((section) => section.to)).size, LEGACY_SECTIONS.length)
})

test('manifest gates match the legacy catalog gates, including the engagement-stages correction', () => {
  const pageByPath = new Map(settingsPages.map((page) => [page.path, page]))
  for (const section of LEGACY_SECTIONS) {
    const page = pageByPath.get(section.to)
    assert.ok(page, `missing manifest page for ${section.key}`)
    const corrected = expectedSection(section)
    assert.deepEqual(page.gate, manifestGate(corrected))
  }

  const legacyStages = LEGACY_SECTIONS.find((section) => section.key === 'engagementStages')
  const stagesPage = pageByPath.get(legacyStages.to)
  assert.equal(legacyStages.feature, undefined)
  assert.equal(stagesPage.gate?.feature, 'clients')
  assert.equal(
    legacyVisible(legacyStages, facts({ permissions: ['engagement_stages:read'], features: [] })),
    true,
  )
  assert.equal(
    isGateVisible(stagesPage.gate, facts({ permissions: ['engagement_stages:read'], features: [] })),
    false,
  )
})

test('manifest visibility is equivalent to the legacy catalog across a permissions/features/roles matrix', () => {
  const allPermissions = [...new Set(LEGACY_SECTIONS.flatMap((section) => section.permissions ?? []))]
  const permissionCases = [[], [...allPermissions], ...allPermissions.map((permission) => [permission])]
  const features = ['clients', 'transactions', 'files', 'ai', 'finance']
  const featureCases = [[...features], [], ...features.map((feature) => [feature])]
  const roles = ['owner', 'admin', 'member', 'viewer']
  const pageByPath = new Map(settingsPages.map((page) => [page.path, page]))

  for (const section of LEGACY_SECTIONS) {
    const page = pageByPath.get(section.to)
    assert.ok(page, `missing manifest page for ${section.key}`)
    const corrected = expectedSection(section)
    for (const permissions of permissionCases) {
      for (const activeFeatures of featureCases) {
        for (const role of roles) {
          const current = facts({ permissions, features: activeFeatures, role })
          assert.equal(
            isGateVisible(page.gate, current),
            legacyVisible(corrected, current),
            `${section.key} diverged for permissions=${permissions} features=${activeFeatures} role=${role}`,
          )
        }
      }
    }
  }
})
