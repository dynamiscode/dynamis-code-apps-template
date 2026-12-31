import { useQueryErrorResetBoundary } from '@tanstack/react-query'
import { useMatch, useRouter } from '@tanstack/react-router'
import { Button } from '../components/ui/button'
import { useLocale } from './locale'
import { DeniedScreen } from './status-screen'
import { cn } from './utils'

// DC-R1/R2/S1/A1/X9: shared route boundaries (extraction only; route files
// adopt in a later batch). Variant note: routes/__root.tsx renders this same
// skeleton as <main id="main-content"> (root landmark, no outlet <div>), so
// the root keeps its inline copy — this component is the dominant outlet
// <div> form. DC-A6 StatePage (oauth/authorize.tsx) is a distinct terminal
// screen (autoFocus heading + home Link), not a RouteError; not folded here.

export function RoutePending({ className }: { className?: string }) {
  const locale = useLocale()
  return (
    <div role="status" aria-busy="true" className={cn('mx-auto max-w-xl p-6', className)}>
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <span>{locale === 'es' ? 'Cargando…' : 'Loading…'}</span>
    </div>
  )
}

// DC-R3: screen for the invalid-id branch. Split routes render it from the
// Page guard above the suspense Content; guard-less routes (pilots:
// clients/engagements/transactions) receive an invalid workspaceId from
// the loader as status 'denied' and render it from the denied branch.
// Markup is DeniedScreen's unchanged (main[role=alert] > h1 + p).
export function InvalidIdScreen({ title, body }: { title: string; body: string }) {
  return <DeniedScreen title={title} body={body} />
}

export function unavailableRead(value: unknown) {
  if (!value || typeof value !== 'object') return
  const status = 'status' in value ? value.status : 'statusCode' in value ? value.statusCode : undefined
  if (status === 403 || status === 401 || status === 'denied' || status === 'forbidden') return 'denied'
  if (status === 404 || status === 'missing' || status === 'notFound' || status === 'not-found') return 'missing'
}

export const readLabels = {
  en: { denied: 'You do not have access to this information.', missing: 'This information is no longer available.', empty: 'No records yet.', noMatches: 'No matches. Try changing your filters.', recovered: 'Section loaded.' },
  es: { denied: 'No tienes acceso a esta información.', missing: 'Esta información ya no está disponible.', empty: 'Aún no hay registros.', noMatches: 'Sin resultados. Prueba con otros filtros.', recovered: 'Se cargó la sección.' },
}

export function TableRouteError({ reset, error }: { reset: () => void; error?: unknown }) {
  const locale = useLocale()
  const router = useRouter()
  const matchId = useMatch({ strict: false, select: match => match.id })
  const queryError = useQueryErrorResetBoundary()
  const unavailable = unavailableRead(error)
  if (unavailable) return <div role="alert" className="mx-auto max-w-xl p-6">{readLabels[locale][unavailable]}</div>
  const labels = locale === 'es'
    ? { title: 'No se pudo cargar la página', message: 'Comprueba tu conexión y vuelve a intentarlo.', retry: 'Volver a intentar' }
    : { title: 'Unable to load this page', message: 'Check your connection and try again.', retry: 'Try again' }

  return (
    <div role="alert" className="mx-auto max-w-xl p-6">
      <h1 className="text-2xl font-bold">{labels.title}</h1>
      <p className="mt-2">{labels.message}</p>
      <Button type="button" className="mt-4" onClick={() => {
        queryError.reset()
        void router.invalidate({ filter: match => match.id === matchId }).then(reset)
      }}>
        {labels.retry}
      </Button>
    </div>
  )
}

export function RouteError({ title, message, onReset }: { title: string; message: string; onReset?: () => void }) {
  return (
    <div role="alert" className="mx-auto max-w-xl p-6">
      <h1 className="text-2xl font-bold">{title}</h1>
      <p className="mt-2">{message}</p>
      {onReset ? (
        <Button type="button" className="mt-4" onClick={onReset}>
          Try again
        </Button>
      ) : null}
    </div>
  )
}
