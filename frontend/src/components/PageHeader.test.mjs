import { expect, test } from 'bun:test'
import { createElement as h } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { PageHeader } from './PageHeader'

test('list controls follow the primary action and precede totals in reading order', () => {
  const markup = renderToStaticMarkup(h(PageHeader, {
    title: 'Movimientos',
    actions: h('button', { type: 'button' }, 'Retomar borrador'),
    toolbar: h('form', { method: 'get' }, h('input', { type: 'search', name: 'q' })),
    stats: 'Totales',
  }))
  expect(markup).toMatch(/<h1[^>]*>Movimientos<\/h1>.*Retomar borrador<\/button>.*<form.*name="q".*<\/form>.*Totales/)
})
