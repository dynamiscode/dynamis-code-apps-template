import { Link, createFileRoute, getRouteApi } from '@tanstack/react-router'
import { useSuspenseQuery } from '@tanstack/react-query'
import { transactionSettingsOptions, type TransactionSettingsView } from '../../../../../server/transaction-settings'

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

// ROUTER-16 pattern (audit): outlet-local skeleton; the root AppShell
// chrome stays mounted while this route's loader/suspense settles.
function RoutePending() {
  return (
    <div aria-busy="true" className="mx-auto max-w-xl p-6">
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <span className="sr-only">Loading…</span>
    </div>
  )
}

export const Route = createFileRoute('/workspaces/$workspaceId/settings/transactions/')({
  loader: async ({ params, context }) => {
    const workspaceId = Number(params.workspaceId)
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return { status: 'denied' as const }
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
  const loaderData = Route.useLoaderData()
  const params = Route.useParams()
  const routeWorkspaceId = Number(params.workspaceId)
  // QUERY-10 (audit pattern): useSuspenseQuery has no `enabled`, so the
  // invalid-id case (never prefetched by the loader) branches to the
  // loader-provided denied view here instead of querying. Valid ids
  // render via TransactionSettingsContent, whose options the loader
  // already prefetched through queryClient.query.
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <TransactionSettingsStatusView data={loaderData} />
  }
  return <TransactionSettingsContent workspaceIdNum={routeWorkspaceId} />
}

function TransactionSettingsStatusView({ data }: { data: TransactionSettingsView }) {
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className="underline underline-offset-4" to="/">{labels.home}</Link>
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
  return null
}

function TransactionSettingsContent({ workspaceIdNum }: { workspaceIdNum: number }) {
  // QUERY-10: useSuspenseQuery over the same options the loader prefetched
  // via queryClient.query (mandatory, awaited), so SSR dehydrated entry /
  // client-nav loader await resolve synchronously at commit; any cold
  // suspend is covered by pendingComponent inside the shell.
  // signed-out/denied/unavailable arrive here as resolved values (loader
  // does not redirect on this route) and keep their renders below.
  const { data } = useSuspenseQuery(transactionSettingsOptions({ workspaceId: workspaceIdNum }))
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className="underline underline-offset-4" to="/">{labels.home}</Link>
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

  const settings = data
  const showMethods = settings.canReadMethods || settings.canCreateMethod
  const showCategories = settings.canReadCategories || settings.canCreateCategory

  if (!settings.transactionsEnabled) {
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
        <Link className="underline underline-offset-4" to="/workspaces/$workspaceId/transactions" params={{ workspaceId: String(settings.workspaceId) }}>{labels.back}</Link>
      </p>
      <header>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1 text-sm opacity-80">{labels.subtitle}</p>
      </header>

      {showMethods || showCategories ? (
        <ul className="grid list-none gap-4 p-0 sm:grid-cols-2">
          {showMethods ? (
            <li>
              <Link className="block rounded-lg border bg-card text-card-foreground shadow-xl" to="/workspaces/$workspaceId/settings/transactions/payment-methods" params={{ workspaceId: String(settings.workspaceId) }}>
                <span className="flex flex-col gap-2 p-6">
                  <span className="text-lg font-semibold">{labels.methods}</span>
                  <span>{labels.methodHelp}</span>
                </span>
              </Link>
            </li>
          ) : null}
          {showCategories ? (
            <li>
              <Link className="block rounded-lg border bg-card text-card-foreground shadow-xl" to="/workspaces/$workspaceId/settings/transactions/categories" params={{ workspaceId: String(settings.workspaceId) }}>
                <span className="flex flex-col gap-2 p-6">
                  <span className="text-lg font-semibold">{labels.categories}</span>
                  <span>{labels.categoryHelp}</span>
                </span>
              </Link>
            </li>
          ) : null}
        </ul>
      ) : null}

      <section aria-labelledby="transaction-permissions-heading" className="rounded-lg border bg-card text-card-foreground shadow-xl">
        <div className="p-6 sm:p-8">
          <h2 id="transaction-permissions-heading" className="text-xl font-bold">{labels.permissions}</h2>
          <ul className="mt-4 flex flex-col gap-2">
            {permissionRows(settings).map((row) => (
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
