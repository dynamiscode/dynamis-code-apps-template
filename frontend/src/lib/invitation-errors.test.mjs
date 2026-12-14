import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { invitationFieldErrors } from './invitation-errors.ts'
import { invitationFieldErrors as starterFieldErrors } from '../../../internal/scaffold/starter/base/frontend/src/lib/invitation-errors.ts'

test('localizes invitation validation fields without changing other errors', () => {
  const problem = { code: 'invitation-invalid', fields: { roleIds: 'Select a role.', email: 'Invalid email.' } }
  assert.deepEqual(invitationFieldErrors(problem, 'es'), {
    roleIds: 'Selecciona al menos un rol disponible del espacio de trabajo.',
    email: 'Introduce una dirección de correo válida.',
  })
  assert.deepEqual(starterFieldErrors(problem, 'es'), invitationFieldErrors(problem, 'es'))
  assert.deepEqual(invitationFieldErrors(problem, 'en'), problem.fields)
  assert.deepEqual(invitationFieldErrors({ ...problem, code: 'other' }, 'es'), problem.fields)
})
