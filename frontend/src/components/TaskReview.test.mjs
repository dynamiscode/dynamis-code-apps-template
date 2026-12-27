import { expect, test } from 'bun:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { ReviewActions, ReviewDetails } from './TaskReview'

test('catalog and finance summaries preserve zero, repeated labels and missing values', () => {
  const html = renderToStaticMarkup(createElement(ReviewDetails, {
    rows: [['USD', 0], { label: 'USD', value: '42' }, ['Note', '']],
  }))
  expect(html).toContain('<dd>0</dd>')
  expect(html).toContain('<dd>42</dd>')
  expect(html).toContain('<dd>—</dd>')
  expect(renderToStaticMarkup(createElement(ReviewDetails, { rows: [] }))).toBe('')
})

test('busy reviews block both operations and retain caller-specific verbs', () => {
  const html = renderToStaticMarkup(createElement(ReviewActions, {
    busy: true, confirmLabel: 'Confirmar compra', editLabel: 'Editar', confirmValue: 'purchase-confirm',
    onEdit() {}, onConfirm() {},
  }))
  expect(html.match(/ disabled=/g)).toHaveLength(2)
  expect(html).toContain('Confirmar compra')
  expect(html).toContain('purchase-confirm')
})
