import { expect, test } from 'bun:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { Sparkline } from './charts'

function trend(data) {
  return renderToStaticMarkup(createElement(Sparkline, { data, label: 'Balance', emptyLabel: 'No data' }))
}

test('a single reading is a point, including negative and zero values', () => {
  for (const value of [-4, 0, 7]) {
    const html = trend([value])
    expect(html).toContain('Balance: ' + value)
    expect(html).toContain('<rect')
    expect(html).not.toContain('<path')
    expect(html).not.toContain('NaN')
  }
})

test('missing readings break the line without hiding adjacent values', () => {
  expect(trend([NaN, Infinity])).toContain('No data')
  const html = trend([1, 2, NaN, 3])
  expect(html.match(/<rect/g)).toHaveLength(3)
  expect(html.match(/ L/g)).toHaveLength(1)
})
