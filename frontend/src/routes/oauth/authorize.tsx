import { useEffect, useRef, useState } from 'react'
import { useSelector } from '@tanstack/react-form'
import { createFileRoute, getRouteApi, Link, redirect } from '@tanstack/react-router'
import { useSuspenseQuery } from '@tanstack/react-query'
import { z } from 'zod'
import { Alert } from '../../components/ui/alert'
import { buttonVariants } from '../../components/ui/button'
import { useAppForm } from '../../lib/app-form'
import { decideOAuthAuthorize, oauthAuthorizeOptions } from '../../server/oauth-authorize'
import type { OAuthAuthorizeContext } from '../../server/private-ui-types'
type Locale = 'en' | 'es'

const LABELS: Record<Locale, {
  title: string; intro: string; client: string; scopes: string; workspace: string;
  help: string; approve: string; deny: string; home: string;
  unavailableTitle: string; unavailableText: string;
  invalidTitle: string; invalidText: string;
  forbiddenTitle: string; forbiddenText: string;
  decisionFailed: string; scopeLabels: Record<string, string>
}> = {
  en: {
    title: 'Authorize MCP client',
    intro: 'An MCP client asks for access to one of your workspaces.',
    client: 'Client', scopes: 'Requested access', workspace: 'Workspace',
    help: 'Choose the workspace this client may use. You can revoke access later. Only the selected workspace will be available, with the access shown above. Access remains subject to your workspace role and any conditions on it.',
    approve: 'Allow access', deny: 'Deny', home: 'Go to home',
    unavailableTitle: 'Authorization is unavailable',
    unavailableText: 'This authorization request cannot be completed because the authorization server is not available.',
    invalidTitle: 'Invalid request',
    invalidText: 'The authorization request is invalid. Ask the client to start a new authorization request.',
    forbiddenTitle: 'Request cannot be completed',
    forbiddenText: 'You do not have access to a workspace with the requested permissions.',
    decisionFailed: 'Unable to complete authorization. Please try again.',
    scopeLabels: {
      'resources:read': 'Read items', 'resources:write': 'Create, update, and delete items',
      'workspace:read': 'Read workspace settings and review management requests',
      'workspace:update': 'Update workspace settings and approve or reject management requests',
      'workspace:delete': 'Delete the workspace',
      'invitations:read': 'Read invitations and management grants',
      'invitations:create': 'Create invitations and request management grants',
      'clients:read': 'Read clients', 'clients:create': 'Create clients',
      'clients:update': 'Update clients', 'clients:archive': 'Archive clients',
      'clients:restore': 'Restore clients', 'clients:delete': 'Delete clients',
      'engagements:delete': 'Delete engagements',
      'client_fields:read': 'Read client fields', 'client_fields:create': 'Create client fields and options',
      'client_fields:archive': 'Archive client fields', 'client_fields:restore': 'Restore client fields',
      'client_fields:delete': 'Delete client fields and options',
      'transactions:read': 'Read transactions', 'transactions:create': 'Create transactions',
      'transactions:update': 'Update transactions', 'transactions:void': 'Void transactions',
      'transaction_totals:read': 'Read transaction totals',
      'payment_methods:read': 'Read payment methods', 'payment_methods:create': 'Create payment methods',
      'payment_methods:update': 'Update payment methods',
      'expense_categories:read': 'Read expense categories', 'expense_categories:create': 'Create expense categories',
      'expense_categories:update': 'Update expense categories', 'expense_categories:archive': 'Archive expense categories',
      'currencies:read': 'Read currencies',
    },
  },
  es: {
    title: 'Autorizar cliente MCP',
    intro: 'Un cliente MCP solicita acceso a uno de sus espacios de trabajo.',
    client: 'Cliente', scopes: 'Acceso solicitado', workspace: 'Espacio de trabajo',
    help: 'Elija el espacio de trabajo que este cliente puede usar. Puede revocar el acceso más tarde. Solo estará disponible el espacio de trabajo seleccionado, con el nivel de acceso indicado. El acceso sigue sujeto a su rol en el espacio de trabajo y a sus condiciones.',
    approve: 'Permitir acceso', deny: 'Denegar', home: 'Ir al inicio',
    unavailableTitle: 'La autorización no está disponible',
    unavailableText: 'Esta solicitud de autorización no se puede completar porque el servidor de autorización no está disponible.',
    invalidTitle: 'Solicitud no válida',
    invalidText: 'La solicitud de autorización no es válida. Pida al cliente que inicie una nueva solicitud de autorización.',
    forbiddenTitle: 'No se puede completar la solicitud',
    forbiddenText: 'No tiene acceso a un espacio de trabajo con los permisos solicitados.',
    decisionFailed: 'No se pudo completar la autorización. Inténtelo de nuevo.',
    scopeLabels: {
      'resources:read': 'Leer elementos', 'resources:write': 'Crear, actualizar y eliminar elementos',
      'workspace:read': 'Leer ajustes del espacio y revisar solicitudes de gestión',
      'workspace:update': 'Actualizar ajustes del espacio y aprobar o rechazar solicitudes de gestión',
      'workspace:delete': 'Eliminar el espacio de trabajo',
      'invitations:read': 'Leer invitaciones y permisos de gestión',
      'invitations:create': 'Crear invitaciones y solicitar cambios de permisos de gestión',
      'clients:read': 'Leer clientes', 'clients:create': 'Crear clientes',
      'clients:update': 'Actualizar clientes', 'clients:archive': 'Archivar clientes',
      'clients:restore': 'Restaurar clientes', 'clients:delete': 'Eliminar clientes',
      'engagements:delete': 'Eliminar gestiones',
      'client_fields:read': 'Leer campos de clientes', 'client_fields:create': 'Crear campos y opciones de clientes',
      'client_fields:archive': 'Archivar campos de clientes', 'client_fields:restore': 'Restaurar campos de clientes',
      'client_fields:delete': 'Eliminar campos y opciones de clientes',
      'transactions:read': 'Leer transacciones', 'transactions:create': 'Crear transacciones',
      'transactions:update': 'Actualizar transacciones', 'transactions:void': 'Anular transacciones',
      'transaction_totals:read': 'Leer totales de transacciones',
      'payment_methods:read': 'Leer métodos de pago', 'payment_methods:create': 'Crear métodos de pago',
      'payment_methods:update': 'Actualizar métodos de pago',
      'expense_categories:read': 'Leer categorías de gastos', 'expense_categories:create': 'Crear categorías de gastos',
      'expense_categories:update': 'Actualizar categorías de gastos', 'expense_categories:archive': 'Archivar categorías de gastos',
      'currencies:read': 'Leer monedas',
    },
  },
}

const rootApi = getRouteApi('__root__')

// catch+prefault: missing/invalid/non-string -> undefined (key always present, as manual validator; '' kept)
const oauthAuthorizeSearchSchema = z.object({
  response_type: z.string().optional().catch(undefined).prefault(undefined),
  client_id: z.string().optional().catch(undefined).prefault(undefined),
  redirect_uri: z.string().optional().catch(undefined).prefault(undefined),
  code_challenge: z.string().optional().catch(undefined).prefault(undefined),
  code_challenge_method: z.string().optional().catch(undefined).prefault(undefined),
  resource: z.string().optional().catch(undefined).prefault(undefined),
  scope: z.string().optional().catch(undefined).prefault(undefined),
  state: z.string().optional().catch(undefined).prefault(undefined),
})

// QUERY-10/ROUTER-16 pattern (audit): outlet-local skeleton; root chrome
// stays mounted while this route's loader/suspense settles.
function RoutePending() {
  return (
    <div aria-busy="true" className="mx-auto max-w-xl p-6">
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <span className="sr-only">Loading…</span>
    </div>
  )
}

export const Route = createFileRoute('/oauth/authorize')({
  validateSearch: oauthAuthorizeSearchSchema,
  loaderDeps: ({ search }) => ({ search }),
  // QUERY-17: critical page data, awaited via queryClient.query; a failed
  // load propagates to the error boundary as before.
  loader: async ({ deps, location, context }) => {
    const result = await context.queryClient.query(oauthAuthorizeOptions(deps.search))
    if (result.status === 'signed-out') {
      throw redirect({ href: `/login?return_to=${encodeURIComponent(location.href)}` })
    }
    return result
  },
  pendingComponent: RoutePending,
  head: () => ({ meta: [{ title: 'Authorize MCP client' }] }),
  component: OAuthAuthorizePage,
})

function StatePage({ title, text, home, alert }: { title: string; text: string; home: string; alert?: boolean }) {
  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <h1 tabIndex={-1} autoFocus className="text-2xl font-bold">{title}</h1>
      <p role={alert ? 'alert' : undefined} className="mt-4">{text}</p>
      <p className="mt-6">
        <Link className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} to="/">{home}</Link>
      </p>
    </div>
  )
}

function OAuthAuthorizePage() {
  const loaderData = Route.useLoaderData()
  const search = Route.useSearch()
  // QUERY-10: useSuspenseQuery over same options loader prefetched via
  // queryClient.query (mandatory, awaited; key carries search identity).
  // Signed-out/invalid resolved values unchanged: refetch signed-out
  // keeps loader data, as before.
  const { data: queryData } = useSuspenseQuery(oauthAuthorizeOptions(search))
  const data = queryData && queryData.status !== 'signed-out' ? queryData : loaderData
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  if (data.status === 'unavailable') {
    return <StatePage title={labels.unavailableTitle} text={labels.unavailableText} home={labels.home} />
  }
  if (data.status === 'invalid') {
    return <StatePage title={labels.invalidTitle} text={labels.invalidText} home={labels.home} alert />
  }
  if (data.status === 'forbidden') {
    return <StatePage title={labels.forbiddenTitle} text={labels.forbiddenText} home={labels.home} alert />
  }

  return <ConsentForm labels={labels} context={data.context} csrf={data.csrf} />
}

type Labels = (typeof LABELS)[Locale]

function ConsentForm({ labels, context, csrf }: { labels: Labels; context: OAuthAuthorizeContext; csrf: string | null }) {
  const [error, setError] = useState<string | null>(null)
  const errorRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (error) errorRef.current?.focus()
  }, [error])

  const form = useAppForm({
    defaultValues: {
      workspaceId: context.workspaces[0]?.id ?? '',
      decision: 'approve' as 'approve' | 'deny',
    },
    onSubmit: async ({ value }) => {
      if (!csrf) {
        setError(labels.decisionFailed)
        return
      }
      setError(null)
      try {
        const result = await decideOAuthAuthorize({
          data: {
            decision: value.decision,
            workspaceId: value.decision === 'approve' ? value.workspaceId : '',
            clientId: context.params.clientId,
            redirectUri: context.params.redirectUri,
            codeChallenge: context.params.codeChallenge,
            codeChallengeMethod: context.params.codeChallengeMethod,
            resource: context.params.resource,
            scope: context.params.scope,
            state: context.params.state,
            csrf,
          },
        })
        if (result.status === 401) {
          window.location.href = `/login?return_to=${encodeURIComponent(window.location.href)}`
          return
        }
        // Go built and validated this redirect target; the browser only follows it.
        if (result.redirectUrl) {
          window.location.assign(result.redirectUrl)
          return
        }
        setError(labels.decisionFailed)
      } catch {
        setError(labels.decisionFailed)
      }
    },
  })
  const submitting = useSelector(form.store, (state) => state.isSubmitting)

  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <h1 className="text-2xl font-bold">{labels.title}</h1>
      <p className="mt-4">{labels.intro}</p>
      {error ? (
        <Alert ref={errorRef} tabIndex={-1} role="alert" variant="destructive" className="mt-4">
          <span>{error}</span>
        </Alert>
      ) : null}
      <dl className="mt-6 space-y-4">
        <div>
          <dt className="font-medium">{labels.client}</dt>
          <dd className="mt-1 break-words">{context.clientName}</dd>
        </div>
        <div>
          <dt className="font-medium">{labels.scopes}</dt>
          <dd className="mt-1">
            <ul className="list-disc ps-5">
              {context.scopes.map((scope) => (
                <li key={scope}>{labels.scopeLabels[scope] ?? scope}</li>
              ))}
            </ul>
          </dd>
        </div>
      </dl>
      <form method="post" action="/oauth/authorize" onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }} aria-busy={submitting} className="mt-6">
        <form.AppForm>
          <form.AppField name="workspaceId">
            {(field) => (
              <fieldset>
                <legend className="font-medium">{labels.workspace}</legend>
                <div className="mt-2 space-y-2">
                  {context.workspaces.map((workspace) => (
                    <label key={workspace.id} htmlFor={`workspace-${workspace.id}`} className="flex min-h-11 items-center gap-3">
                      <input
                        id={`workspace-${workspace.id}`}
                        type="radio"
                        name="workspace_id"
                        value={workspace.id}
                        required
                        checked={field.state.value === workspace.id}
                        onChange={() => field.handleChange(workspace.id)}
                        onBlur={field.handleBlur}
                        disabled={submitting}
                      />
                      <span className="break-words">{workspace.name}</span>
                    </label>
                  ))}
                </div>
              </fieldset>
            )}
          </form.AppField>
          <p className="mt-4 text-sm">{labels.help}</p>
          <div className="mt-6 flex flex-wrap gap-3">
            <form.SubmitButton name="decision" value="approve" onClick={() => form.setFieldValue('decision', 'approve')} className="min-h-11">
              {labels.approve}
            </form.SubmitButton>
            <form.SubmitButton name="decision" value="deny" formNoValidate onClick={() => form.setFieldValue('decision', 'deny')} variant="outline" className="min-h-11">
              {labels.deny}
            </form.SubmitButton>
          </div>
        </form.AppForm>
      </form>
    </div>
  )
}
