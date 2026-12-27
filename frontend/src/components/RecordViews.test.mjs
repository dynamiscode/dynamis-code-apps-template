import { expect, test } from 'bun:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { RecordViews } from './RecordViews'

test('compact records pair names and values and preserve access to full actions', () => {
  const records = [
    { name: 'Taxi & Bus', href: '/transactions?q=Taxi&details=1', context: 'Hoy · Anulada', value: '− USD 25', voided: true },
    { name: 'Venta', href: '/transactions?details=2', context: 'Ayer', value: '+ USD 25' },
  ]
  const markup = renderToStaticMarkup(createElement(RecordViews, { locale: 'es', records }, 'Full actions'))
  const links = markup.match(/<a .*?<\/a>/g)
  expect(links).toHaveLength(2)
  expect(links[0]).toContain('?q=Taxi&amp;details=1')
  expect(links[0]).toContain('Taxi &amp; Bus')
  expect(links[0]).toContain('− USD 25')
  expect(links[0]).toContain('line-through')
  expect(links[1]).not.toContain('line-through')
  expect(links[1]).toContain('+ USD 25')
  expect(markup).toContain('Tabla completa')
  expect(markup).toContain('Full actions')
})
