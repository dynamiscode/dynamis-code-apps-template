const spanishFields: Record<string, string> = {
  email: 'Introduce una dirección de correo válida.',
  role: 'Elige la condición de miembro o administrador.',
  roleIds: 'Selecciona al menos un rol disponible del espacio de trabajo.',
  lifetime: 'La duración de la invitación no es válida.',
  replaceInvitationId: 'La invitación que se va a reemplazar no es válida.',
}

export function invitationFieldErrors(problem: { code?: string; fields?: Record<string, string> } | null | undefined, locale: string): Record<string, string> {
  const fields = problem?.fields ?? {}
  if (locale !== 'es' || problem?.code !== 'invitation-invalid') return fields
  return Object.fromEntries(Object.keys(fields).map((key) => [key, Object.hasOwn(spanishFields, key) ? spanishFields[key] : 'Revisa este campo.']))
}
