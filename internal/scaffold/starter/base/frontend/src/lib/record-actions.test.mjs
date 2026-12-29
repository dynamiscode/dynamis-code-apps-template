import { expect, test } from 'bun:test'
import { readFileSync } from 'node:fs'
import ts from 'typescript'
import { recordAction, entityAction, RECORD_ENTITY_OPERATIONS } from './record-actions.tsx'

test('entity action operations exist in the generated private UI contract', () => {
  const schema = new URL('../server/private-ui-schema.d.ts', import.meta.url)
  const source = ts.createSourceFile(schema.pathname, readFileSync(schema, 'utf8'), ts.ScriptTarget.Latest)
  const paths = source.statements.find((node) => ts.isInterfaceDeclaration(node) && node.name.text === 'paths')
  expect(paths).toBeDefined()

  const operationIds = new Set()
  for (const path of paths.members) {
    if (!path.type || !ts.isTypeLiteralNode(path.type)) continue
    for (const method of path.type.members) {
      const type = method.type
      if (!type || !ts.isIndexedAccessTypeNode(type) || type.objectType.getText(source) !== 'operations') continue
      const index = type.indexType
      if (ts.isLiteralTypeNode(index) && ts.isStringLiteral(index.literal)) {
        operationIds.add(index.literal.text)
      }
    }
  }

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
