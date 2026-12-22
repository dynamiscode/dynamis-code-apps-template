import { expect, test } from 'bun:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { ProviderCollectionsSection } from './finance-provider-collections.tsx'

test('settlement choices present each formatted amount once and retain usable labels', () => {
  const collection = { id: '1', receivableId: '2', amount: 'USD 40.00', amountMinor: '4000', currency: 'USD', collectedOn: '2020-01-03', provider: 'manual', providerReference: 'SYN-A', providerAccount: '', providerEnvironment: '', providerObjectType: '', reason: '', settlementId: null, createdAt: '' }
  const pending = { collections: [collection], canIdentify: true, canSettle: true, nextCursor: '' }
  const html = renderToStaticMarkup(createElement(ProviderCollectionsSection, {
    history: pending, pending, categories: [], canReadStripe: false, csrf: 'test', operationKey: 'test', locale: 'en', currency: 'USD', workspaceId: '1', mode: 'settle',
    account: { id: '3', name: 'Synthetic bank', currency: 'USD', archived: false }, identifyHref: '/identify', settleHref: '/settle', returnHref: '/return',
  }))
  expect(html).toContain('USD 40.00')
  expect(html).not.toContain('USD 40.00 USD')
  expect(html).toContain('Synthetic bank (USD)')
  expect(html).toContain('name="collectionIds"')
  expect(html).toContain('name="amount"')
  expect(html).toContain('Review settlement')
})

test('collection evidence, fees, reversals and context links stay authorized and explicit', () => {
  const collection = {
    id: '1', receivableId: '2', amount: 'USD 40.00', amountMinor: '4000', currency: 'USD', collectedOn: '2020-01-03',
    provider: 'manual', providerReference: 'SYN-A', providerAccount: '', providerEnvironment: '', providerObjectType: '',
    reason: '', settlementId: '9', reconciliationRequired: false, createdAt: '',
    attestations: [{ id: '7', amount: 'USD 40.00', currency: 'USD', evidenceReference: 'Statement 42', reason: 'Reviewed', fileId: 'file1', evidenceAvailable: true, file: { originalName: 'statement.txt', detectedMime: 'text/plain', size: 12 }, createdAt: '2020-01-04' }],
    refunds: [{ id: '8', amount: 'USD 5.00', currency: 'USD', effectiveOn: '2020-01-05', reference: 'REV-1', reason: 'Returned', accountId: 'acct1', movementId: 'mv1', createdAt: '2020-01-05' }],
  }
  const history = { collections: [collection], canIdentify: true, canSettle: true, nextCursor: '' }
  const html = renderToStaticMarkup(createElement(ProviderCollectionsSection, {
    history, pending: null, categories: [], canReadStripe: false, csrf: 'test', operationKey: 'test', locale: 'en', currency: 'USD', workspaceId: '1',
    identifyHref: '/identify', settleHref: '/settle', returnHref: '/return', positionAsOf: '2026-12-01',
  }))
  expect(html).toContain('href="/workspaces/1/finance/settlements/9?positionAsOf=2026-12-01"')
  expect(html).toContain('href="/workspaces/1/finance/settlements/9?positionAsOf=2026-12-01#fees"')
  expect(html).toContain('href="/workspaces/1/files/file1"')
  expect(html).toContain('statement.txt')
  expect(html).toContain('Statement 42')
  expect(html).toContain('A text reference does not verify the original document.')
  expect(html).toContain('REV-1')
  expect(html).toContain('href="/workspaces/1/finance/accounts/acct1?positionAsOf=2026-12-01#movement-mv1"')
})

test('collection without evidence and unavailable file hide metadata', () => {
  const base = { id: '1', receivableId: '2', amount: 'USD 40.00', amountMinor: '4000', currency: 'USD', collectedOn: '2020-01-03', provider: 'manual', providerReference: 'SYN-A', providerAccount: '', providerEnvironment: '', providerObjectType: '', reason: '', settlementId: null, reconciliationRequired: false, createdAt: '' }
  const missing = renderToStaticMarkup(createElement(ProviderCollectionsSection, {
    history: { collections: [base], canIdentify: false, canSettle: false, nextCursor: '' }, pending: null, categories: [], canReadStripe: false, csrf: undefined, operationKey: 'test', locale: 'en', currency: 'USD', workspaceId: '1', identifyHref: '/identify', settleHref: '/settle', returnHref: '/return',
  }))
  expect(missing).toContain('No supporting document is linked.')
  expect(missing).toContain('SYN-A')
  const unavailable = renderToStaticMarkup(createElement(ProviderCollectionsSection, {
    history: { collections: [{ ...base, attestations: [{ id: '7', amount: 'USD 40.00', currency: 'USD', evidenceReference: 'Statement 42', reason: 'Reviewed', evidenceAvailable: false, createdAt: '2020-01-04' }] }], canIdentify: false, canSettle: false, nextCursor: '' }, pending: null, categories: [], canReadStripe: false, csrf: undefined, operationKey: 'test', locale: 'en', currency: 'USD', workspaceId: '1', identifyHref: '/identify', settleHref: '/settle', returnHref: '/return',
  }))
  expect(unavailable).toContain('The linked evidence file is no longer available.')
  expect(unavailable).not.toContain('/files/')
})
