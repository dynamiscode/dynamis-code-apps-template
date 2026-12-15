import assert from 'node:assert/strict'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import react from '@vitejs/plugin-react'
import { CdpBrowser } from '../../../scripts/cdp-browser.mjs'

const frontend = fileURLToPath(new URL('../../', import.meta.url))
const component = fileURLToPath(new URL('../../../internal/scaffold/starter/base/frontend/src/components/ListViewSwitcher.tsx', import.meta.url))

// Mount the actual starter component, replacing only its server transport.
test('starter applies filters without changing columns, sorting or search and Escape restores focus', async () => {
  const server = await createServer({
    configFile: false,
    root: frontend,
    server: { host: '127.0.0.1', port: 0, fs: { allow: [fileURLToPath(new URL('../../../', import.meta.url))] } },
    plugins: [react({ fastRefresh: false }), {
      name: 'starter-list-view-fixture',
      enforce: 'pre',
      async resolveId(id, importer) {
        if (id === '../server/list-views' && importer === component) return '\0list-view-transport'
        if (importer?.includes('/internal/scaffold/starter/') && !id.startsWith('.') && !id.startsWith('/')) {
          return this.resolve(id, `${frontend}index.html`, { skipSelf: true })
        }
      },
      load(id) {
        if (id === '\0list-view-transport') return `export function savedFilterQuery(query) { const params = new URLSearchParams(query); for (const key of ['sort', 'order', 'q', 'page', 'limit', 'all', '_defaultView']) params.delete(key); return params.toString() }
export async function mutateWorkspaceListView() { return { status: 'applied', applied: { query: 'mime=image%2Fpng&sort=name&order=asc', visible: { name: false, id: true, removed: true }, order: ['id', 'removed', 'name'] } } }`
      },
      configureServer(vite) {
        vite.middlewares.use('/starter-test', (_req, res) => {
          res.setHeader('Content-Type', 'text/html')
          res.end(`<!doctype html><div id="root"></div><script type="module">import RefreshRuntime from '/@react-refresh'; RefreshRuntime.injectIntoGlobalHook(window); window.$RefreshReg$ = () => {}; window.$RefreshSig$ = () => type => type; window.__vite_plugin_react_preamble_installed__ = true;</script><script type="module" src="/starter-test-entry.jsx"></script>`)
        })
      },
    }, {
      name: 'starter-test-entry',
      enforce: 'pre',
      resolveId(id) { if (id === '/starter-test-entry.jsx') return '\0starter-test-entry.jsx' },
      load(id) {
        if (id !== '\0starter-test-entry.jsx') return
        return `import React, { useState } from 'react'
import { createRoot } from 'react-dom/client'
import { ListViewSwitcher } from ${JSON.stringify(`/@fs${component}`)}
const initialViews = { views: [{ id: 1, name: 'Saved', query: 'mime=image%2Fpng&sort=name&order=asc' }], visible: { name: true, id: false }, order: ['name', 'id'], canShare: false }
function App() {
  const [columns, setColumns] = useState(null)
  const [query, setQuery] = useState('')
  return React.createElement(React.Fragment, null,
    React.createElement(ListViewSwitcher, { workspaceId: 1, listKey: 'files', csrf: 'test', initialViews, columnLabels: { name: 'Name', id: 'ID' }, currentQuery: 'mime=text%2Fplain&sort=date&order=desc', currentQ: 'receipt', onApplied: setQuery, onColumns: setColumns }),
    React.createElement('output', { id: 'query' }, query),
    React.createElement('output', { id: 'columns' }, JSON.stringify(columns)))
}
createRoot(document.getElementById('root')).render(React.createElement(App))`
      },
    }],
  })
  let browser
  try {
    await server.listen()
    browser = await CdpBrowser.launch()
    await browser.client.send('Page.addScriptToEvaluateOnNewDocument', { source: `window.fixtureErrors = []; window.addEventListener('error', event => window.fixtureErrors.push(event.message)); window.addEventListener('unhandledrejection', event => window.fixtureErrors.push(String(event.reason)))` })
    await browser.navigate(`http://127.0.0.1:${server.httpServer.address().port}/starter-test`)
    try {
      await browser.waitForExpr(`document.querySelector('.saved-views-enhanced > button')`, 'saved views', 4000)
    } catch (error) {
      throw new Error(`${error.message}: ${JSON.stringify(await browser.evaluate('window.fixtureErrors'))}`)
    }
    await browser.evaluate(`document.querySelector('.saved-views-enhanced > button').click()`)
    await browser.evaluate(`Array.from(document.querySelectorAll('.saved-views-enhanced button')).find(button => button.textContent.trim() === 'Saved').click()`)
    await browser.waitForExpr(`document.querySelector('#query').textContent === 'mime=image%2Fpng&sort=date&order=desc&q=receipt'`, 'applied query')
    assert.deepEqual(JSON.parse(await browser.evaluate(`document.querySelector('#columns').textContent`)), {
      visible: { name: true, id: false }, order: ['name', 'id'],
    })
    await browser.evaluate(`Array.from(document.querySelectorAll('.saved-views-enhanced button')).find(button => button.textContent.trim().startsWith('All')).click()`)
    await browser.waitForExpr(`document.querySelector('#query').textContent === 'sort=date&order=desc&q=receipt&all=1'`, 'cleared filters')
    await browser.evaluate(`document.querySelector('.saved-views-enhanced button[aria-controls="list-view-columns"]').click()`)
    await browser.evaluate(`document.querySelector('#list-view-columns input').focus()`)
    await browser.client.send('Input.dispatchKeyEvent', { type: 'keyDown', key: 'Escape', code: 'Escape', windowsVirtualKeyCode: 27 })
    assert.equal(await browser.evaluate(`(() => { const trigger = document.querySelector('.saved-views-enhanced button[aria-controls="list-view-columns"]'); return trigger.getAttribute('aria-expanded') === 'false' && document.activeElement === trigger && document.querySelector('#list-view-panel') !== null })()`), true)
    await browser.client.send('Input.dispatchKeyEvent', { type: 'keyDown', key: 'Escape', code: 'Escape', windowsVirtualKeyCode: 27 })
    assert.equal(await browser.evaluate(`(() => { const trigger = document.querySelector('.saved-views-enhanced > button'); return document.querySelector('#list-view-panel') === null && trigger.getAttribute('aria-expanded') === 'false' && document.activeElement === trigger })()`), true)

  } finally {
    browser?.close()
    await server.close()
  }
})
