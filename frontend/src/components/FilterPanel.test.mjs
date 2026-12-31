import { expect, test } from 'bun:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { AppliedFilterSummary } from './FilterPanel'

test('each applied condition has its own named removal link, even at the limit plus archive scope', () => {
  const labels = { filters: 'Filters', removeFilter: 'Remove', clearFilters: 'Clear filters' }
  for (const count of [19, 20, 21]) {
    const items = Array.from({ length: count }, (_, i) => ({
      field: 'Name', operator: 'contains', value: String(i), href: '/clients?remove=' + i,
    }))
    const html = renderToStaticMarkup(createElement(AppliedFilterSummary, { labels, items, clearHref: '/clients?q=Ada' }))
    expect(html.match(/<li /g)).toHaveLength(count)
    for (const item of items) {
      expect(html).toContain(`href="${item.href}" aria-label="Remove: Name contains ${item.value}"`)
    }
    expect(html).toContain('href="/clients?q=Ada"')
  }
})

test('router links receive the removal name and clear action', () => {
  const link = href => props => createElement('a', { href, ...props })
  const html = renderToStaticMarkup(createElement(AppliedFilterSummary, {
    labels: { filters: 'Filters', removeFilter: 'Remove', clearFilters: 'Clear filters' },
    items: [{ field: 'Client', operator: 'is', value: 'Ada', href: link('/transactions?q=train') }],
    clearHref: link('/transactions'),
  }))
  expect(html).toContain('href="/transactions?q=train" aria-label="Remove: Client is Ada"')
  expect(html).toContain('>×</a>')
  expect(html).toContain('href="/transactions"')
  expect(html).toContain('>Clear filters</a>')
})
