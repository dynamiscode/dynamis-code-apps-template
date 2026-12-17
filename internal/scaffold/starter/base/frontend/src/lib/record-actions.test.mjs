import { expect, test } from 'bun:test'
import { readFileSync } from 'node:fs'
import { recordAction, entityAction, RECORD_ENTITY_OPERATIONS } from './record-actions.tsx'

const spec = JSON.parse(readFileSync(new URL('../../../api/private-ui-openapi.json', import.meta.url), 'utf8'))
const operationIds = new Set(
  Object.values(spec.paths).flatMap((methods) =>
    Object.values(methods).map((operation) => operation?.operationId).filter(Boolean),
  ),
)

test('entity action operations exist in the generated private UI OpenAPI contract', () => {
  for (const [entity, operations] of Object.entries(RECORD_ENTITY_OPERATIONS)) {
    for (const [action, operationId] of Object.entries(operations)) {
      expect(operationIds.has(operationId), `${entity}.${action} -> ${operationId}`).toBe(true)
    }
  }
})

test('shared action metadata owns risk, destructive styling and contract provenance', () => {
  const remove = entityAction('conversation', 'delete', { label: 'Delete' })
  expect(remove).toMatchObject({
    value: 'delete',
    label: 'Delete',
    destructive: true,
    risk: 'write',
    operationId: 'deleteAssistantConversation',
  })
  expect(remove.icon).toBeTruthy()

  const open = entityAction('client', 'open', { label: 'Open', href: '/clients/c1', onSelect: () => undefined })
  expect(open).toMatchObject({
    value: 'open',
    href: '/clients/c1',
    destructive: undefined,
    risk: 'read',
    operationId: 'getClientDetail',
  })
  expect(open.icon).toBeTruthy()

  expect(recordAction('archive', { label: 'Archive' }).destructive).toBeUndefined()
  expect(recordAction('archive', { label: 'Archive' }).risk).toBe('write')
  expect(recordAction('rotate', { label: 'Rotate' }).destructive).toBeUndefined()
})
