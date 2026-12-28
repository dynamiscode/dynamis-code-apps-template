import { expect, test } from 'bun:test'
import { build } from 'vite'
import { launchBrowser } from '../../../scripts/browser-utils.mjs'

test('mounted forms isolate drafts across scope changes and unavailable storage', async () => {
  const output = await build({
    configFile: false, root: new URL('../../', import.meta.url).pathname, logLevel: 'error',
    build: { write: false, rollupOptions: { input: 'draft-fixture' } },
    plugins: [{
      name: 'draft-fixture',
      resolveId(id) { if (id === 'draft-fixture') return id },
      load(id) {
        if (id !== 'draft-fixture') return
        return `
          import { createElement } from 'react'
          import { useForm, useSelector } from '@tanstack/react-form'
          import { createRoot } from 'react-dom/client'
          import { flushSync } from 'react-dom'
          import { useFormDraft, clearStringDraft } from '/src/lib/form-draft.ts'
          function Form({ storageKey }) {
            const form = useForm({
              defaultValues: { name: '', notes: '' },
              onSubmit: () => clearStringDraft(storageKey),
            })
            const values = useSelector(form.store, state => state.values)
            function apply(next) {
              form.reset()
              for (const [name, value] of Object.entries(next)) {
                if (value) form.setFieldValue(name, value)
              }
            }
            const restored = useFormDraft({ storageKey, values, apply })
            window.edit = next => flushSync(() => apply(next))
            window.submit = () => form.handleSubmit()
            window.discard = () => { clearStringDraft(storageKey); form.reset() }
            window.snapshot = { values, restored }
            return createElement('input', { value: values.name, readOnly: true })
          }
          const root = createRoot(document.body)
          window.scope = storageKey => flushSync(() => root.render(createElement(Form, { storageKey })))
        `
      },
    }],
  })
  const browser = await launchBrowser()
  try {
    const page = await browser.newPage()
    await page.route('http://draft.test/', route => route.fulfill({ contentType: 'text/html', body: '<body></body>' }))
    await page.goto('http://draft.test/')
    await page.addScriptTag({ content: output.output[0].code })
    const scope = key => page.evaluate(async key => {
      window.scope(key)
      await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))
      return window.snapshot
    }, key)
    const empty = { values: { name: '', notes: '' }, restored: false }
    const original = { name: 'Ada', notes: 'Private' }
    await scope('first')
    await page.locator('input').focus()
    await page.evaluate(values => window.edit(values), original)
    expect(await scope('second')).toEqual(empty)
    expect(await page.evaluate(() => sessionStorage.getItem('second'))).toBeNull()
    expect(await scope('first')).toEqual({ values: original, restored: true })
    await page.evaluate(() => sessionStorage.setItem('partial', '{"name":"Lee","csrf":"ignored"}'))
    expect(await scope('partial')).toEqual({ values: { name: 'Lee', notes: '' }, restored: true })
    expect(await page.evaluate(() => document.activeElement.tagName)).toBe('INPUT')
    expect(await page.evaluate(() => JSON.parse(sessionStorage.getItem('partial')))).toEqual({ name: 'Lee', notes: '' })
    await page.evaluate(() => window.submit())
    expect(await scope(null)).toEqual(empty)
    expect(await scope('partial')).toEqual(empty)
    await page.evaluate(values => window.edit(values), original)
    await page.evaluate(() => window.discard())
    expect(await scope('first')).toEqual({ values: original, restored: true })
    expect(await page.evaluate(() => sessionStorage.getItem('partial'))).toBeNull()
    await page.evaluate(() => Object.defineProperty(window, 'sessionStorage', { value: undefined }))
    expect(await scope('unavailable')).toEqual(empty)
    await page.evaluate(values => window.edit(values), original)
    expect(await scope('unavailable')).toEqual({ values: original, restored: false })
  } finally {
    await browser.close()
  }
})
