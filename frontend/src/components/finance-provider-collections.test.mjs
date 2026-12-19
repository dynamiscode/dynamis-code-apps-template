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
