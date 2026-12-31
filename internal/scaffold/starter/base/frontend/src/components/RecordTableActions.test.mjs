import assert from 'node:assert/strict'
import { mkdtempSync, rmSync } from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { launchBrowser, VIEWPORT } from '../../../scripts/browser-utils.mjs'

const frontend = fileURLToPath(new URL('../../', import.meta.url))
const component = fileURLToPath(new URL('./RecordTableActions.tsx', import.meta.url))
const selection = fileURLToPath(new URL('../lib/use-page-selection.ts', import.meta.url))
const recordActions = fileURLToPath(new URL('../lib/record-actions.tsx', import.meta.url))

test('shared row actions render contract provenance, destructive styling and selection actions', async () => {
  const cacheDir = mkdtempSync(path.join(os.tmpdir(), 'record-actions-vite-'))
  const server = await createServer({
    configFile: false,
    root: frontend,
    cacheDir,
    optimizeDeps: {
      include: ['react', 'react-dom/client', '@ui-sdk/react/menu', 'lucide-react', 'class-variance-authority', 'clsx', 'tailwind-merge'],
    },
    server: { host: '127.0.0.1', port: 0, fs: { allow: [fileURLToPath(new URL('../../../', import.meta.url))] } },
    plugins: [tailwindcss(), react({ fastRefresh: false }), {
      name: 'record-actions-fixture',
      enforce: 'pre',
      resolveId(id, importer) {
        if (id === '../lib/locale' && importer === component) return '\0mock-locale'
        return null
      },
      load(id) {
        if (id === '\0mock-locale') return `export function createLabels(en) { return { en, es: en } }
export function useLabels(dict) { return dict.en }`
      },
      configureServer(vite) {
        vite.middlewares.use('/record-actions-test', (_req, res) => {
          res.setHeader('Content-Type', 'text/html')
          res.end(`<!doctype html><div id="root"></div><script type="module">import RefreshRuntime from '/@react-refresh'; RefreshRuntime.injectIntoGlobalHook(window); window.$RefreshReg$ = () => {}; window.$RefreshSig$ = () => type => type; window.__vite_plugin_react_preamble_installed__ = true;</script><script type="module" src="/record-actions-entry.jsx"></script>`)
        })
      },
    }, {
      name: 'record-actions-entry',
      enforce: 'pre',
      resolveId(id) { if (id === '/record-actions-entry.jsx') return '\0record-actions-entry.jsx' },
      load(id) {
        if (id !== '\0record-actions-entry.jsx') return
        return `import React from 'react'
import { createRoot } from 'react-dom/client'
import '/src/styles.css'
import { AssistantLauncherContext } from '/src/lib/assistant-launcher.ts'
import { RecordActionsMenu, RecordSelectionBar } from ${JSON.stringify(`/@fs${component}`)}
import { entityAction } from ${JSON.stringify(`/@fs${recordActions}`)}
import { usePageSelection } from ${JSON.stringify(`/@fs${selection}`)}
function App() {
  const [page, setPage] = React.useState(1)
  const [selected, setSelected] = usePageSelection({ workspaceId: 1, page })
  const [referenceCount, setReferenceCount] = React.useState(7)
  const launcher = { available: referenceCount >= 0, referenceCount, openWithReference: ref => (window.__added ||= []).push(ref.id) }
  return React.createElement(AssistantLauncherContext.Provider, { value: launcher },
    React.createElement('button', { onClick: () => setReferenceCount(8) }, 'Fill draft'),
    React.createElement('button', { onClick: () => setReferenceCount(-1) }, 'Disable assistant'),
    React.createElement('button', { onClick: () => setReferenceCount(6) }, 'Remove reference'),
    React.createElement('button', { id: 'select', onClick: () => setSelected({ a: true }) }, selected.a ? 'Selected' : 'Select'),
    React.createElement('button', { id: 'switch', onClick: () => setPage(3 - page) }, 'Switch page'),
    React.createElement(RecordActionsMenu, {
      label: 'Acme',
      primary: 'rename',
      items: [
        entityAction('conversation', 'rename', { label: 'Rename', onSelect: () => { window.__renamed = true } }),
        entityAction('conversation', 'delete', { label: 'Delete', onSelect: () => { window.__menuClicked = true } }),
      ],
    }),
    React.createElement(RecordActionsMenu, {
      label: 'Report',
      primary: 'download',
      askAI: { reference: { kind: 'record', type: 'file', id: '1' }, label: 'Report' },
      items: [
        entityAction('file', 'download', { label: 'Download', href: '#download' }),
        entityAction('file', 'versions', { label: 'Versions', href: '#versions' }),
      ],
    }),
    React.createElement(RecordSelectionBar, {
      count: 2,
      askAI: ['one', 'two'].map(id => ({ reference: { kind: 'record', type: 'client', id }, label: id })),
      onClear: () => { window.__cleared = true },
      actions: React.createElement('button', { type: 'button', id: 'bulk-action' }, 'Bulk move'),
    }))
}
createRoot(document.getElementById('root')).render(React.createElement('div', { className: '@container' }, React.createElement(App)))`
      },
    }],
  })
  let browser
  try {
    await server.listen()
    browser = await launchBrowser()
    const page = await browser.newPage({ viewport: VIEWPORT, hasTouch: true })
    await page.addInitScript(`window.addEventListener('error', event => (window.__fixtureErrors ||= []).push(event.message))`)
    await page.goto(`http://127.0.0.1:${server.httpServer.address().port}/record-actions-test`)
    await page.getByRole('button', { name: 'More actions: Acme' }).waitFor({ state: 'visible', timeout: 5000 })
    assert.match(await page.locator('[role="status"]').innerText(), /2 selected/)
    const ask = page.getByRole('button', { name: 'Ask AI about selected' })
    assert.equal(await ask.isDisabled(), true)
    assert.match(await page.locator('[role="status"]').innerText(), /Select up to 1/)
    await page.getByRole('button', { name: 'Clear selection' }).focus()
    await page.keyboard.press('Tab')
    assert.equal(await ask.evaluate(button => button === document.activeElement), true)
    await page.keyboard.press('Enter')
    assert.equal(await page.evaluate(() => window.__added), undefined)
    assert.equal(await page.locator('#bulk-action').isEnabled(), true)
    await page.getByRole('button', { name: 'Remove reference' }).click()
    await ask.click()
    assert.deepEqual(await page.evaluate(() => window.__added), ['one', 'two'])
    await page.getByRole('button', { name: 'Clear selection' }).click()
    assert.equal(await page.evaluate(() => window.__cleared), true)
    await page.getByRole('button', { name: 'More actions: Acme' }).click()
    const item = page.getByRole('menuitem', { name: 'Delete' })
    await item.waitFor({ state: 'visible', timeout: 5000 })
    assert.equal(await item.getAttribute('data-private-ui-operation'), 'deleteAssistantConversation')
    assert.equal(await item.evaluate((element) => element.hasAttribute('data-destructive')), true)
    await item.click()
    assert.equal(await page.evaluate(() => window.__menuClicked), true)
    const download = page.getByRole('link', { name: 'Download: Report' })
    assert.equal(await download.locator('span').isVisible(), true)
    await page.setViewportSize({ width: 320, height: 520 })
    assert.equal(await download.locator('span').isVisible(), false)
    await page.getByRole('button', { name: 'Fill draft' }).click()
    const more = page.getByRole('button', { name: 'More actions: Report' })
    assert.equal(await download.getAttribute('data-private-ui-operation'), 'downloadFile')
    await download.focus()
    await page.keyboard.press('Tab')
    assert.equal(await more.evaluate(button => button === document.activeElement), true)
    await page.keyboard.press('Enter')
    const versions = page.getByRole('menuitem', { name: 'Versions' })
    await versions.waitFor({ timeout: 3000 })
    assert.equal(await page.getByRole('menuitem', { name: /Ask AI/ }).isDisabled(), true)
    assert.equal(await page.getByRole('menuitem', { name: /Download/ }).count(), 0)
    await page.keyboard.press('Escape')
    await page.waitForFunction(() => document.activeElement?.getAttribute('aria-label') === 'More actions: Report')
    await page.getByRole('button', { name: 'Disable assistant' }).tap()
    assert.equal(await ask.count(), 0)
    assert.equal(await page.locator('#bulk-action').isEnabled(), true)
    await more.tap()
    await versions.tap({ timeout: 3000 })
    assert.equal(new URL(page.url()).hash, '#versions')
    await page.getByRole('button', { name: 'Rename: Acme' }).tap()
    assert.equal(await page.evaluate(() => window.__renamed), true)
    await page.locator('#select').click()
    assert.equal(await page.locator('#select').innerText(), 'Selected')
    await page.locator('#switch').click()
    assert.equal(await page.locator('#select').innerText(), 'Select')
    await page.locator('#switch').click()
    assert.equal(await page.locator('#select').innerText(), 'Select')
    assert.deepEqual(await page.evaluate(() => window.__fixtureErrors || []), [])
    await page.close()
  } finally {
    await browser?.close()
    await server.close()
    rmSync(cacheDir, { recursive: true, force: true })
  }
})
