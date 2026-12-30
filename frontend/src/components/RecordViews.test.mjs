import { expect, test } from 'bun:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { RecordViews } from './RecordViews'

test('compact records pair names and values and preserve access to full actions', () => {
  const records = [
    {
      name: 'Taxi & Bus', href: '/transactions?q=Taxi&details=1', context: 'Hoy · Anulada', value: '− USD 25.01', voided: true,
      selection: createElement('input', { type: 'checkbox', defaultChecked: true }),
    },
    { name: 'Venta', href: '/transactions?details=2', context: 'Ayer', value: '+ USD 25' },
  ]
  const markup = renderToStaticMarkup(createElement(RecordViews, { locale: 'es', records }, 'Full actions'))
  const links = markup.match(/<a .*?<\/a>/g)
  expect(links).toHaveLength(2)
  expect(links[0]).toContain('?q=Taxi&amp;details=1')
  expect(links[0]).toContain('Taxi &amp; Bus')
  expect(links[0]).toContain('− USD 25.01')
  expect(links[0]).not.toContain('checkbox')
  expect(markup).toMatch(/<input type="checkbox" checked=""\/><\/label><a /)
  expect(links[0]).toContain('line-through')
  expect(links[1]).not.toContain('line-through')
  expect(links[1]).toContain('+ USD 25')
  expect(markup).toContain('>Tabla completa</button>')
  expect(markup).toContain('Full actions')
})

test('equal amounts retain ordered identity without separators for absent fields', () => {
  const records = [
    { href: '/transactions?details=7', context: ['Hoy', 'Ana', 'Anulado', '#7'], voided: true },
    { href: '/transactions?details=8', context: ['Ayer', '', 'No anulado', '#8'] },
    { href: '/transactions?details=9', context: [] },
  ].map(record => ({ ...record, name: 'Taxi', value: '− USD 25' }))
  const markup = renderToStaticMarkup(createElement(RecordViews, { locale: 'es', records }))
  const links = markup.match(/<a .*?<\/a>/g)
  expect(links[0]).toContain('Hoy · Ana · Anulado · #7')
  expect(links[1]).toContain('Ayer · No anulado · #8')
  expect(links[2]).not.toContain('text-muted-foreground')
})

test('compact file selection and actions are separate from the preview link', () => {
  const record = {
    href: '/files/7', name: 'Report.txt', context: 'text/plain', value: '13 bytes',
    selection: createElement('input', { type: 'checkbox', 'aria-label': 'Select Report.txt', defaultChecked: true }),
    actions: createElement('button', { 'aria-label': 'More actions: Report.txt' }),
  }
  const markup = renderToStaticMarkup(createElement(RecordViews, { locale: 'en', records: [record] }))
  const [before, link, after] = markup.split(/(<a .*?<\/a>)/)
  expect(before).toContain('Select Report.txt')
  expect(link).toContain('href="/files/7"')
  expect(link).toContain('Report.txt')
  expect(after).toContain('More actions: Report.txt')
})
