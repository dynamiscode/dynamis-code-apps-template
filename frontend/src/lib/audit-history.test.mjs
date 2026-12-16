import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import {
  AUDIT_DECISION_LABELS,
  AUDIT_MODE_LABELS,
  AUDIT_OUTCOME_LABELS,
  auditApprovalDecisionKey,
  auditApprovalDecisionLabel,
  auditModeKey,
  auditModeLabel,
  auditOperation,
  auditOutcomeKey,
  auditOutcomeLabel,
  isAIAuditEvent,
} from './audit-history.ts'

test('English and Spanish audit labels have exact key parity', () => {
  for (const labels of [AUDIT_OUTCOME_LABELS, AUDIT_DECISION_LABELS, AUDIT_MODE_LABELS]) {
    assert.deepEqual(Object.keys(labels.en).sort(), Object.keys(labels.es).sort())
    for (const locale of ['en', 'es']) {
      for (const value of Object.values(labels[locale])) {
        assert.equal(typeof value, 'string')
        assert.ok(value.trim().length > 0)
      }
    }
  }
})

test('AI outcomes distinguish successful, failed, denied, pending, unknown, canceled and stopped values', () => {
  assert.equal(auditOutcomeKey('success'), 'success')
  assert.equal(auditOutcomeKey('successful'), 'success')
  assert.equal(auditOutcomeKey('failure'), 'failed')
  assert.equal(auditOutcomeKey('failed'), 'failed')
  assert.equal(auditOutcomeKey('denied'), 'denied')
  assert.equal(auditOutcomeKey('pending'), 'pending')
  assert.equal(auditOutcomeKey('unknown'), 'unknown')
  assert.equal(auditOutcomeKey('canceled'), 'canceled')
  assert.equal(auditOutcomeKey('stopped'), 'stopped')
  assert.equal(auditOutcomeLabel('success', 'en'), 'Successful')
  assert.equal(auditOutcomeLabel('failed', 'en'), 'Failed')
  assert.equal(auditOutcomeLabel('pending', 'es'), 'Pendiente')
  assert.equal(auditOutcomeLabel('denied', 'es'), 'Denegado')
  assert.equal(auditOutcomeLabel('unknown', 'en'), 'Unknown')
})

test('legacy, empty or unexpected outcomes degrade to unknown rather than implying success', () => {
  for (const value of ['', '  ', 'legacy-value', 'committed']) {
    assert.equal(auditOutcomeKey(value), 'unknown')
    assert.equal(auditOutcomeLabel(value, 'en'), 'Unknown')
    assert.equal(auditOutcomeLabel(value, 'es'), 'Desconocido')
  }
})

test('approval decisions normalize to accessible labels without echoing unknown metadata', () => {
  assert.equal(auditApprovalDecisionKey('approve'), 'approved')
  assert.equal(auditApprovalDecisionKey('approved'), 'approved')
  assert.equal(auditApprovalDecisionKey('reject'), 'rejected')
  assert.equal(auditApprovalDecisionKey('auto'), 'auto')
  assert.equal(auditApprovalDecisionKey('pending'), 'pending')
  assert.equal(auditApprovalDecisionKey('canceled'), 'canceled')
  assert.equal(auditApprovalDecisionKey('superseded'), 'superseded')
  assert.equal(auditApprovalDecisionLabel('approve', 'en'), 'Approved')
  assert.equal(auditApprovalDecisionLabel('reject', 'es'), 'Rechazado')
  assert.equal(auditApprovalDecisionLabel('auto', 'en'), 'Automatic')
  assert.equal(auditApprovalDecisionKey('approve\ninjected'), '')
  assert.equal(auditApprovalDecisionLabel('approve\ninjected', 'en'), '')
  assert.equal(auditApprovalDecisionLabel('', 'en'), '')
})

test('action modes normalize to accessible labels and reject unknown values', () => {
  assert.equal(auditModeKey('require_approval'), 'requireApproval')
  assert.equal(auditModeKey('auto'), 'auto')
  assert.equal(auditModeKey('unrestricted'), 'unrestricted')
  assert.equal(auditModeLabel('require_approval', 'en'), 'Require approval')
  assert.equal(auditModeLabel('require_approval', 'es'), 'Requiere aprobación')
  assert.equal(auditModeLabel('auto', 'en'), 'Auto')
  assert.equal(auditModeLabel('unrestricted', 'es'), 'Sin restricciones')
  assert.equal(auditModeKey('auto\ninjected'), '')
  assert.equal(auditModeLabel('', 'en'), '')
})

test('AI events and operations degrade safely for legacy rows', () => {
  assert.equal(isAIAuditEvent({ aiAction: true, eventType: 'custom.event' }), true)
  assert.equal(isAIAuditEvent({ aiAction: false, eventType: 'assistant.tool.executed' }), true)
  assert.equal(isAIAuditEvent({ eventType: 'assistant.approval.executed' }), true)
  assert.equal(isAIAuditEvent({ aiAction: false, eventType: 'workspace.member.added' }), false)
  assert.equal(auditOperation({ operation: 'clients_update_v1', action: 'assistant.approval.approve' }), 'clients_update_v1')
  assert.equal(auditOperation({ operation: '', action: 'clients_list_v1' }), 'clients_list_v1')
  assert.equal(auditOperation({ operation: '  ', action: 'clients_list_v1' }), 'clients_list_v1')
  assert.equal(auditOperation({ action: 'legacy_action' }), 'legacy_action')
})
