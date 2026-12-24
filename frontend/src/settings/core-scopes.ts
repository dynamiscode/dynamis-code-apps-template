import { defineSettingsScope, type SettingsScopeMeta } from './types'

// Admin scopes owned by the base template. Feature scopes are declared by
// their hub or page route files.
export const coreScopes: readonly SettingsScopeMeta[] = [
  defineSettingsScope({
    id: 'workspace',
    label: { en: 'Workspace', es: 'Espacio de trabajo' },
    job: {
      en: 'Name, currencies, stages, fields and intake for this workspace.',
      es: 'Nombre, monedas, etapas, campos y admisión de este espacio de trabajo.',
    },
    order: 10,
    icon: 'workspace',
  }),
  defineSettingsScope({
    id: 'people',
    label: { en: 'People & access', es: 'Personas y acceso' },
    job: { en: 'Members, invitations and roles.', es: 'Miembros, invitaciones y roles.' },
    order: 70,
    icon: 'people',
  }),
  defineSettingsScope({
    id: 'communications',
    label: { en: 'Communications', es: 'Comunicaciones' },
    job: {
      en: 'Email delivery and who may send intake and reminder mail.',
      es: 'Entrega de correo y quién puede enviar correos de admisión y recordatorios.',
    },
    order: 80,
    icon: 'communications',
  }),
  defineSettingsScope({
    id: 'integrations',
    label: { en: 'Integrations & access', es: 'Integraciones y acceso' },
    job: { en: 'Webhooks, provisioning and API tokens.', es: 'Webhooks, aprovisionamiento y tokens de API.' },
    order: 90,
    icon: 'integrations',
  }),
  defineSettingsScope({
    id: 'data',
    label: { en: 'Data & audit', es: 'Datos y auditoría' },
    job: {
      en: 'Export workspace and file data, review audit history.',
      es: 'Exporta datos del espacio y de archivos, revisa el historial de auditoría.',
    },
    order: 100,
    icon: 'data',
  }),
  defineSettingsScope({
    id: 'managed',
    label: { en: 'Managed workspaces', es: 'Espacios administrados' },
    order: 110,
    icon: 'managed',
  }),
  defineSettingsScope({
    id: 'danger',
    label: { en: 'Danger zone', es: 'Zona de peligro' },
    order: 120,
    icon: 'danger',
  }),
]
