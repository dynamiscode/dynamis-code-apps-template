import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { eventName } from './event-names.ts'

test('audit and delivery names use the active locale and leave unknown codes intact', () => {
  assert.equal(eventName('workspace_audit_list', 'es'), 'Consultar historial de auditoría')
  assert.equal(eventName('webhook_deliveries_list', 'en'), 'View delivery history')
  assert.equal(eventName('client.created', 'es'), 'Crear cliente')
  assert.equal(eventName('workspace.member.role_changed', 'es'), 'Cambiar rol del miembro')
  assert.equal(eventName('workspace.member.roles_changed', 'en'), 'Change member roles')
  assert.equal(eventName('invitation.revoke', 'en'), 'Revoke invitation')
  assert.equal(eventName('invitation.revoked', 'es'), 'Revocar invitación')
  assert.equal(eventName('managed_workspace_invitation.declined', 'en'), 'Managed workspace invitation declined')
  assert.equal(eventName('custom.unknown', 'es'), undefined)
  assert.equal(eventName('constructor', 'en'), undefined)
})
