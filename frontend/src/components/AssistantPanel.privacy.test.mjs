import assert from 'node:assert/strict'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import react from '@vitejs/plugin-react'
import { launchBrowser, VIEWPORT } from '../../../scripts/browser-utils.mjs'

const frontend = fileURLToPath(new URL('../../', import.meta.url))
const component = fileURLToPath(new URL('./AssistantPanel.tsx', import.meta.url))

const mocks = `
const read = () => window.__fixture
export const loadAssistantContext = async () => ({ status: 'ok', context: read().context, csrf: 'csrf' })
export const loadAssistantConversation = async () => ({ status: 'ok', view: read().view, csrf: 'csrf' })
export const listAssistantConversations = async () => ({ status: 'ok', conversations: [], total: 0, page: 1, limit: 20, csrf: 'csrf' })
export const loadAssistantToolDetail = async () => ({ status: 'ok', detail: { callId: 'c', toolName: 't', title: 'T', status: 'completed', summary: '', arguments: {}, createdAt: 't', updatedAt: 't' } })
export const resolveAssistantReferences = async () => ({ status: 'ok', references: [], csrf: 'csrf' })
export const decideAssistantApproval = async () => ({ status: 200, view: read().view, conversation: null, problem: null })
export const resumeAssistantRun = async () => ({ status: 200, view: read().view, conversation: null, problem: null })
export const stopAssistantRun = async () => ({ status: 200, view: read().view, conversation: null, problem: null })
export const setAssistantConversationModel = async ({ data }) => {
  window.__modelCalls = window.__modelCalls || []
  window.__modelCalls.push(data)
  const view = read().view
  return { status: 200, view: { ...view, conversation: { ...view.conversation, model: data.model, reasoningLevel: data.reasoningLevel } }, conversation: null, problem: null }
}
export const setAssistantConversationMode = async () => ({ status: 200, view: read().view, conversation: null, problem: null })
export const sendAssistantMessage = async ({ data }) => {
  window.__sendCalls = window.__sendCalls || []
  window.__sendCalls.push(data)
  if (read().sendProblem) return { status: 409, view: null, conversation: null, problem: read().sendProblem }
  return { status: 200, view: read().view, conversation: null, problem: null }
}
`

function conversationView(model, modelState = 'available') {
  return {
    conversation: { id: 'c1', title: 'Private work', mode: 'require_approval', model, reasoningLevel: '', modelState, deletionState: 'active', createdAt: 't', updatedAt: 't', lastActivityAt: 't' },
    messages: [], toolCalls: [], approvals: [], lastEventId: 0, stopDoesNotUndo: true,
  }
}

async function createHarness() {
  return createServer({
    configFile: false,
    root: frontend,
    server: { host: '127.0.0.1', port: 0, fs: { allow: [fileURLToPath(new URL('../../../', import.meta.url))] } },
    plugins: [react({ fastRefresh: false }), {
      name: 'assistant-panel-privacy-fixture',
      enforce: 'pre',
      resolveId(id, importer) {
        if (id === '@tanstack/react-start') return '\0mock-start'
        if (id === '@tanstack/react-router') return '\0mock-router'
        if (id === '../server/assistant' && importer === component) return '\0mock-assistant'
        if (id === '../lib/locale' && importer === component) return '\0mock-locale'
        return null
      },
      load(id) {
        if (id === '\0mock-start') return `export function useServerFn(fn) { return fn }`
        if (id === '\0mock-router') return `import React from 'react'; export function Link({ to, children, ...rest }) { return React.createElement('a', { href: to, ...rest }, children) }`
        if (id === '\0mock-locale') return `export function createLabels(en, es) { return { en, es } }; export function useLabels(dict) { return dict.en }`
        if (id === '\0mock-assistant') return mocks
      },
      configureServer(vite) {
        vite.middlewares.use('/assistant-panel-privacy-test', (_req, res) => {
          res.setHeader('Content-Type', 'text/html')
          res.end(`<!doctype html><div id="root"></div><script type="module">import RefreshRuntime from '/@react-refresh'; RefreshRuntime.injectIntoGlobalHook(window); window.$RefreshReg$ = () => {}; window.$RefreshSig$ = () => type => type; window.__vite_plugin_react_preamble_installed__ = true;</script><script type="module" src="/assistant-panel-privacy-entry.jsx"></script>`)
        })
      },
    }, {
      name: 'assistant-panel-privacy-entry',
      enforce: 'pre',
      resolveId(id) { if (id === '/assistant-panel-privacy-entry.jsx') return '\0assistant-panel-privacy-entry.jsx' },
      load(id) {
        if (id !== '\0assistant-panel-privacy-entry.jsx') return
        return `import React, { useState } from 'react'
import { createRoot } from 'react-dom/client'
import { AssistantPanel } from ${JSON.stringify(`/@fs${component}`)}
function App() {
  const [conversationId, setConversationId] = useState(window.__fixture.initialConversationId ?? null)
  const [draft, setDraft] = useState(window.__fixture.initialDraft ?? '')
  const [references, setReferences] = useState(window.__fixture.initialReferences ?? [])
  return React.createElement('div', { style: { display: 'flex', minHeight: '100vh' } },
    React.createElement(AssistantPanel, { workspaceId: 1, csrf: 'csrf', open: true, conversationId, draft, references, canReviewProviders: Boolean(window.__fixture.canReviewProviders), onConversationChange: setConversationId, onDraftChange: setDraft, onReferencesChange: setReferences, onClose: () => {} }))
}
createRoot(document.getElementById('root')).render(React.createElement(App))`
      },
    }],
  })
}

test('AssistantPanel keeps an unsent draft, explains missing privacy review, and allows only explicit eligible model selection', async () => {
  const server = await createHarness()
  let browser
  try {
    await server.listen()
    browser = await launchBrowser()
    const base = `http://127.0.0.1:${server.httpServer.address().port}/assistant-panel-privacy-test`

    const page = await browser.newPage({ viewport: VIEWPORT })
    await page.addInitScript((fixture) => { window.__fixture = fixture }, {
      initialConversationId: 'c1',
      canReviewProviders: true,
      context: {
        available: true, canUse: true, provider: 'openai', model: 'gpt-blocked', reasoningLevel: '', modelState: 'available',
        models: [
          { model: 'gpt-blocked', reasoningLevels: [], privacyStatus: 'invalid' },
          { model: 'gpt-eligible', reasoningLevels: [], privacyStatus: 'owner-reviewed' },
        ],
        mode: 'require_approval', autoAllowed: false, status: 'enabled', activationGateOpen: true,
      },
      view: conversationView('gpt-blocked'),
      sendProblem: { code: 'ai-provider-privacy-review', detail: 'review needed' },
    })
    await page.goto(base)
    const privacyAlert = page.getByRole('status').filter({ hasText: /needs a current data-protection review/ })
    await privacyAlert.waitFor({ state: 'visible', timeout: 5000 })
    const alertText = await privacyAlert.innerText()
    assert.match(alertText, /unsent message and references are kept/)
    assert.match(alertText, /Select an approved eligible model explicitly/)
    assert.equal(await privacyAlert.getByRole('link', { name: 'Open provider settings' }).count(), 1)
    await page.locator('#assistant-composer').fill('Unsent draft')
    assert.equal(await page.locator('form button[type=submit]').isDisabled(), true)
    const picker = page.getByRole('button', { name: /select model|model/i }).filter({ has: page.locator('svg') }).first()
    await picker.focus()
    await page.keyboard.press('Enter')
    await page.getByRole('menuitem', { name: 'gpt-eligible' }).click().catch(async () => {
      await page.getByText('gpt-eligible').click()
    })
    await page.waitForFunction(() => Array.isArray(window.__modelCalls) && window.__modelCalls.length === 1)
    assert.equal(await page.evaluate(() => window.__modelCalls[0].model), 'gpt-eligible')
    await page.locator('#assistant-composer').fill('Unsent draft')
    await page.locator('form button[type=submit]').click()
    await page.waitForFunction(() => Array.isArray(window.__sendCalls) && window.__sendCalls.length === 1)
    const errorAlert = page.getByRole('alert')
    await errorAlert.waitFor({ state: 'visible', timeout: 5000 })
    assert.match(await errorAlert.innerText(), /needs a current data-protection review/)
    assert.equal(await page.locator('#assistant-composer').innerText(), 'Unsent draft')
    await page.close()

    const narrow = await browser.newPage({ viewport: { width: 390, height: 844 } })
    await narrow.addInitScript((fixture) => { window.__fixture = fixture }, {
      initialConversationId: 'c1',
      initialDraft: 'Narrow unsent draft',
      canReviewProviders: false,
      context: {
        available: true, canUse: true, provider: 'openai', model: 'gpt-blocked', reasoningLevel: '', modelState: 'available',
        models: [{ model: 'gpt-blocked', reasoningLevels: [], privacyStatus: 'expired' }],
        mode: 'require_approval', autoAllowed: false, status: 'enabled', activationGateOpen: true,
      },
      view: {
        ...conversationView('gpt-blocked'),
        run: { id: 'r1', status: 'stopped', errorCode: 'provider_privacy_review_required', createdAt: 't', updatedAt: 't', stopDoesNotUndo: true },
      },
    })
    await narrow.goto(base)
    const narrowPrivacy = narrow.getByRole('status').filter({ hasText: /needs a current data-protection review/ })
    await narrowPrivacy.waitFor({ state: 'visible', timeout: 5000 })
    assert.match(await narrow.getByRole('alert').innerText(), /provider data-protection review is no longer current/)
    assert.equal(await narrowPrivacy.getByRole('link', { name: 'Open provider settings' }).count(), 0)
    assert.equal(await narrow.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1), true)
    await narrow.close()
  } finally {
    await browser?.close()
    await server.close()
  }
})
