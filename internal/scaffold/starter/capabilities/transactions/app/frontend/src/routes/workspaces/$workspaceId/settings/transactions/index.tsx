import { cardClass } from '../../../../../components/ui/card'
import { createFileRoute, getRouteApi } from '@tanstack/react-router'
import { loadTransactionSettings } from '../../../../../server/transaction-settings'
import type { TransactionSettingsContext } from '../../../../../server/private-ui-types'
import { SettingsTabs } from '../../../../../settings/SettingsTabs'
import { factsFromWorkspace } from '../../../../../settings/facts'
import { defineSettingsScope, defineSettingsPage } from '../../../../../settings/types'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Manage transactions', subtitle: 'Workspace setup',
    back: 'Back to transactions',
    methods: 'Manage payment methods',
    methodHelp: 'Disabled methods remain on past entries but cannot be used for new entries.',
    categories: 'Manage expense categories',
    categoryHelp: 'Archived categories remain on past entries but cannot be used for new entries.',
    permissions: 'Your permissions',
    allowed: 'Allowed', notAllowed: 'Not allowed',
    readMethods: 'Payment methods: read', createMethod: 'Payment methods: create', updateMethod: 'Payment methods: update',
    readCategories: 'Expense categories: read', createCategory: 'Expense categories: create',
    updateCategory: 'Expense categories: update', archiveCategory: 'Expense categories: archive',
    disabled: 'Transactions unavailable',
    disabledBody: 'Transactions are not enabled for this workspace.',
    signedOut: 'Sign in to view transaction settings.',
    denied: 'Transaction settings not available',
    deniedBody: 'This workspace is not available with your current permissions.',
    unavailable: 'Transaction settings unavailable',
    unavailableBody: 'Transaction settings are not available.',
    home: 'Home',
  },
  es: {
    title: 'Administrar transacciones', subtitle: 'Configuración del espacio de trabajo',
    back: 'Volver a transacciones',
    methods: 'Administrar métodos de pago',
    methodHelp: 'Los métodos deshabilitados se conservan en movimientos anteriores, pero no pueden usarse en movimientos nuevos.',
    categories: 'Administrar categorías de gastos',
    categoryHelp: 'Las categorías archivadas se conservan en movimientos anteriores, pero no pueden usarse en movimientos nuevos.',
    permissions: 'Tus permisos',
    allowed: 'Permitido', notAllowed: 'No permitido',
    readMethods: 'Métodos de pago: lectura', createMethod: 'Métodos de pago: creación', updateMethod: 'Métodos de pago: actualización',
    readCategories: 'Categorías de gastos: lectura', createCategory: 'Categorías de gastos: creación',
    updateCategory: 'Categorías de gastos: actualización', archiveCategory: 'Categorías de gastos: archivado',
    disabled: 'Transacciones no disponibles',
    disabledBody: 'Las transacciones no están habilitadas para este espacio de trabajo.',
    signedOut: 'Inicia sesión para ver los ajustes de transacciones.',
    denied: 'Ajustes de transacciones no disponibles',
    deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    unavailable: 'Ajustes de transacciones no disponibles',
    unavailableBody: 'Los ajustes de transacciones no están disponibles.',
    home: 'Inicio',
  },
}

const rootApi = getRouteApi('__root__')

export const settingsScope = defineSettingsScope({
  id: 'transactions',
  path: '/workspaces/$workspaceId/settings/transactions',
  label: { en: 'Transactions', es: 'Transacciones' },
  job: {
    en: 'Transaction settings, categories and payment methods.',
    es: 'Configuración de transacciones, categorías y métodos de pago.',
  },
  order: 30,
  icon: 'transactions',
  feature: 'transactions',
})

export const settings = defineSettingsPage({ id: 'transactions', scope: 'transactions', path: '/workspaces/$workspaceId/settings/transactions', label: { en: 'Transaction settings', es: 'Configuración de transacciones' }, order: 301, icon: 'transactionSettings', gate: { feature: 'transactions', anyPermissions: ['payment_methods:read', 'payment_methods:create', 'payment_methods:update', 'expense_categories:read', 'expense_categories:create', 'expense_categories:update', 'expense_categories:archive'] } })
export const Route = createFileRoute('/workspaces/$workspaceId/settings/transactions/')({
  loader: ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'denied' as const })
    return loadTransactionSettings({ data: { workspaceId } })
  },
  component: TransactionSettingsPage,
})

function permissionRows(settings: TransactionSettingsContext) {
  return [
    { key: 'readMethods', allowed: settings.canReadMethods },
    { key: 'createMethod', allowed: settings.canCreateMethod },
    { key: 'updateMethod', allowed: settings.canUpdateMethod },
    { key: 'readCategories', allowed: settings.canReadCategories },
    { key: 'createCategory', allowed: settings.canCreateCategory },
    { key: 'updateCategory', allowed: settings.canUpdateCategory },
    { key: 'archiveCategory', allowed: settings.canArchiveCategory },
  ]
}

function TransactionSettingsPage() {
  const data = Route.useLoaderData()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <a className="underline underline-offset-4" href="/">{labels.home}</a>
        </p>
      </main>
    )
  }
  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }
  if (data.status === 'unavailable') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.unavailable}</h1>
        <p className="mt-2">{labels.unavailableBody}</p>
      </main>
    )
  }

  const transactionSettings = data.settings
  const base = `/workspaces/${transactionSettings.workspaceId}`
  const current = rootData?.shell?.currentWorkspace
  const facts = factsFromWorkspace(current)
  const showMethods = transactionSettings.canReadMethods || transactionSettings.canCreateMethod
  const showCategories = transactionSettings.canReadCategories || transactionSettings.canCreateCategory

  if (!transactionSettings.transactionsEnabled) {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.disabled}</h1>
        <p className="mt-2">{labels.disabledBody}</p>
      </main>
    )
  }

  return (
    <div className="flex flex-col gap-8">
      <p>
        <a className="underline underline-offset-4" href={`${base}/transactions`}>{labels.back}</a>
      </p>
      <header>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1 text-sm opacity-80">{labels.subtitle}</p>
      </header>

      {current && String(current.id) === String(transactionSettings.workspaceId) ? (
        <SettingsTabs
          workspaceId={String(transactionSettings.workspaceId)}
          scope="transactions"
          facts={facts}
          navLabel={labels.title}
          variant="pill"
        />
      ) : null}

      {showMethods || showCategories ? (
        <ul className="grid list-none gap-4 p-0 sm:grid-cols-2">
          {showMethods ? (
            <li>
              <a className={`${cardClass} block`} href={`${base}/settings/transactions/payment-methods`}>
                <span className="flex flex-col gap-2 p-6">
                  <span className="text-lg font-semibold">{labels.methods}</span>
                  <span>{labels.methodHelp}</span>
                </span>
              </a>
            </li>
          ) : null}
          {showCategories ? (
            <li>
              <a className={`${cardClass} block`} href={`${base}/settings/transactions/categories`}>
                <span className="flex flex-col gap-2 p-6">
                  <span className="text-lg font-semibold">{labels.categories}</span>
                  <span>{labels.categoryHelp}</span>
                </span>
              </a>
            </li>
          ) : null}
        </ul>
      ) : null}

      <section aria-labelledby="transaction-permissions-heading" className={cardClass}>
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h2 id="transaction-permissions-heading" className="text-xl font-bold">{labels.permissions}</h2>
          <ul className="mt-4 flex flex-col gap-2">
            {permissionRows(transactionSettings).map((row) => (
              <li key={row.key} className="flex flex-wrap items-baseline justify-between gap-2">
                <span>{labels[row.key]}</span>
                <span>{row.allowed ? labels.allowed : labels.notAllowed}</span>
              </li>
            ))}
          </ul>
        </div>
      </section>
    </div>
  )
}
