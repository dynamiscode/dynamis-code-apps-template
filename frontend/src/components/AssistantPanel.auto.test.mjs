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
export const setAssistantConversationModel = async () => ({ status: 200, view: read().view, conversation: null, problem: null })
export const setAssistantConversationMode = async ({ data }) => {
  window.__modeCalls = window.__modeCalls || []
  window.__modeCalls.push(data)
  return read().modeResponse || { status: 200, view: read().view, conversation: null, problem: null }
}
export const sendAssistantMessage = async ({ data }) => {
  window.__sendCalls = window.__sendCalls || []
  window.__sendCalls.push(data)
  return { status: 200, view: read().sentView || read().view, conversation: null, problem: null }
}
`

test('AssistantPanel mode control shows eligibility, explains effect, sends auto mode and distinguishes outcomes', async () => {
  const server = await createServer({
    configFile: false,
    root: frontend,
    server: { host: '127.0.0.1', port: 0, fs: { allow: [fileURLToPath(new URL('../../../', import.meta.url))] } },
    plugins: [react({ fastRefresh: false }), {
      name: 'assistant-panel-fixture',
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
        vite.middlewares.use('/assistant-panel-test', (_req, res) => {
          res.setHeader('Content-Type', 'text/html')
          res.end(`<!doctype html><div id="root"></div><script type="module">import RefreshRuntime from '/@react-refresh'; RefreshRuntime.injectIntoGlobalHook(window); window.$RefreshReg$ = () => {}; window.$RefreshSig$ = () => type => type; window.__vite_plugin_react_preamble_installed__ = true;</script><script type="module" src="/assistant-panel-entry.jsx"></script>`)
        })
      },
    }, {
      name: 'assistant-panel-entry',
      enforce: 'pre',
      resolveId(id) { if (id === '/assistant-panel-entry.jsx') return '\0assistant-panel-entry.jsx' },
      load(id) {
        if (id !== '\0assistant-panel-entry.jsx') return
        return `import React, { useState } from 'react'
import { createRoot } from 'react-dom/client'
import { AssistantPanel } from ${JSON.stringify(`/@fs${component}`)}
function App() {
  const [conversationId, setConversationId] = useState(window.__fixture.initialConversationId ?? null)
  const [draft, setDraft] = useState('')
  const [references, setReferences] = useState([])
  return React.createElement('div', { style: { display: 'flex', minHeight: '100vh' } },
    React.createElement(AssistantPanel, { workspaceId: 1, csrf: 'csrf', open: true, conversationId, draft, references, onConversationChange: setConversationId, onDraftChange: setDraft, onReferencesChange: setReferences, onClose: () => {} }))
}
createRoot(document.getElementById('root')).render(React.createElement(App))`
      },
    }],
  })
  let browser
  try {
    await server.listen()
    browser = await launchBrowser()
    const base = `http://127.0.0.1:${server.httpServer.address().port}/assistant-panel-test`

    const page = await browser.newPage({ viewport: VIEWPORT })
    await page.addInitScript((fixture) => { window.__fixture = fixture }, {
      context: {
        available: true, canUse: true, provider: 'openai', model: 'gpt-approved', reasoningLevel: '', modelState: 'available',
        models: [{ model: 'gpt-approved', reasoningLevels: [], privacyStatus: 'owner-reviewed' }], mode: 'require_approval', autoAllowed: true,
        status: 'enabled', activationGateOpen: true,
      },
      view: null,
      sentView: {
        conversation: { id: 'c1', title: 'New', mode: 'auto', model: 'gpt-approved', reasoningLevel: '', modelState: 'available', deletionState: 'active', createdAt: 't', updatedAt: 't', lastActivityAt: 't' },
        messages: [], toolCalls: [], approvals: [], lastEventId: 0, stopDoesNotUndo: true,
      },
    })
    await page.goto(base)
    const modeSelect = page.locator('#assistant-mode-select')
    await modeSelect.waitFor({ state: 'visible', timeout: 5000 })
    assert.equal(await modeSelect.getAttribute('aria-describedby'), 'assistant-mode-help')
    await modeSelect.click()
    assert.equal(await page.getByRole('option', { name: 'Auto', exact: true }).isDisabled(), false)
    await page.getByRole('option', { name: 'Auto', exact: true }).click()
    assert.match(await modeSelect.innerText(), /Auto/)
    assert.match(await page.locator('#assistant-mode-help').innerText(), /Auto mode: ordinary allowed changes may run automatically/)
    await page.locator('#assistant-composer').fill('Rename the client')
    await page.locator('form button[type=submit]').click()
    await page.waitForFunction(() => Array.isArray(window.__sendCalls) && window.__sendCalls.length === 1)
    const sent = await page.evaluate(() => window.__sendCalls[0])
    assert.equal(sent.mode, 'auto')
    assert.equal(sent.content, 'Rename the client')
    await page.close()

    const ineligible = await browser.newPage({ viewport: VIEWPORT })
    await ineligible.addInitScript((fixture) => { window.__fixture = fixture }, {
      context: {
        available: true, canUse: true, provider: 'openai', model: 'gpt-approved', reasoningLevel: '', modelState: 'available',
        models: [{ model: 'gpt-approved', reasoningLevels: [], privacyStatus: 'owner-reviewed' }], mode: 'require_approval', autoAllowed: false, autoReason: 'auto_not_granted',
        status: 'enabled', activationGateOpen: true,
      },
      view: null,
    })
    await ineligible.goto(base)
    const select = ineligible.locator('#assistant-mode-select')
    await select.waitFor({ state: 'visible', timeout: 5000 })
    await select.click()
    assert.equal(await ineligible.getByRole('option', { name: 'Auto', exact: true }).isDisabled(), true)
    await ineligible.keyboard.press('Escape')
    assert.match(await ineligible.locator('#assistant-mode-help').innerText(), /Auto mode is not granted for your account/)
    await ineligible.close()

    const revoked = await browser.newPage({ viewport: VIEWPORT })
    await revoked.addInitScript((fixture) => { window.__fixture = fixture }, {
      initialConversationId: 'c1',
      context: {
        available: true, canUse: true, provider: 'openai', model: 'gpt-approved', reasoningLevel: '', modelState: 'available',
        models: [{ model: 'gpt-approved', reasoningLevels: [], privacyStatus: 'owner-reviewed' }], mode: 'auto', autoAllowed: false, autoReason: 'auto_not_granted',
        status: 'enabled', activationGateOpen: true,
      },
      view: {
        conversation: { id: 'c1', title: 'Work', mode: 'require_approval', modeReason: 'auto_revoked', model: 'gpt-approved', reasoningLevel: '', modelState: 'available', deletionState: 'active', createdAt: 't', updatedAt: 't', lastActivityAt: 't' },
        messages: [{ id: 'm1', role: 'assistant', content: '**Working** with `code`\n\n<script>window.__xss=1</script>', status: 'complete', createdAt: 't' }],
        toolCalls: [],
        approvals: [
          { id: 'a1', operation: 'clients_update_v1', toolName: 'clients_update_v1', title: 'Update client', mode: 'auto', riskClass: 'ordinary', arguments: {}, targetSummary: 'Client Acme', consequences: 'Updates display name', preconditionSummary: 'Version 1', status: 'completed', decision: 'auto', outcome: 'succeeded', outcomeState: 'known', operationId: 'op1', createdAt: 't', updatedAt: 't' },
          { id: 'a2', operation: 'transactions_update_v1', toolName: 'transactions_update_v1', title: 'Update transaction', mode: 'auto', riskClass: 'high_risk', riskCategory: 'financial', arguments: { entryId: 'e1' }, targetSummary: 'Transaction 1', consequences: 'Changes amount', preconditionSummary: 'Revision 1', status: 'pending', outcomeState: 'known', operationId: 'op2', createdAt: 't', updatedAt: 't' },
          { id: 'a3', operation: 'records_update_v1', toolName: 'records_update_v1', title: 'Update record', mode: 'auto', riskClass: 'unclassified', arguments: {}, targetSummary: 'Record', consequences: 'Changes record', preconditionSummary: 'State 1', status: 'failed', decision: 'auto', outcome: 'failed', outcomeState: 'known', errorCode: 'record_changed', operationId: 'op3', createdAt: 't', updatedAt: 't' },
        ],
        lastEventId: 0,
        stopDoesNotUndo: true,
      },
    })
    await revoked.goto(base)
    await revoked.locator('#assistant-mode-select').waitFor({ state: 'visible', timeout: 5000 })
    await revoked.waitForFunction(() => document.body.innerText.includes('Auto mode was revoked for this conversation'))
    const revokedText = await revoked.locator('#assistant-panel').innerText()
    assert.match(revokedText, /Auto mode is not granted for your account/)
    assert.match(revokedText, /Ran automatically — completed/)
    assert.match(revokedText, /High-risk action \(financial\) — approval required even in Auto mode/)
    assert.match(revokedText, /Ran automatically — failed/)
    assert.match(revokedText, /Ran automatically in Auto mode by server classification/)
    assert.match(await revoked.locator('#assistant-mode-select').innerText(), /Require approval/)
    assert.equal(await revoked.getByRole('button', { name: /Approve: Update transaction/ }).count(), 1)
    assert.equal(await revoked.locator('#assistant-panel strong').innerText(), 'Working')
    assert.equal(await revoked.locator('#assistant-panel code').innerText(), 'code')
    assert.equal(await revoked.locator('#assistant-panel script').count(), 0)
    assert.equal(await revoked.evaluate(() => window.__xss), undefined)
    await revoked.close()
  } finally {
    await browser?.close()
    await server.close()
  }
})
