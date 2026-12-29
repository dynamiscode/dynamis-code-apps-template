import { expect, test } from 'bun:test'
import { assistantDeletionDialogCopy, assistantRetentionCopy } from './assistant-retention.ts'

test('deletion confirmation explains the fixed 90-day rule, pending state and storage limits in both locales', () => {
  for (const locale of ['en', 'es']) {
    const copy = assistantRetentionCopy(locale)
    expect(copy.descriptionSuffix).toContain(locale === 'en' ? '90 days' : '90 días')
    expect(copy.deleteBody).toContain(locale === 'en' ? '90 days' : '90 días')
    expect(copy.deleteBody).toMatch(locale === 'en' ? /pending approval/i : /aprobación pendiente/i)
    expect(copy.deleteStorageNote).toMatch(locale === 'en' ? /backups/i : /copias de seguridad/i)
    expect(copy.deleteStorageNote).toMatch(locale === 'en' ? /provider logs/i : /registros del proveedor/i)
    expect(copy.deletePendingNotice).toMatch(locale === 'en' ? /Deletion pending/i : /Eliminación pendiente/i)
  }
})

test('deletion dialog copy distinguishes inactive, active and already pending states', () => {
  const inactive = assistantDeletionDialogCopy('en', 'Plan', false, false)
  expect(inactive.body).toContain('"Plan"')
  for (const locale of ['en', 'es']) {
    const title = "Plan $$ $& $` $'"
    expect(assistantDeletionDialogCopy(locale, title, false, false).body).toContain(`"${title}"`)
  }
  expect(inactive.body).toContain('90 days')
  expect(inactive.behavior).toMatch(/may wait/i)
  expect(inactive.storageNote).toMatch(/does not immediately erase/i)

  const active = assistantDeletionDialogCopy('en', 'Plan', false, true)
  expect(active.behavior).toMatch(/canceled first/i)
  expect(active.behavior).toMatch(/Deletion pending/i)

  const pending = assistantDeletionDialogCopy('en', 'Plan', true, false)
  expect(pending.body).toMatch(/pending reconciliation/i)
  expect(pending.body).toMatch(/remains inaccessible/i)

  const esPending = assistantDeletionDialogCopy('es', 'Plan', true, false)
  expect(esPending.body).toMatch(/reconciliación/i)
  expect(esPending.behavior).toMatch(/eliminación pendiente/i)
})
