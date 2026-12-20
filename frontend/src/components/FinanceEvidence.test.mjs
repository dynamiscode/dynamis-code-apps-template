import { expect, test } from 'bun:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { FinanceEvidence } from './FinanceEvidence.tsx'

const render = props => renderToStaticMarkup(createElement(FinanceEvidence, { workspaceId: '8', locale: 'en', ...props }))

test('authorized evidence links to its file and labels a text reference as unverified', () => {
  const html = render({
    reference: 'Statement 42 <synthetic>',
    evidenceFileId: 'file/1',
    evidenceAvailable: true,
    file: { originalName: 'statement.txt', detectedMime: 'text/plain', size: 12 },
  })
  expect(html).toContain('href="/workspaces/8/files/file%2F1"')
  expect(html).toContain('View supporting document')
  expect(html).toContain('statement.txt')
  expect(html).toContain('12 bytes')
  expect(html).toContain('Statement 42 &lt;synthetic&gt;')
  expect(html).toContain('A text reference does not verify the original document.')
  expect(html).not.toContain('<synthetic>')
})

test('missing and unavailable supporting documents are explicit and hide metadata', () => {
  const missing = render({ reference: 'Text only' })
  expect(missing).toContain('No supporting document is linked.')
  expect(missing).toContain('Text only')
  expect(missing).toContain('A text reference does not verify the original document.')
  expect(missing).not.toContain('/files/')

  const unavailable = render({
    reference: 'Text only',
    evidenceFileId: 'should-not-render',
    evidenceAvailable: false,
    file: { originalName: 'secret.txt', size: 99 },
  })
  expect(unavailable).toContain('The linked evidence file is no longer available.')
  expect(unavailable).toContain('role="status"')
  expect(unavailable).not.toContain('/files/')
  expect(unavailable).not.toContain('secret.txt')
  expect(unavailable).not.toContain('99 bytes')
})

test('spanish evidence state keeps the same contract', () => {
  const html = render({ locale: 'es', reference: 'Referencia', evidenceAvailable: false })
  expect(html).toContain('Respaldo documental')
  expect(html).toContain('El archivo de evidencia vinculado ya no está disponible.')
  expect(html).toContain('Una referencia de texto no verifica el documento original.')
})
