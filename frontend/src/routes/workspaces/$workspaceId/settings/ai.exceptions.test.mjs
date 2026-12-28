import assert from 'node:assert/strict'
import { expect } from 'playwright/test'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { launchBrowser, VIEWPORT } from '../../../../../../scripts/browser-utils.mjs'

const frontend = fileURLToPath(new URL('../../../../../', import.meta.url))
const component = fileURLToPath(new URL('./ai.tsx', import.meta.url))
const action = 'client_field_options_delete'

const serverMocks = `
const read = () => window.__fixture
export const updateWorkspaceAIExceptions = async ({ data }) => {
  window.__saveCalls = window.__saveCalls || []
  window.__saveCalls.push(data)
  const responses = read().responses || []
  return responses.length > 0 ? responses.shift() : { status: 500, exceptions: null, problem: { code: 'ai-settings-unable' } }
}
export const workspaceAIExceptionsOptions = (query) => ({
  queryKey: ['workspace-ai-exceptions', { workspaceId: query.workspaceId }],
  queryFn: async () => read().refetch ?? { status: 'ok', exceptions: read().initialExceptions, csrf: 'csrf' },
})
export const workspaceAISettingsOptions = (query) => ({
  queryKey: ['workspace-ai-settings', { workspaceId: query.workspaceId }],
  queryFn: async () => ({ status: 'ok', settings: null, csrf: 'csrf' }),
})
export const workspaceAISkillsOptions = (query) => ({
  queryKey: ['workspace-ai-skills', { workspaceId: query.workspaceId }],
  queryFn: async () => ({ status: 'ok', skills: null, csrf: 'csrf' }),
})
export const saveWorkspaceAISettings = async () => ({ status: 422, settings: null, problem: {
  code: 'ai-settings-invalid', fields: read().fields ?? { apiKey: 'Invalid key', model: 'Invalid model', models: 'Check pricing' },
} })
export const enableWorkspaceAISettings = async () => ({ status: 500, settings: null, problem: null })
export const disableWorkspaceAISettings = async () => ({ status: 500, settings: null, problem: null })
export const updateWorkspaceAISkills = async ({ data }) => {
  window.__skillCalls = [...(window.__skillCalls ?? []), data]
  await new Promise(resolve => { window.__finishSave = resolve })
  return { status: 200, skills: { revision: 2, skills: [{ ...read().skills.skills[0], enabled: true }] } }
}
`

const managementMocks = `
export const deleteAIProvider = async () => ({ status: 500, result: null, problem: null })
export const deleteAIModel = async () => ({ status: 500, result: null, problem: null })
export const loadAICatalog = async () => ({ status: 'error' })
export const loadAIModels = async () => ({ status: 'error' })
export const loadAIProviders = async () => ({ status: 'error' })
export const loadAIPrivacyReviews = async () => ({ status: 'error' })
export const saveAIPrivacyReview = async () => ({ status: 500, result: null, problem: null })
export const saveAIProvider = async () => ({ status: 500, result: null, problem: null })
export const saveAIModel = async () => ({ status: 500, result: null, problem: null })
export const setAIModelDefault = async () => ({ status: 500, result: null, problem: null })
export const setAIModelEnabled = async () => ({ status: 500, result: null, problem: null })
`

const queryMocks = `
import { useSyncExternalStore } from "react"
const listeners = new Set()
let version = 0
window.__refresh = () => { version++; listeners.forEach(listener => listener()) }
const subscribe = listener => { listeners.add(listener); return () => listeners.delete(listener) }
export const useQueryClient = () => ({
  fetchQuery: async () => {
    window.__fetches = (window.__fetches || 0) + 1
    return { status: 'ok', exceptions: window.__fixture.initialExceptions, settings: null, skills: null }
  },
  invalidateQueries: async () => {},
  cancelQueries: async () => {},
})
export const useSuspenseQuery = ({ queryKey: [key] }) => {
  useSyncExternalStore(subscribe, () => version)
  return {
    isRefetchError: window.__fixture.failed && key !== 'workspace-ai-settings',
    data: { status: window.__fixture[key] ?? 'ok', csrf: 'csrf', settings: { status: 'disabled', workspaceMonthlyBudgetCents: 500, userMonthlyBudgetCents: 200 }, skills: window.__fixture.skills, exceptions: window.__fixture.initialExceptions },
  }
}
`

const routerMocks = `
import { createRootRoute, createRoute } from '@tanstack/react-router'
export { Link, useNavigate, useBlocker } from '@tanstack/react-router'
export const root = createRootRoute()
export const createFileRoute = path => options => createRoute({
  ...options, path, getParentRoute: () => root, loader: () => ({ columns: {} }),
})
`

const localeMocks = `
export function createLabels(en, es) { return { en, es: { ...en, ...(es || {}) } } }
export function withCommonLabels(en, es) { return { en, es: { ...en, ...(es || {}) } } }
export function useLabels(dict) { return window.__locale === 'es' ? dict.es : dict.en }
export function useLocale() { return window.__locale === 'es' ? 'es' : 'en' }
`

const routeBoundaryMocks = `
export const RoutePending = () => null
export const InvalidIdScreen = () => null
`

const checkboxMocks = `
import React from 'react'
export function Checkbox({ id, checked, disabled, onCheckedChange, ...rest }) {
  return React.createElement('input', {
    ...rest,
    type: 'checkbox',
    id,
    checked: Boolean(checked),
    disabled,
    onChange: (event) => { onCheckedChange?.(event.target.checked); rest.onChange?.(event) },
  })
}
`

const dialogMocks = `
import React from 'react'
export function Dialog({ open, title, children }) {
  if (!open) return null
  return React.createElement(
    'div',
    { role: 'dialog', 'aria-label': typeof title === 'string' ? title : undefined },
    title ? React.createElement('h2', null, title) : null,
    children,
  )
}
`

function exceptionsFixture({ enabled = false, revision = 1, grants = [] } = {}) {
  return {
    catalogVersion: '2026-12-16.1',
    revision,
    actions: [{
      action,
      title: 'Delete a custom-field choice option',
      description: 'Deletes one choice option from a client custom field.',
      riskClass: 'high_risk',
      riskCategory: 'destructive',
      classificationVersion: '2026-12-16',
      candidate: true,
      auditAction: 'client_field_options.delete',
      recovery: 'Restore from an encrypted backup.',
      activation: 'approved',
      catalogVersion: '2026-12-16.1',
      enabled,
      stale: false,
    }],
    grants,
    members: [{
      userId: 7,
      email: 'member@example.com',
      displayName: 'Exception Member',
      role: 'member',
      explicitGrant: true,
      effective: true,
      source: 'role',
    }],
  }
}

test('AI settings navigation and exception saves preserve drafts and focus', async () => {
  const cacheDir = mkdtempSync(join(tmpdir(), 'ai-exceptions-test-'))
  const server = await createServer({
    configFile: false,
    root: frontend,
    cacheDir,
    server: { host: '127.0.0.1', port: 0, fs: { allow: [fileURLToPath(new URL('../../../../../../', import.meta.url))] } },
    plugins: [tailwindcss(), react({ fastRefresh: false }), {
      name: 'ai-exceptions-fixture',
      enforce: 'pre',
      resolveId(id, importer) {
        if (id === 'fixture-router') return '\0mock-router'
        if (importer?.endsWith('/AIProviderModels.tsx') && id === '../lib/locale') return '\0mock-locale'
        if (importer?.endsWith('/ColumnSelector.tsx') && id === '../server/list-views') return '\0mock-list-views'
        if (importer !== component && importer?.endsWith('/AIProviderModels.tsx') && id === '../server/ai-management') return '\0mock-ai-management'
        if (importer !== component) return null
        switch (id) {
          case '@tanstack/react-query': return '\0mock-query'
          case '@tanstack/react-router': return '\0mock-router'
          case '../../../../server/ai-settings': return '\0mock-server'
          case '../../../../lib/locale': return '\0mock-locale'
          case '../../../../lib/route-boundaries': return '\0mock-route-boundaries'
          case '../../../../components/ui/checkbox': return '\0mock-checkbox'
          case '../../../../components/ui/dialog': return '\0mock-dialog'
          default: return null
        }
      },
      load(id) {
        switch (id) {
          case '\0mock-list-views': return `export const loadWorkspaceListColumns = async () => ({ status: 'ok', columns: { visible: {}, order: [] } })\nexport const mutateWorkspaceListView = async () => ({ status: 'ok', context: { visible: {}, order: [] }, applied: null })`
          case '\0mock-server': return serverMocks
          case '\0mock-ai-management': return managementMocks
          case '\0mock-query': return queryMocks
          case '\0mock-router': return routerMocks
          case '\0mock-locale': return localeMocks
          case '\0mock-route-boundaries': return routeBoundaryMocks
          case '\0mock-checkbox': return checkboxMocks
          case '\0mock-dialog': return dialogMocks
          default: return null
        }
      },
      configureServer(vite) {
        vite.middlewares.use('/ai-exceptions-test', (_req, res) => {
          res.setHeader('Content-Type', 'text/html')
          res.end(`<!doctype html><div id="root"></div><script type="module">import RefreshRuntime from '/@react-refresh'; RefreshRuntime.injectIntoGlobalHook(window); window.$RefreshReg$ = () => {}; window.$RefreshSig$ = () => type => type; window.__vite_plugin_react_preamble_installed__ = true;</script><script type="module" src="/ai-exceptions-entry.jsx"></script>`)
        })
      },
    }, {
      name: 'ai-exceptions-entry',
      enforce: 'pre',
      resolveId(id) { if (id === '/ai-exceptions-entry.jsx') return '\0ai-exceptions-entry.jsx' },
      load(id) {
        if (id !== '\0ai-exceptions-entry.jsx') return
        return `import React from 'react'
import { createRoot } from 'react-dom/client'
import { createRoute, createRouter, RouterProvider } from '@tanstack/react-router'
import { root } from 'fixture-router'
import '/src/styles.css'
import { Route, WorkspaceAIExceptionsEditor } from ${JSON.stringify(`/@fs${component}`)}
const home = createRoute({ getParentRoute: () => root, path: '/', component: () => 'Home' })
const router = createRouter({ routeTree: root.addChildren([Route, home]), basepath: '/ai-exceptions-test' })
window.__leave = () => { void router.navigate({ to: '/' }) }
window.__invalidate = () => router.invalidate()
createRoot(document.getElementById('root')).render(
  window.__locale ? React.createElement(RouterProvider, { router }) : React.createElement(WorkspaceAIExceptionsEditor, {
    routeWorkspaceId: 1,
    initialExceptions: window.__fixture.initialExceptions,
    csrf: 'csrf',
  }),
)`
      },
    }],
  })
  let browser
  try {
    await server.listen()
    browser = await launchBrowser()
    const base = `http://127.0.0.1:${server.httpServer.address().port}/ai-exceptions-test/workspaces/1/settings/ai`

    for (const locale of ['en', 'es']) {
      const page = await browser.newPage({ viewport: { width: 360, height: 800 } })
      await page.addInitScript(fixture => { window.__fixture = fixture; window.__locale = fixture.locale }, { locale, initialExceptions: exceptionsFixture() })
      await page.goto(base + '?tab=exceptions')
      const tabs = page.getByRole('tab')
      const last = page.getByRole('tab', { name: locale === 'es' ? 'Excepciones' : 'Exceptions', selected: true })
      await last.waitFor({ timeout: 5000 })
      assert.equal(await tabs.count(), 7)
      const row = page.getByRole('row').filter({ has: page.locator('#ai-exception-action-' + action) })
      await row.waitFor({ timeout: 5000 })
      const risk = locale === 'es' ? 'Acción de alto riesgo (destructiva)' : 'High-risk action (destructive)'
      assert.ok((await row.innerText()).includes(risk))
      const state = locale === 'es' ? 'No activada' : 'Not enabled'
      const control = row.getByRole('checkbox', { name: `Delete a custom-field choice option: ${state}`, exact: true })
      await expect(control).toHaveAccessibleDescription(`${locale === 'es' ? 'Riesgo' : 'Risk'}: ${risk}`)
      assert.equal((await row.innerText()).includes(action), false)
      await row.locator('summary').click()
      assert.ok((await row.locator('details').innerText()).includes(action))
      assert.ok((await row.locator('details').innerText()).includes(risk))
      assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
      await row.locator('summary').click()
      assert.ok((await page.getByRole('tablist').boundingBox()).y < 250)
      const status = page.getByRole('region', { name: locale === 'es' ? 'Estado de la IA' : 'AI status' })
      assert.match(await status.innerText(), locale === 'es' ? /Preferencia guardada: Desactivada/ : /Saved preference: Disabled/)
      assert.match(await status.innerText(), locale === 'es' ? /Activación bloqueada/ : /Activation blocked/)
      const summary = status.getByText(locale === 'es' ? 'Qué se guarda' : 'What gets saved', { exact: true })
      const explanation = status.getByText(/OpenAI/)
      assert.equal(await explanation.isVisible(), false)
      await summary.press('Enter')
      assert.equal(await explanation.isVisible(), true)
      await summary.press('Space')
      assert.equal(await explanation.isVisible(), false)
      assert.ok(await tabs.evaluateAll(items => items.every(item => item.getBoundingClientRect().right <= innerWidth)))
      await tabs.nth(4).click()
      const budget = page.locator('#ai-workspace-budget')
      await budget.fill('17')
      assert.match(await status.innerText(), locale === 'es' ? /Cambios sin guardar/ : /Unsaved changes/)
      await page.goBack()
      await last.waitFor()
      await last.press('Home')
      await page.keyboard.press('Enter')
      await page.waitForURL(base)
      await tabs.nth(4).click()
      assert.equal(await budget.inputValue(), '17')
      await page.getByRole('button', { name: locale === 'es' ? 'Guardar cambios' : 'Save changes', exact: true }).click({ timeout: 4000 })
      await page.locator('#ai-provider-errors:focus').waitFor({ timeout: 4000 })
      assert.match(await tabs.nth(2).innerText(), /2/)
      await tabs.nth(2).click()
      assert.equal(await page.locator('#ai-model-errors').innerText(), 'Check pricing Invalid model')
      await tabs.nth(4).click()
      await page.evaluate(() => { window.__fixture.fields = { unrestrictedMemberGrants: 'Check members', roleGrants: 'Check roles' } })
      await page.getByRole('button', { name: locale === 'es' ? 'Guardar cambios' : 'Save changes', exact: true }).click()
      assert.equal(await page.locator('#ai-access-errors:focus').innerText({ timeout: 4000 }), 'Check members Check roles')
      await page.close()
    }
    const mixed = await browser.newPage({ viewport: VIEWPORT })
    mixed.setDefaultTimeout(5000)
    await mixed.addInitScript(fixture => { window.__fixture = fixture; window.__locale = 'en' }, {
      initialExceptions: exceptionsFixture(),
      skills: { revision: 1, skills: [{ id: 'summary', name: 'Summary', purpose: 'Summarize', enabled: false }] },
    })
    await mixed.goto(base + '?tab=exceptions')
    const exception = mixed.locator(`#ai-exception-action-${action}`)
    await exception.check()
    await mixed.getByRole('tab', { name: 'Skills' }).click()
    await mixed.locator('#ai-skill-summary').check()
    const saveSkills = mixed.getByRole('button', { name: 'Save skills' })
    await mixed.evaluate(() => { window.__fixture.failed = true; return window.__refresh() })
    assert.ok(await saveSkills.isDisabled())
    assert.ok(await mixed.locator('#ai-skill-summary').isChecked())
    await mixed.getByRole('tab', { name: 'Exceptions' }).click()
    assert.ok(await exception.isChecked())
    assert.ok(await mixed.getByRole('button', { name: 'Review exception changes' }).isDisabled())
    await mixed.getByRole('tab', { name: 'Skills' }).click()
    await mixed.evaluate(() => { window.__fixture.failed = false; return window.__refresh() })
    await saveSkills.click()
    await mixed.waitForFunction(() => Boolean(window.__finishSave))
    await mixed.evaluate(() => window.__leave())
    const discard = mixed.getByRole('button', { name: 'Discard and leave' })
    await discard.waitFor()
    assert.ok(await discard.isDisabled())
    await mixed.evaluate(() => window.__finishSave())
    await mixed.getByText(/Skill settings saved/).waitFor()
    await mixed.getByRole('button', { name: /Stay on/ }).click()
    assert.deepEqual(await mixed.evaluate(() => window.__skillCalls), [
      { workspaceId: 1, csrf: 'csrf', revision: 1, skills: [{ id: 'summary', enabled: true }] },
    ])
    assert.equal(await mixed.evaluate(() => window.__saveCalls), undefined)
    await mixed.evaluate(() => {
      window.__fixture.initialExceptions = { ...window.__fixture.initialExceptions, revision: 2 }
      return window.__invalidate()
    })
    await mixed.goBack()
    await exception.waitFor()
    assert.ok(await exception.isChecked())
    await mixed.evaluate(() => window.__leave())
    await discard.click()
    await mixed.getByText('Home', { exact: true }).waitFor()
    await mixed.goBack()
    await exception.waitFor()
    assert.equal(await exception.isChecked(), false)
    assert.equal(await mixed.evaluate(() => window.__saveCalls), undefined)
    await exception.check()
    await mixed.evaluate(() => { window.__fixture['workspace-ai-exceptions'] = 'denied'; return window.__refresh() })
    await exception.waitFor({ state: 'detached' })
    await mixed.evaluate(() => window.__leave())
    await mixed.getByText('Home', { exact: true }).waitFor()
    await mixed.close()

    const stale = await browser.newPage({ viewport: VIEWPORT })
    await stale.addInitScript((fixture) => { window.__fixture = fixture }, {
      initialExceptions: exceptionsFixture(),
      responses: [
        { status: 409, exceptions: null, problem: { code: 'ai-exceptions-stale' } },
        { status: 422, exceptions: null, problem: { code: 'ai-settings-invalid' } },
      ],
    })
    await stale.goto(base)
    const checkbox = stale.locator(`#ai-exception-action-${action}`)
    await checkbox.waitFor({ state: 'attached', timeout: 5000 })
    assert.equal(await checkbox.isChecked(), false)
    await checkbox.check()
    await stale.getByRole('button', { name: 'Add grant' }).click()
    const staleGrantDialog = stale.getByRole('dialog')
    await staleGrantDialog.waitFor({ state: 'visible', timeout: 5000 })
    await staleGrantDialog.locator('#ai-exception-grant-member').click()
    await stale.getByRole('option', { name: 'Exception Member (member@example.com)', exact: true }).click()
    await staleGrantDialog.locator('#ai-exception-grant-action').click()
    await stale.getByRole('option', { name: 'Delete a custom-field choice option', exact: true }).click()
    await staleGrantDialog.getByRole('button', { name: 'Add grant' }).click()
    await stale.getByRole('button', { name: 'Review exception changes' }).click()
    const dialog = stale.getByRole('dialog')
    await dialog.waitFor({ state: 'visible', timeout: 5000 })
    assert.match(await dialog.innerText(), /Actions to enable/)
    assert.match(await dialog.innerText(), /Exception Member — Delete a custom-field choice option/)
    await stale.getByRole('button', { name: 'Confirm and save exceptions' }).click()

    const alert = stale.getByRole('alert')
    await alert.waitFor({ state: 'visible', timeout: 5000 })
    assert.match(await alert.innerText(), /Approval exception settings changed while you were saving\. Your unsaved selections are kept; reload the settings to review the current state\./)
    assert.equal(await stale.evaluate(() => document.activeElement?.getAttribute('role') === 'alert'), true)
    assert.equal(await checkbox.isChecked(), true)
    assert.equal(await stale.evaluate(() => window.__fetches ?? 0), 0)
    const saves = await stale.evaluate(() => window.__saveCalls)
    assert.deepEqual(saves[0].enabledActions, [action])
    assert.deepEqual(saves[0].grants, [{ userId: 7, action }])
    await stale.getByRole('button', { name: 'Review exception changes' }).click()
    await stale.getByRole('dialog').waitFor({ state: 'visible', timeout: 5000 })
    assert.match(await stale.getByRole('dialog').innerText(), /Member grants to add/)
    assert.match(await stale.getByRole('dialog').innerText(), /Exception Member — Delete a custom-field choice option/)
    await stale.getByRole('button', { name: 'Confirm and save exceptions' }).click()
    await stale.waitForFunction(() => document.querySelector('[role=alert]')?.textContent?.includes('Choose a valid current member and an enabled action.'))
    assert.equal(await checkbox.isChecked(), true)
    await stale.close()

    const saved = await browser.newPage({ viewport: VIEWPORT })
    await saved.addInitScript((fixture) => { window.__fixture = fixture }, {
      initialExceptions: exceptionsFixture(),
      responses: [{
        status: 200,
        problem: null,
        exceptions: exceptionsFixture({
          enabled: true,
          revision: 2,
          grants: [{ userId: 7, action, catalogVersion: '2026-12-16.1', grantedAt: '2026-12-16T00:00:00Z', active: true, stale: false }],
        }),
      }],
    })
    await saved.goto(base)
    const savedCheckbox = saved.locator(`#ai-exception-action-${action}`)
    await savedCheckbox.waitFor({ state: 'attached', timeout: 5000 })
    await savedCheckbox.check()
    await saved.getByRole('button', { name: 'Add grant' }).click()
    const savedGrantDialog = saved.getByRole('dialog')
    await savedGrantDialog.waitFor({ state: 'visible', timeout: 5000 })
    await savedGrantDialog.locator('#ai-exception-grant-member').click()
    await saved.getByRole('option', { name: 'Exception Member (member@example.com)', exact: true }).click()
    await savedGrantDialog.locator('#ai-exception-grant-action').click()
    await saved.getByRole('option', { name: 'Delete a custom-field choice option', exact: true }).click()
    await savedGrantDialog.getByRole('button', { name: 'Add grant' }).click()
    await saved.getByRole('button', { name: 'Review exception changes' }).click()
    await saved.getByRole('button', { name: 'Confirm and save exceptions' }).click()
    await saved.waitForFunction(() => document.querySelector('[role=status]')?.textContent?.includes('Approval exception settings saved.'))
    assert.equal(await savedCheckbox.isChecked(), true)
    assert.match(await saved.locator('section[aria-labelledby="ai-exceptions-heading"]').innerText(), /Exception Member[\s\S]*Delete a custom-field choice option/)
    assert.match(await saved.locator('section[aria-labelledby="ai-exceptions-heading"]').innerText(), /Active/)
    await saved.close()
  } finally {
    await browser?.close()
    await server.close()
    rmSync(cacheDir, { recursive: true, force: true })
  }
})
