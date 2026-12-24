import { expect, mock, test } from 'bun:test'
import React from 'react'
import { renderToStaticMarkup } from 'react-dom/server'

const fixture = () => globalThis.__emailFixture
const savedFlag = () => Boolean(globalThis.__emailSaved)

mock.module('@tanstack/react-form', () => ({
  useSelector: (store, selector) => selector(store),
}))

mock.module('@tanstack/react-router', () => ({
  createFileRoute: () => (options) => ({
    ...options,
    useParams: () => ({ workspaceId: '1' }),
    useSearch: () => ({ saved: savedFlag(), error: undefined }),
  }),
  Link: ({ children }) => React.createElement('a', null, children),
}))

mock.module('@tanstack/react-query', () => ({
  useSuspenseQuery: () => ({ data: { status: 'ok', email: fixture(), csrf: 'csrf' } }),
  useQueryClient: () => ({ invalidateQueries: async () => {} }),
}))

mock.module('../../../../server/workspace-email', () => ({
  workspaceEmailSettingsOptions: () => ({ queryKey: ['email'], queryFn: async () => ({}) }),
  updateWorkspaceEmailSettings: async () => ({ status: 200, email: fixture(), problem: null }),
  updateWorkspaceEmailOperationalApproval: async () => ({ status: 200, email: fixture(), problem: null }),
}))

mock.module('../../../../lib/locale', () => ({
  withCommonLabels: (en, es) => ({ en, es: { ...en, ...(es || {}) } }),
  useLabels: (dict) => dict.en,
}))

mock.module('../../../../lib/route-boundaries', () => ({
  RoutePending: () => null,
  InvalidIdScreen: () => null,
}))

mock.module('../../../../components/PageHeader', () => ({
  PageHeader: ({ title }) => React.createElement('h1', null, title),
}))

mock.module('../../../../components/HubTabs', () => ({
  HubTabs: () => null,
  communicationsTabs: () => [],
}))

mock.module('../../../../components/ClientFollowUpSettings', () => ({
  ClientFollowUpSettings: () => null,
}))

const input = (props) => React.createElement('input', { id: props.id, name: props.name, type: props.type || 'text' })
const PasswordInput = (props) => React.createElement('input', { id: props.id, name: props.name, type: 'password' })

mock.module('../../../../lib/app-form', () => ({
  FIELD_CLASS: '',
  busyFormOptions: (options) => options,
  submitMutation: async () => {},
  NativeSelectField: input,
  SelectField: input,
  PasswordField: PasswordInput,
  NumberField: input,
  useAppForm: () => ({
    store: { values: { provider: fixture()?.provider || 'smtp' } },
    setFieldValue: () => {},
    handleSubmit: async () => {},
    AppForm: ({ children }) => React.createElement('div', null, children),
    AppField: ({ children }) => React.createElement(React.Fragment, null, children({ TextField: input, PasswordField: PasswordInput })),
    SubmitButton: ({ children }) => React.createElement('button', { type: 'submit' }, children),
  }),
}))

mock.module('../../../../components/ui/alert', () => ({
  Alert: React.forwardRef(({ variant, children, ...props }, ref) => React.createElement('div', { ...props, ref }, children)),
}))

mock.module('../../../../components/ui/button', () => ({ buttonVariants: () => '' }))
mock.module('../../../../components/ui/panel', () => ({ panelVariants: () => '' }))
mock.module('../../../../lib/table-classes', () => ({ headingPageClass: '', pageStackClass: '', textLinkClass: '' }))

const { Route } = await import('./email')

const email = (overrides = {}) => ({
  workspaceId: 1,
  workspaceName: 'Workspace',
  role: 'owner',
  canRead: true,
  canUpdate: true,
  configured: true,
  provider: 'resend',
  senderAddress: 'mailer@example.com',
  senderName: '',
  host: '',
  port: 0,
  username: '',
  passwordSet: true,
  accountTokenSet: false,
  resendWebhookURL: '',
  resendWebhookSecretSet: false,
  senderDomainStatus: 'verified',
  effective: { configured: true, provider: 'resend', senderName: '', senderAddress: 'mailer@example.com', instanceDefault: false, managerName: '', locked: false },
  operationalApproval: {
    status: 'not_configured', effective: false, reason: 'operational-basis-missing', lawfulBasis: '', policyVersion: '',
    requiredPolicyVersion: '', requiredCategories: [], approvedByUserId: null, approvedAt: null, withdrawnByUserId: null,
    withdrawnAt: null, canManage: false, revision: 0,
  },
  ...overrides,
})

const render = () => renderToStaticMarkup(React.createElement(Route.component))

test('saved Resend key is shown as stored and webhook secret waits for the webhook URL', () => {
  globalThis.__emailSaved = false
  globalThis.__emailFixture = email()
  const withoutURL = render()
  expect(withoutURL).toContain('A Resend API key is stored. Leave blank to keep it.')
  expect(withoutURL).not.toContain('id="email-resend-webhook-secret"')

  globalThis.__emailFixture = email({ resendWebhookURL: 'https://erp.example/webhooks/resend/token', resendWebhookSecretSet: true })
  const withURL = render()
  expect(withURL).toContain('https://erp.example/webhooks/resend/token')
  expect(withURL).toContain('id="email-resend-webhook-secret"')
  expect(withURL).toContain('A webhook signing secret is stored. Leave blank to keep it.')
})

test('save confirmation renders beside the save button, not at the top', () => {
  globalThis.__emailSaved = true
  globalThis.__emailFixture = email({ resendWebhookURL: 'https://erp.example/webhooks/resend/token' })
  const html = render()
  const submit = html.indexOf('Check and save')
  const confirmation = html.indexOf('Email settings saved.')
  expect(submit).toBeGreaterThan(-1)
  expect(confirmation).toBeGreaterThan(submit)
})
