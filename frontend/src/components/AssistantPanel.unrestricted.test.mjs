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
  return read().modeResponse || {
    status: 200,
    view: { ...read().view, conversation: { ...read().view.conversation, mode: data.mode === 'unrestricted' ? 'unrestricted' : data.mode, modeReason: '' } },
    conversation: null,
    problem: null,
  }
}
export const sendAssistantMessage = async () => ({ status: 200, view: read().view, conversation: null, problem: null })
`

test('AssistantPanel activates Unrestricted only after a named confirmation warning', async () => {
  const server = await createServer({
    configFile: false,
    root: frontend,
    server: { host: '127.0.0.1', port: 0, fs: { allow: [fileURLToPath(new URL('../../../', import.meta.url))] } },
    plugins: [react({ fastRefresh: false }), {
      name: 'assistant-panel-unrestricted-fixture',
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
        if (id === '\0mock-locale') return `export function createLabels(en, es) { return { en, es } }; export function useLabels(dict) { return window.__locale === 'es' ? dict.es : dict.en }`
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

    const eligible = await browser.newPage({ viewport: VIEWPORT })
    await eligible.addInitScript((fixture) => { window.__fixture = fixture }, {
      initialConversationId: 'c1',
      context: {
        available: true, canUse: true, provider: 'openai', model: 'gpt-approved', reasoningLevel: '', modelState: 'available',
        models: [{ model: 'gpt-approved', reasoningLevels: [], privacyStatus: 'owner-reviewed' }], mode: 'require_approval', autoAllowed: true, unrestrictedAllowed: true,
        status: 'enabled', activationGateOpen: true,
      },
      view: {
        conversation: { id: 'c1', title: 'Quarter close cleanup', mode: 'require_approval', model: 'gpt-approved', reasoningLevel: '', modelState: 'available', deletionState: 'active', createdAt: 't', updatedAt: 't', lastActivityAt: 't' },
        messages: [], toolCalls: [], approvals: [], lastEventId: 0, stopDoesNotUndo: true,
      },
    })
    await eligible.goto(base)
    const modeSelect = eligible.locator('#assistant-mode-select')
    await modeSelect.waitFor({ state: 'visible', timeout: 5000 })
    await modeSelect.click()
    assert.equal(await eligible.getByRole('option', { name: 'Unrestricted', exact: true }).isDisabled(), false)
    await eligible.getByRole('option', { name: 'Unrestricted', exact: true }).click()
    const dialog = eligible.getByRole('dialog')
    await dialog.waitFor({ state: 'visible', timeout: 5000 })
    const dialogText = await dialog.innerText()
    assert.match(dialogText, /Activate Unrestricted mode\?/)
    assert.match(dialogText, /Quarter close cleanup/)
    assert.match(dialogText, /Every other change still requires your explicit approval, including high-risk, unclassified, destructive and non-delegable actions/)
    assert.match(dialogText, /Switching conversations returns to Require approval/)
    assert.equal(await eligible.evaluate(() => Array.isArray(window.__modeCalls) ? window.__modeCalls.length : 0), 0)
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    await dialog.waitFor({ state: 'hidden', timeout: 5000 })
    assert.match(await modeSelect.innerText(), /Require approval/)
    assert.equal(await eligible.evaluate(() => Array.isArray(window.__modeCalls) ? window.__modeCalls.length : 0), 0)
    await modeSelect.click()
    await eligible.getByRole('option', { name: 'Unrestricted', exact: true }).click()
    await eligible.getByRole('dialog').getByRole('button', { name: 'Activate Unrestricted mode' }).click()
    await eligible.waitForFunction(() => Array.isArray(window.__modeCalls) && window.__modeCalls.length === 1)
    const call = await eligible.evaluate(() => window.__modeCalls[0])
    assert.deepEqual(call, { workspaceId: 1, csrf: 'csrf', conversationId: 'c1', mode: 'unrestricted', confirmed: true })
    await eligible.waitForFunction(() => document.getElementById('assistant-mode-select')?.textContent?.includes('Unrestricted'))
    assert.match(await eligible.locator('#assistant-mode-help').innerText(), /Unrestricted mode is active for this conversation/)
    assert.match(await eligible.locator('#assistant-mode-help').innerText(), /every change requires your explicit approval unless it is one of your individually granted/)
    await eligible.close()

    const ineligible = await browser.newPage({ viewport: VIEWPORT })
    await ineligible.addInitScript((fixture) => { window.__fixture = fixture }, {
      initialConversationId: 'c1',
      context: {
        available: true, canUse: true, provider: 'openai', model: 'gpt-approved', reasoningLevel: '', modelState: 'available',
        models: [{ model: 'gpt-approved', reasoningLevels: [], privacyStatus: 'owner-reviewed' }], mode: 'require_approval', autoAllowed: true, unrestrictedAllowed: false, unrestrictedReason: 'unrestricted_not_granted',
        status: 'enabled', activationGateOpen: true,
      },
      view: {
        conversation: { id: 'c1', title: 'Work', mode: 'require_approval', model: 'gpt-approved', reasoningLevel: '', modelState: 'available', deletionState: 'active', createdAt: 't', updatedAt: 't', lastActivityAt: 't' },
        messages: [], toolCalls: [], approvals: [], lastEventId: 0, stopDoesNotUndo: true,
      },
    })
    await ineligible.goto(base)
    const select = ineligible.locator('#assistant-mode-select')
    await select.waitFor({ state: 'visible', timeout: 5000 })
    await select.click()
    assert.equal(await ineligible.getByRole('option', { name: 'Unrestricted', exact: true }).isDisabled(), true)
    await ineligible.keyboard.press('Escape')
    assert.match(await ineligible.locator('#assistant-mode-help').innerText(), /Unrestricted mode requires both Auto and Unrestricted grants/)
    await ineligible.close()

    const revoked = await browser.newPage({ viewport: VIEWPORT })
    await revoked.addInitScript((fixture) => { window.__fixture = fixture }, {
      initialConversationId: 'c1',
      context: {
        available: true, canUse: true, provider: 'openai', model: 'gpt-approved', reasoningLevel: '', modelState: 'available',
        models: [{ model: 'gpt-approved', reasoningLevels: [], privacyStatus: 'owner-reviewed' }], mode: 'require_approval', autoAllowed: true, unrestrictedAllowed: false, unrestrictedReason: 'unrestricted_not_granted',
        status: 'enabled', activationGateOpen: true,
      },
      view: {
        conversation: { id: 'c1', title: 'Work', mode: 'require_approval', modeReason: 'unrestricted_revoked', model: 'gpt-approved', reasoningLevel: '', modelState: 'available', deletionState: 'active', createdAt: 't', updatedAt: 't', lastActivityAt: 't' },
        messages: [{ id: 'm1', role: 'assistant', content: 'Working', status: 'complete', createdAt: 't' }],
        toolCalls: [],
        approvals: [
          { id: 'a1', operation: 'clients_update_v1', toolName: 'clients_update_v1', title: 'Update client', mode: 'unrestricted', riskClass: 'ordinary', arguments: {}, targetSummary: 'Client Acme', consequences: 'Updates display name', preconditionSummary: 'Version 1', status: 'completed', decision: 'auto', outcome: 'succeeded', outcomeState: 'known', operationId: 'op1', createdAt: 't', updatedAt: 't' },
          { id: 'a2', operation: 'records_delete_v1', toolName: 'records_delete_v1', title: 'Delete record', mode: 'unrestricted', riskClass: 'high_risk', riskCategory: 'destructive', arguments: { id: 'r1' }, targetSummary: 'Record 1', consequences: 'Deletes record', preconditionSummary: 'State 1', status: 'pending', outcomeState: 'known', operationId: 'op2', createdAt: 't', updatedAt: 't' },
        ],
        lastEventId: 0,
        stopDoesNotUndo: true,
      },
    })
    await revoked.goto(base)
    await revoked.locator('#assistant-mode-select').waitFor({ state: 'visible', timeout: 5000 })
    await revoked.waitForFunction(() => document.body.innerText.includes('Unrestricted mode was revoked for this conversation'))
    const revokedText = await revoked.locator('#assistant-panel').innerText()
    assert.match(revokedText, /Unrestricted mode requires both Auto and Unrestricted grants/)
    assert.match(revokedText, /Ran automatically — completed/)
    assert.match(revokedText, /Ran automatically in Unrestricted mode; your permissions, grants and workspace policy were rechecked/)
    assert.match(revokedText, /High-risk action \(destructive\) — approval required even in Unrestricted mode/)
    assert.match(await revoked.locator('#assistant-mode-select').innerText(), /Require approval/)
    assert.equal(await revoked.getByRole('button', { name: /Approve: Delete record/ }).count(), 1)
    await revoked.close()

    const switched = await browser.newPage({ viewport: VIEWPORT })
    await switched.addInitScript((fixture) => { window.__fixture = fixture; window.__locale = 'es' }, {
      initialConversationId: 'c1',
      context: {
        available: true, canUse: true, provider: 'openai', model: 'gpt-approved', reasoningLevel: '', modelState: 'available',
        models: [{ model: 'gpt-approved', reasoningLevels: [], privacyStatus: 'owner-reviewed' }], mode: 'require_approval', autoAllowed: true, unrestrictedAllowed: true,
        status: 'enabled', activationGateOpen: true,
      },
      view: {
        conversation: { id: 'c1', title: 'Trabajo', mode: 'require_approval', modeReason: 'unrestricted_switched', model: 'gpt-approved', reasoningLevel: '', modelState: 'available', deletionState: 'active', createdAt: 't', updatedAt: 't', lastActivityAt: 't' },
        messages: [], toolCalls: [], approvals: [], lastEventId: 0, stopDoesNotUndo: true,
      },
    })
    await switched.goto(base)
    const spanishSelect = switched.locator('#assistant-mode-select')
    await spanishSelect.waitFor({ state: 'visible', timeout: 5000 })
    await switched.waitForFunction(() => document.body.innerText.includes('Cambiaste de conversación'))
    const spanishText = await switched.locator('#assistant-panel').innerText()
    assert.match(spanishText, /Cambiaste de conversación\. Esta conversación volvió a Requiere aprobación\./)
    await spanishSelect.click()
    assert.equal(await switched.getByRole('option', { name: 'Sin restricciones', exact: true }).innerText(), 'Sin restricciones')
    await switched.close()
  } finally {
    await browser?.close()
    await server.close()
  }
})
