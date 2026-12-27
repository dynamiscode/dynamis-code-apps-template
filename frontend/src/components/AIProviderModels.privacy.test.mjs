import assert from 'node:assert/strict'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import react from '@vitejs/plugin-react'
import { launchBrowser, VIEWPORT } from '../../../scripts/browser-utils.mjs'

const frontend = fileURLToPath(new URL('../../', import.meta.url))
const component = fileURLToPath(new URL('./AIProviderModels.tsx', import.meta.url))

const managementMocks = `
const read = () => window.__fixture
const ok = (data) => ({ status: 'ok', data, csrf: 'csrf' })
export const loadAIProviders = async () => ok(read().providers)
export const loadAIModels = async () => ok(read().models)
export const loadAIPrivacyReviews = async () => ok({ reviews: read().reviews })
export const saveAIPrivacyReview = async ({ data }) => {
  window.__reviewCalls = window.__reviewCalls || []
  window.__reviewCalls.push(data)
  if (read().failReviewOnce) {
    read().failReviewOnce = false
    return { status: 422, result: null, problem: { code: 'ai-provider-privacy-invalid', detail: 'Review the selected connection, model and non-secret evidence reference.' } }
  }
  const review = {
    provider: data.provider, model: data.model, connectionId: data.connectionId, account: data.account,
    endpoint: 'https://api.openai.com/v1', region: 'us', features: 'tools=false,vision=false,streaming=false,structured_output=false,reasoning=none,max_input_tokens=128000',
    evidenceReference: data.evidenceReference, exceptions: data.exceptions,
    reviewerUserId: 1, reviewerEmail: 'owner@example.com', reviewerName: 'Owner',
    reviewedAt: '2026-12-20T12:00:00Z', expiresAt: '2027-01-19T12:00:00Z', status: 'owner-reviewed',
  }
  read().reviews = [...read().reviews.filter((item) => !(item.provider === data.provider && item.model === data.model)), review]
  return { status: 200, result: { reviews: read().reviews }, problem: null }
}
export const deleteAIProvider = async () => ({ status: 500, result: null, problem: null })
export const deleteAIModel = async () => ({ status: 500, result: null, problem: null })
export const loadAICatalog = async () => ({ status: 'error' })
export const saveAIProvider = async () => ({ status: 500, result: null, problem: null })
export const setAIModelDefault = async () => ({ status: 500, result: null, problem: null })
export const setAIModelEnabled = async () => ({ status: 500, result: null, problem: null })
`

const localeMocks = `
export function createLabels(en, es) { return { en, es } }
export function useLocale() { return 'en' }
`

const dialogMocks = `
import React from 'react'
export function Dialog({ open, title, children }) {
  if (!open) return null
  return React.createElement('div', { role: 'dialog', 'aria-label': typeof title === 'string' ? title : undefined }, title ? React.createElement('h2', null, title) : null, children)
}
`

const checkboxMocks = `
import React from 'react'
export function Checkbox({ id, checked, disabled, onCheckedChange, ...rest }) {
  return React.createElement('input', { ...rest, type: 'checkbox', id, checked: Boolean(checked), disabled, onChange: (event) => onCheckedChange?.(event.target.checked) })
}
`

function providersFixture(reviewed = false) {
  const review = reviewed ? [{
    provider: 'openai', model: 'gpt-one', connectionId: 1, account: 'project-1',
    endpoint: 'https://api.openai.com/v1', region: 'us', features: 'tools=false,vision=false,streaming=false,structured_output=false,reasoning=none,max_input_tokens=128000',
    evidenceReference: 'https://example.com/evidence/openai', exceptions: '',
    reviewerUserId: 1, reviewerEmail: 'owner@example.com', reviewerName: 'Owner',
    reviewedAt: '2026-12-20T12:00:00Z', expiresAt: '2027-01-19T12:00:00Z', status: 'owner-reviewed',
  }] : []
  return {
    providers: {
      definitions: [{ provider: 'openai', name: 'OpenAI', authMode: 'api_key', requiresKey: true, requiresEndpoint: false, requiresRegion: false, requiresDeployment: false, requiresAccessKey: false, supportsBaseUrl: false }],
      connections: [{ id: 1, provider: 'openai', providerName: 'OpenAI', name: 'Primary', status: 'valid', statusDetail: 'Provider credentials accepted.', apiKeySet: true, accessKeySet: false }],
    },
    models: {
      models: [{ provider: 'openai', model: 'gpt-one', displayName: 'GPT One', reasoningLevels: [], maxInputTokens: 128000, inputPriceMicrosPerMillion: 1000, outputPriceMicrosPerMillion: 1000, tools: false, vision: false, streaming: false, structuredOutput: false, source: 'catalog', verified: true, enabled: true }],
      defaultProvider: 'openai', defaultModel: 'gpt-one',
      catalog: { lastError: '', status: 'ready', stale: false, sources: {} },
    },
    reviews: review,
    failReviewOnce: !reviewed,
  }
}

test('owner distinguishes connection status from privacy review, saves a review, and retains fields on validation failure', async () => {
  const server = await createServer({
    configFile: false,
    root: frontend,
    optimizeDeps: {
      include: ['react', 'react-dom/client', '@tanstack/react-form', '@tanstack/react-router', '@ui-sdk/react/checkbox', '@ui-sdk/react/collapsible', '@ui-sdk/react/dialog', '@ui-sdk/react/input', '@ui-sdk/react/select', '@ui-sdk/react/tabs', 'class-variance-authority', 'clsx', 'lucide-react', 'tailwind-merge', 'zod'],
    },
    server: { host: '127.0.0.1', port: 0, fs: { allow: [fileURLToPath(new URL('../../../', import.meta.url))] } },
    plugins: [react({ fastRefresh: false }), {
      name: 'ai-provider-privacy-fixture',
      enforce: 'pre',
      resolveId(id, importer) {
        if (importer?.endsWith('/ColumnSelector.tsx') && id === '../server/list-views') return '\0mock-list-views'
        if (importer?.endsWith('/AIProviderModels.tsx') && id === '../server/ai-management') return '\0mock-ai-management'
        if (importer?.endsWith('/AIProviderModels.tsx') && id === '../lib/locale') return '\0mock-locale'
        if (importer?.endsWith('/AIProviderModels.tsx') && id === './ui/checkbox') return '\0mock-checkbox'
        if (importer?.endsWith('/AIProviderModels.tsx') && id === './ui/dialog') return '\0mock-dialog'
        return null
      },
      load(id) {
        switch (id) {
          case '\0mock-list-views': return `export const loadWorkspaceListColumns = async () => ({ status: 'ok', columns: { visible: {}, order: [] } })\nexport const mutateWorkspaceListView = async () => ({ status: 'ok', context: { visible: {}, order: [] }, applied: null })`
          case '\0mock-ai-management': return managementMocks
          case '\0mock-locale': return localeMocks
          case '\0mock-checkbox': return checkboxMocks
          case '\0mock-dialog': return dialogMocks
          default: return null
        }
      },
      configureServer(vite) {
        vite.middlewares.use('/ai-provider-privacy-test', (_req, res) => {
          res.setHeader('Content-Type', 'text/html')
          res.end(`<!doctype html><div id="root"></div><script type="module">import RefreshRuntime from '/@react-refresh'; RefreshRuntime.injectIntoGlobalHook(window); window.$RefreshReg$ = () => {}; window.$RefreshSig$ = () => type => type; window.__vite_plugin_react_preamble_installed__ = true;</script><script type="module" src="/ai-provider-privacy-entry.jsx"></script>`)
        })
      },
    }, {
      name: 'ai-provider-privacy-entry',
      enforce: 'pre',
      resolveId(id) { if (id === '/ai-provider-privacy-entry.jsx') return '\0ai-provider-privacy-entry.jsx' },
      load(id) {
        if (id !== '\0ai-provider-privacy-entry.jsx') return
        return `import React from 'react'
import { createRoot } from 'react-dom/client'
import { AIProvidersPanel } from ${JSON.stringify(`/@fs${component}`)}
createRoot(document.getElementById('root')).render(React.createElement(AIProvidersPanel, { workspaceId: 1, csrf: 'csrf' }))`
      },
    }],
  })
  let browser
  try {
    await server.listen()
    browser = await launchBrowser()
    const base = `http://127.0.0.1:${server.httpServer.address().port}/ai-provider-privacy-test`

    const owner = await browser.newPage({ viewport: VIEWPORT })
    await owner.addInitScript((fixture) => { window.__fixture = fixture }, providersFixture(false))
    await owner.goto(base)
    await owner.getByRole('heading', { name: 'Data-protection review' }).waitFor({ state: 'visible', timeout: 5000 })
    assert.equal(await owner.locator('section[aria-labelledby="ai-providers-heading"]').count(), 1)
    assert.match(await owner.locator('article').innerText(), /Connected/)
    const row = owner.locator('table[aria-label="Data-protection review"] tbody tr').first()
    assert.match(await row.innerText(), /Unreviewed/)
    const reviewButton = row.getByRole('button', { name: 'Review data protection' })
    assert.match(await reviewButton.getAttribute('class'), /min-h-11/)
    await reviewButton.focus()
    await owner.keyboard.press('Enter')
    const dialog = owner.getByRole('dialog', { name: 'Data-protection review' })
    await dialog.waitFor({ state: 'visible', timeout: 5000 })
    assert.match(await dialog.innerText(), /Primary · GPT One/)
    const save = dialog.getByRole('button', { name: 'Save owner review' })
    assert.equal(await save.isDisabled(), true)
    await dialog.locator('#privacy-account').fill('project-1')
    await dialog.locator('#privacy-evidence').fill('https://example.com/evidence/openai')
    const checkboxes = dialog.getByRole('checkbox')
    await checkboxes.nth(0).check()
    await checkboxes.nth(1).check()
    await save.click()
    const alert = dialog.getByRole('alert')
    await alert.waitFor({ state: 'visible', timeout: 5000 })
    assert.match(await alert.innerText(), /Review the selected connection, model and non-secret evidence reference/)
    assert.equal(await dialog.locator('#privacy-account').inputValue(), 'project-1')
    assert.equal(await dialog.locator('#privacy-evidence').inputValue(), 'https://example.com/evidence/openai')
    await save.click()
    await dialog.waitFor({ state: 'hidden', timeout: 5000 })
    assert.match(await row.innerText(), /Owner-reviewed/)
    assert.match(await row.innerText(), /2027-01-19T12:00:00Z/)
    const calls = await owner.evaluate(() => window.__reviewCalls)
    assert.equal(calls.length, 2)
    assert.equal(calls[1].connectionId, 1)
    assert.equal(calls[1].retainedContentExcluded, true)
    assert.equal(calls[1].trainingProhibited, true)
    await row.locator('summary').click()
    assert.match(await row.innerText(), /https:\/\/example\.com\/evidence\/openai/)
    await owner.close()

    const narrow = await browser.newPage({ viewport: { width: 390, height: 844 } })
    await narrow.addInitScript((fixture) => { window.__fixture = fixture }, providersFixture(true))
    await narrow.goto(base)
    await narrow.getByRole('heading', { name: 'Data-protection review' }).waitFor({ state: 'visible', timeout: 5000 })
    const narrowRow = narrow.locator('table[aria-label="Data-protection review"] tbody tr').first()
    assert.match(await narrowRow.innerText(), /Owner-reviewed/)
    const narrowButton = narrowRow.getByRole('button', { name: 'Review data protection' })
    assert.match(await narrowButton.getAttribute('class'), /min-h-11/)
    assert.match(await narrow.locator('table[aria-label="Data-protection review"]').evaluate((element) => element.parentElement?.className ?? ''), /overflow-x-auto/)
    assert.match(await narrow.locator('table[aria-label="Data-protection review"]').getAttribute('class'), /block w-full/)
    await narrow.close()
  } finally {
    await browser?.close()
    await server.close()
  }
})
