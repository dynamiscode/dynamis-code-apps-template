import { expect, test } from 'bun:test'
import { createElement } from 'react'
import { renderToPipeableStream } from 'react-dom/server'
import { PassThrough } from 'node:stream'
import { defer } from '@tanstack/react-router'
import { DeferredSection } from './DeferredSection.tsx'

function streamComponent(element) {
  const chunks = []
  let html = ''
  const errors = []
  const out = new PassThrough()
  out.on('data', (chunk) => {
    const text = chunk.toString()
    chunks.push(text)
    html += text
  })
  const done = new Promise((resolve, reject) => {
    out.on('end', () => resolve({ html, chunks, errors }))
    out.on('error', reject)
  })
  const stream = renderToPipeableStream(element, {
    onShellReady() { stream.pipe(out) },
    onError(error) { errors.push(String(error)) },
    onShellError(error) { reject(error) },
  })
  return { done, getHtml: () => html, errors }
}

async function waitFor(check, message) {
  for (let i = 0; i < 200; i += 1) {
    if (check()) return
    await new Promise((resolve) => setTimeout(resolve, 5))
  }
  throw new Error(message)
}

test('streams critical content and accessible fallback before deferred data resolves', async () => {
  let resolveBookings
  const bookings = defer(new Promise((resolve) => { resolveBookings = resolve }))
  const { done, getHtml } = streamComponent(createElement('div', null,
    createElement('h1', null, 'Critical client detail'),
    createElement(DeferredSection, {
      promise: bookings,
      loadingLabel: 'Loading bookings',
      errorMessage: 'Bookings could not be loaded.',
      retryLabel: 'Try again',
      retry: () => Promise.resolve({ status: 'ok', data: { bookings: [], hasNext: false } }),
    }, (result) => createElement('p', null, `Bookings ready: ${result.data.bookings.length}`)),
  ))

  await waitFor(() => getHtml().includes('Loading bookings'), 'fallback was not streamed with the shell')
  const shell = getHtml()
  expect(shell).toContain('Critical client detail')
  expect(shell).toContain('role="status"')
  expect(shell).toContain('aria-busy="true"')
  expect(shell).not.toContain('Bookings ready')

  resolveBookings({ status: 'ok', data: { bookings: [1, 2], hasNext: false } })
  const result = await done
  expect(result.html).toContain('Bookings ready: 2')
})

test('deferred rejection keeps the shell and fallback streamed for local client recovery', async () => {
  let rejectBookings
  const bookings = defer(new Promise((_, reject) => { rejectBookings = reject }))
  const { done, getHtml, errors } = streamComponent(createElement('div', null,
    createElement('h1', null, 'Critical client detail'),
    createElement(DeferredSection, {
      promise: bookings,
      loadingLabel: 'Loading bookings',
      errorMessage: 'Bookings could not be loaded.',
      retryLabel: 'Try again',
      retry: () => Promise.resolve({ status: 'ok', data: { bookings: [], hasNext: false } }),
    }, () => createElement('p', null, 'Bookings ready')),
  ))

  await waitFor(() => getHtml().includes('Loading bookings'), 'fallback was not streamed with the shell')
  rejectBookings(new Error('bookings failed'))
  const result = await done
  expect(result.html).toContain('Critical client detail')
  expect(result.html).toContain('Loading bookings')
  expect(errors).toContain('Error: bookings failed')
})

test('renders resolved deferred data without a pending fallback', async () => {
  const bookings = defer(Promise.resolve({ status: 'ok', data: { bookings: ['one'], hasNext: false } }))
  await bookings
  const { done } = streamComponent(createElement(DeferredSection, {
    promise: bookings,
    loadingLabel: 'Loading bookings',
    errorMessage: 'Bookings could not be loaded.',
    retryLabel: 'Try again',
  }, (result) => createElement('p', null, `Bookings ready: ${result.data.bookings.length}`)))
  const result = await done
  expect(result.html).toContain('Bookings ready: 1')
  expect(result.html).not.toContain('Loading bookings')
})
