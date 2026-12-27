import { Link, createFileRoute, getRouteApi } from '@tanstack/react-router'
import { RoutePending, InvalidIdScreen } from '../../../../../lib/route-boundaries'
import { parseRouteId } from '../../../../../lib/route-id'
import { createLabels, withCommonLabels, useLabels } from '../../../../../lib/locale'
import { useSuspenseQuery } from '@tanstack/react-query'
import { transactionSettingsOptions, type TransactionSettingsView } from '../../../../../server/transaction-settings'
import { PageHeader } from '../../../../../components/PageHeader'
import { panelVariants } from '../../../../../components/ui/panel'
import { headingPageClass, headingSectionClass, pageStackClass } from '../../../../../lib/table-classes'
import { SettingsTabs } from '../../../../../settings/SettingsTabs'
import { factsFromWorkspace } from '../../../../../settings/facts'
import { defineSettingsScope, defineSettingsPage } from '../../../../../settings/types'


const LABELS = withCommonLabels({
    title: 'Manage transactions', subtitle: 'Workspace setup',
    back: 'Back to transactions',
    methods: 'Manage payment methods',
    methodHelp: 'The method tells you how you paid. The account tells you where the money came from. Disabled methods remain on past entries but cannot be used for new entries.',
    categories: 'Manage expense categories',
    categoryHelp: 'Archived categories remain on past entries but cannot be used for new entries.',
    moneyNav: 'Money', settingsTab: 'Transaction settings', categoriesTab: 'Expense categories', paymentMethodsTab: 'Payment methods',
    permissions: 'Your permissions',
    allowed: 'Allowed', notAllowed: 'Not allowed',
    readMethods: 'Payment methods: read', createMethod: 'Payment methods: create', updateMethod: 'Payment methods: update',
    readCategories: 'Expense categories: read', createCategory: 'Expense categories: create',
    updateCategory: 'Expense categories: update', archiveCategory: 'Expense categories: archive',
    disabled: 'Transactions unavailable',
    disabledBody: 'Transactions are not enabled for this workspace.',
    signedOut: 'Sign in to view transaction settings.',
    denied: 'Transaction settings not available',
    unavailable: 'Transaction settings unavailable',
    unavailableBody: 'Transaction settings are not available.',
}, {
    title: 'Administrar transacciones', subtitle: 'Configuración del espacio de trabajo',
    back: 'Volver a transacciones',
    methods: 'Administrar métodos de pago',
    methodHelp: 'El método indica cómo pagaste. La cuenta indica de dónde salió el dinero. Los métodos deshabilitados se conservan en movimientos anteriores, pero no pueden usarse en movimientos nuevos.',
    categories: 'Administrar categorías de gastos',
    categoryHelp: 'Las categorías archivadas se conservan en movimientos anteriores, pero no pueden usarse en movimientos nuevos.',
    moneyNav: 'Dinero', settingsTab: 'Configuración de transacciones', categoriesTab: 'Categorías de gastos', paymentMethodsTab: 'Métodos de pago',
    permissions: 'Tus permisos',
    allowed: 'Permitido', notAllowed: 'No permitido',
    readMethods: 'Métodos de pago: lectura', createMethod: 'Métodos de pago: creación', updateMethod: 'Métodos de pago: actualización',
    readCategories: 'Categorías de gastos: lectura', createCategory: 'Categorías de gastos: creación',
    updateCategory: 'Categorías de gastos: actualización', archiveCategory: 'Categorías de gastos: archivado',
    disabled: 'Transacciones no disponibles',
    disabledBody: 'Las transacciones no están habilitadas para este espacio de trabajo.',
    signedOut: 'Inicia sesión para ver los ajustes de transacciones.',
    denied: 'Ajustes de transacciones no disponibles',
    unavailable: 'Ajustes de transacciones no disponibles',
    unavailableBody: 'Los ajustes de transacciones no están disponibles.',
  })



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
  loader: async ({ params, context }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) return { status: 'denied' as const }
    // QUERY-17: transaction settings are critical page data, so await (no
    // .catch noop); a failed load propagates to the error boundary as
    // before. Signed-out/denied/unavailable guards stay in the component.
    return context.queryClient.query(transactionSettingsOptions({ workspaceId }))
  },
  pendingComponent: RoutePending,
  component: TransactionSettingsPage,
})



function permissionRows(settings: Extract<TransactionSettingsView, { status: 'ok' }>) {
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
  const params = Route.useParams()
  const routeWorkspaceId = Number(params.workspaceId)
  const labels = useLabels(LABELS)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id guard renders here, before any loader-dependent render,
  // instead of querying. The loader still early-returns the same
  // 'denied' for invalid ids (untouched), so InvalidIdScreen shows
  // exactly today's denied screen. Valid ids render via
  // TransactionSettingsContent, whose options the loader already
  // prefetched through queryClient.query.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  return <TransactionSettingsContent workspaceIdNum={routeWorkspaceId} />
}

function TransactionSettingsContent({ workspaceIdNum }: { workspaceIdNum: number }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited), so SSR dehydrated entry /
  // client-nav loader await resolve synchronously at commit; any cold
  // suspend is covered by pendingComponent inside the shell.
  // signed-out/denied/unavailable arrive here as resolved values (loader
  // does not redirect on this route) and keep their renders below.
  const { data } = useSuspenseQuery(transactionSettingsOptions({ workspaceId: workspaceIdNum }))
  const labels = useLabels(LABELS)
  const current = rootApi.useLoaderData()?.shell?.currentWorkspace
  const facts = factsFromWorkspace(current)

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className={headingPageClass}>{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className="underline underline-offset-4" to="/">{labels.home}</Link>
        </p>
      </main>
    )
  }
  if (data.status === 'denied') {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  if (data.status === 'unavailable') {
    return (
      <main role="alert">
        <h1 className={headingPageClass}>{labels.unavailable}</h1>
        <p className="mt-2">{labels.unavailableBody}</p>
      </main>
    )
  }

  const transactionSettings = data
  const showMethods = transactionSettings.canReadMethods || transactionSettings.canCreateMethod
  const showCategories = transactionSettings.canReadCategories || transactionSettings.canCreateCategory

  if (!transactionSettings.transactionsEnabled) {
    return (
      <main role="alert">
        <h1 className={headingPageClass}>{labels.disabled}</h1>
        <p className="mt-2">{labels.disabledBody}</p>
      </main>
    )
  }

  return (
    <div className={pageStackClass}>
      <p>
        <Link className="underline underline-offset-4" to="/workspaces/$workspaceId/transactions" params={{ workspaceId: String(transactionSettings.workspaceId) }}>{labels.back}</Link>
      </p>
      <PageHeader title={labels.title} description={labels.subtitle} />

      {current && String(current.id) === String(transactionSettings.workspaceId) ? (
        <SettingsTabs
          workspaceId={String(transactionSettings.workspaceId)}
          scope="transactions"
          facts={facts}
          navLabel={labels.moneyNav}
          variant="pill"
        />
      ) : null}

      {showMethods || showCategories ? (
        <ul className="flex flex-col gap-2">
          {showMethods ? (
            <li>
              <h2 className={headingSectionClass}><Link className="underline" to="/workspaces/$workspaceId/settings/transactions/payment-methods" params={{ workspaceId: String(transactionSettings.workspaceId) }}>{labels.methods}</Link></h2>
              <p className="mt-1">{labels.methodHelp}</p>
            </li>
          ) : null}
          {showCategories ? (
            <li>
              <h2 className={headingSectionClass}><Link className="underline" to="/workspaces/$workspaceId/settings/transactions/categories" params={{ workspaceId: String(transactionSettings.workspaceId) }}>{labels.categories}</Link></h2>
              <p className="mt-1">{labels.categoryHelp}</p>
            </li>
          ) : null}
        </ul>
      ) : null}

      <section aria-labelledby="transaction-permissions-heading" className={panelVariants({ className: 'p-0' })}>
        <div className="p-6 sm:p-8">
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
