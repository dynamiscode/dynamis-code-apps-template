import { defineSettingsPage } from '../../../../settings/types'
import { Dialog } from '../../../../components/ui/dialog'
import { ReviewActions, ReviewDetails } from '../../../../components/TaskReview'
import { Alert } from '../../../../components/ui/alert'
import { Input } from '../../../../components/ui/input'
import { Textarea } from '../../../../components/ui/textarea'
import { buttonVariants } from '../../../../components/ui/button'
import { PageHeader } from '../../../../components/PageHeader'
import { RoutePending, InvalidIdScreen } from '../../../../lib/route-boundaries'
import { parseRouteId } from '../../../../lib/route-id'
import { createLabels, withCommonLabels, useLabels } from '../../../../lib/locale'
import { headingPageClass, pageStackClass, textLinkClass } from '../../../../lib/table-classes'
import { useEffect, useRef, useState } from 'react'
import { createFileRoute, Link } from '@tanstack/react-router'
import { useSuspenseQuery } from '@tanstack/react-query'
import type { ReceivableReminderSettings } from '../../../../server/private-ui-types'
import {
  receivableReminderSettingsOptions,
  saveReceivableReminderSettings,
  type WorkspaceReceivableReminderSettingsView,
} from '../../../../server/receivable-reminders'

function sample(text:string) {
  return text.replaceAll('{{clientName}}','Alex').replaceAll('{{amount}}','80').replaceAll('{{currency}}','USD').replaceAll('{{dueDate}}','2026-05-12')
}
const DEFAULT_SUBJECT = 'Outstanding balance reminder'
const DEFAULT_BODY = 'Hello {{clientName}},\n\nOur records show an outstanding balance of {{amount}} ({{currency}}) that was due on {{dueDate}}.\n\nIf you have already paid, please disregard this message.'
const REQUIRED_TOKENS = ['{{amount}}', '{{currency}}', '{{dueDate}}']

const LABELS = withCommonLabels({
  title: 'Overdue receivable reminders',
  settings: 'Finance settings',
  intro: 'Approve one plain-text email template and the deployment lawful basis before an automatic reminder can be scheduled. Reminders are sent at 09:00 workspace-local time on the next day after the due date, at most once per receivable.',
  statusDisabled: 'Disabled. No automatic overdue receivable reminders are scheduled.',
  statusApproved: 'Approved. Automatic overdue receivable reminders are enabled.',
  statusReadOnly: 'You can view these settings, but only an owner or administrator can change them.',
  preview: 'Sample preview · editing does not enable delivery',
  subject: 'Email subject',
  body: 'Email body',
  lawfulBasis: 'Deployment lawful basis',
  lawfulBasisHelp: 'Record the approved operational lawful basis for this workspace. Legal review and production enablement remain separate gates.',
  tokensHelp: 'Required placeholders: {{amount}}, {{currency}}, and {{dueDate}}. Optional: {{clientName}}. Plain text only; subject up to 200 characters and body up to 2,000.',
  approve: 'Approve and enable reminders',
  review: 'Review reminders', back: 'Back to editing', closeReview: 'Close review', workspace: 'Workspace',
  schedule: 'Eligible receivables get at most one email at 09:00 the day after the due date.',
  stop: 'Pending reminders will be suppressed and no new reminders will be scheduled.',
  disable: 'Disable automatic reminders',
  saving: 'Saving…',
  savedApproved: 'Receivable reminder settings approved and eligible reminders scheduled.',
  savedDisabled: 'Automatic receivable reminders disabled. Pending work was suppressed.',
  stale: 'The reminder settings changed while you were saving. Review the current values and try again.',
  invalid: 'Check the template placeholders, lengths, and approved lawful basis.',
  invalidSubject: 'Enter a subject of 1 to 200 characters without line breaks.',
  invalidBody: 'Enter a body of 1 to 2,000 characters that includes {{amount}}, {{currency}}, and {{dueDate}}.',
  invalidBasis: 'Enter the approved deployment lawful basis.',
  unable: 'Unable to save receivable reminder settings.',
  unavailable: 'Receivable reminder settings are not available in this workspace.',
  counts: 'Eligible receivables',
  pending: 'Pending',
  suppressed: 'Suppressed',
  unknown: 'Unknown or reconciliation required',
  timeZone: 'Workspace time zone',
}, {
  title: 'Recordatorios de cuentas por cobrar vencidas',
  settings: 'Configuración financiera',
  intro: 'Aprueba una plantilla de correo de texto plano y la base legal de despliegue antes de programar un recordatorio automático. Los recordatorios se envían a las 09:00 en la zona horaria del espacio de trabajo el día siguiente al vencimiento, como máximo una vez por cuenta por cobrar.',
  statusDisabled: 'Desactivado. No se programan recordatorios automáticos de cuentas por cobrar vencidas.',
  statusApproved: 'Aprobado. Los recordatorios automáticos de cuentas por cobrar vencidas están activados.',
  statusReadOnly: 'Puedes ver esta configuración, pero solo un propietario o administrador puede cambiarla.',
  preview: 'Vista previa con datos de ejemplo · editar no activa los envíos',
  subject: 'Asunto del correo',
  body: 'Cuerpo del correo',
  lawfulBasis: 'Base legal de despliegue',
  lawfulBasisHelp: 'Registra la base legal operativa aprobada para este espacio de trabajo. La revisión legal y la habilitación en producción siguen siendo controles separados.',
  tokensHelp: 'Marcadores obligatorios: {{amount}}, {{currency}} y {{dueDate}}. Opcional: {{clientName}}. Solo texto plano; asunto de hasta 200 caracteres y cuerpo de hasta 2.000.',
  approve: 'Aprobar y activar recordatorios',
  review: 'Revisar recordatorios', back: 'Volver a editar', closeReview: 'Cerrar revisión', workspace: 'Espacio de trabajo',
  schedule: 'Se enviará como máximo un correo por cuenta elegible a las 09:00 del día siguiente al vencimiento.',
  stop: 'Se suprimirán los recordatorios pendientes y no se programarán nuevos envíos.',
  disable: 'Desactivar recordatorios automáticos',
  saving: 'Guardando…',
  savedApproved: 'Configuración aprobada y recordatorios elegibles programados.',
  savedDisabled: 'Recordatorios automáticos desactivados. El trabajo pendiente se suprimió.',
  stale: 'La configuración cambió mientras guardabas. Revisa los valores actuales e inténtalo de nuevo.',
  invalid: 'Revisa los marcadores, las longitudes y la base legal aprobada.',
  invalidSubject: 'Escribe un asunto de 1 a 200 caracteres sin saltos de línea.',
  invalidBody: 'Escribe un cuerpo de 1 a 2.000 caracteres que incluya {{amount}}, {{currency}} y {{dueDate}}.',
  invalidBasis: 'Escribe la base legal de despliegue aprobada.',
  unable: 'No se pudo guardar la configuración de recordatorios.',
  unavailable: 'La configuración de recordatorios no está disponible en este espacio de trabajo.',
  counts: 'Cuentas por cobrar elegibles',
  pending: 'Pendientes',
  suppressed: 'Suprimidos',
  unknown: 'Desconocidos o requieren conciliación',
  timeZone: 'Zona horaria del espacio de trabajo',
})

export const settings = defineSettingsPage({ id: 'receivableReminders', scope: 'finance', path: '/workspaces/$workspaceId/settings/receivable-reminders', label: { en: 'Receivable reminders', es: 'Recordatorios de cuentas por cobrar' }, order: 402, icon: 'receivableReminders', gate: { feature: 'finance', anyPermissions: ['finance_accounts:read', 'finance_accounts:update'], roles: ['owner', 'admin'] } })
export const Route = createFileRoute('/workspaces/$workspaceId/settings/receivable-reminders')({
  loader: async ({ params, context }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) return { status: 'denied' as const }
    return context.queryClient.query(receivableReminderSettingsOptions({ workspaceId }))
  },
  pendingComponent: RoutePending,
  component: ReceivableReminderSettingsPage,
})

function ReceivableReminderSettingsPage() {
  const params = Route.useParams()
  const routeWorkspaceId = Number(params.workspaceId)
  const labels = useLabels(LABELS)
  if (!Number.isInteger(routeWorkspaceId) || routeWorkspaceId <= 0) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  return <ReceivableReminderSettingsContent key={routeWorkspaceId} routeWorkspaceId={routeWorkspaceId} />
}

function ReceivableReminderSettingsContent({ routeWorkspaceId }: { routeWorkspaceId: number }) {
  const { data } = useSuspenseQuery(receivableReminderSettingsOptions({ workspaceId: routeWorkspaceId }))
  const labels = useLabels(LABELS)
  const initial = data.status === 'ok' ? data.settings : null
  const workspaceId = initial?.workspaceId ?? 0
  const csrfToken = data.status === 'ok' ? (data.csrf ?? '') : ''
  const [settings, setSettings] = useState<ReceivableReminderSettings | null>(initial)
  const [subject, setSubject] = useState(initial?.subject || DEFAULT_SUBJECT)
  const [body, setBody] = useState(initial?.body || DEFAULT_BODY)
  const [lawfulBasis, setLawfulBasis] = useState(initial?.lawfulBasis || '')
  const [saved, setSaved] = useState<'approved' | 'disabled' | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState(false)
  const [review, setReview] = useState<'approve' | 'disable' | null>(null)
  const errorRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (error) errorRef.current?.focus()
  }, [error])

  function requestReview(action: 'approve' | 'disable') {
    if (busy || !settings?.canManage) return
    setError(null)
    setSaved(null)
    setFieldErrors({})
    if (action === 'approve') {
      const errors: Record<string, string> = {}
      if (!subject.trim() || subject.length > 200 || /[\r\n]/.test(subject)) errors.subject = labels.invalidSubject
      if (!body.trim() || body.length > 2000 || REQUIRED_TOKENS.some((token) => !body.includes(token))) errors.body = labels.invalidBody
      if (!lawfulBasis.trim() || lawfulBasis.length > 2000) errors.lawfulBasis = labels.invalidBasis
      if (Object.keys(errors).length > 0) {
        setFieldErrors(errors)
        setError(labels.invalid)
        return
      }
    }
    if (!csrfToken) {
      setError(labels.unable)
      return
    }
    setReview(action)
  }

  async function submit() {
    if (!review || busy || !settings?.canManage) return
    const action = review
    setReview(null)
    setBusy(true)
    try {
      const result = await saveReceivableReminderSettings({
        data: {
          workspaceId,
          csrf: csrfToken,
          action,
          ...(action === 'approve' ? { subject, body, lawfulBasis } : {}),
          revision: settings?.revision ?? 0,
        },
      })
      if (result.status >= 200 && result.status < 300 && result.settings) {
        setSettings(result.settings)
        if (action === 'approve') {
          setSubject(result.settings.subject)
          setBody(result.settings.body)
          setLawfulBasis(result.settings.lawfulBasis)
        }
        setSaved(action === 'approve' ? 'approved' : 'disabled')
        return
      }
      if (result.status === 401) setError(labels.signedOut)
      else if (result.status === 403) setError(labels.deniedBody)
      else if (result.status === 409) setError(labels.stale)
      else if (result.status === 422) setError(labels.invalid)
      else if (result.status === 503) setError(labels.unavailable)
      else setError(result.problem?.detail ?? labels.unable)
    } catch {
      setError(labels.unable)
    } finally {
      setBusy(false)
    }
  }

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className={headingPageClass}>{labels.signedOut}</h1>
        <p className="mt-2"><Link className={textLinkClass} to="/">{labels.home}</Link></p>
      </main>
    )
  }
  if (data.status === 'denied') {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  if (data.status === 'unavailable' || !settings) {
    return (
      <div className="flex flex-col gap-8">
        <header>
          <h1 className={headingPageClass}>{labels.title}</h1>
          <p className="mt-1 text-sm text-muted-foreground">{labels.settings}</p>
        </header>
        <Alert variant="warning" role="alert"><span>{labels.unavailable}</span></Alert>
      </div>
    )
  }

  const readOnly = !settings.canManage
  const statusText = settings.status === 'approved' ? labels.statusApproved : labels.statusDisabled
  return (
    <div className={pageStackClass}>
      <PageHeader title={labels.title} description={labels.settings} />
      <p className="max-w-3xl text-sm text-muted-foreground">{labels.intro}</p>
      <p role="status" className="font-medium">{statusText}</p>
      {readOnly ? <p>{labels.statusReadOnly}</p> : null}
      {saved ? <Alert variant="success" role="status"><span>{saved === 'approved' ? labels.savedApproved : labels.savedDisabled}</span></Alert> : null}
      {error ? <Alert variant="destructive" ref={errorRef} tabIndex={-1} role="alert" className="outline-none"><span>{error}</span></Alert> : null}

      <dl className="grid grid-cols-1 gap-3 text-sm sm:grid-cols-2 lg:grid-cols-4">
        <div><dt className="text-muted-foreground">{labels.counts}</dt><dd className="text-lg font-semibold">{settings.eligibleCount}</dd></div>
        <div><dt className="text-muted-foreground">{labels.pending}</dt><dd className="text-lg font-semibold">{settings.pendingCount}</dd></div>
        <div><dt className="text-muted-foreground">{labels.suppressed}</dt><dd className="text-lg font-semibold">{settings.suppressedCount}</dd></div>
        <div><dt className="text-muted-foreground">{labels.unknown}</dt><dd className="text-lg font-semibold">{settings.unknownCount}</dd></div>
      </dl>
      <p className="text-sm text-muted-foreground">{labels.timeZone}: {settings.timeZone}</p>

      <form
        className="flex max-w-3xl flex-col gap-5"
        onSubmit={(event) => { event.preventDefault(); requestReview('approve') }}
        aria-busy={busy}
      >
        <div>
          <label htmlFor="reminder-subject" className="block font-medium">{labels.subject}</label>
          <Input
            id="reminder-subject"
            name="subject"
            required
            maxLength={200}
            value={subject}
            readOnly={readOnly}
            disabled={busy}
            error={Boolean(fieldErrors.subject)}
            aria-invalid={Boolean(fieldErrors.subject) || undefined}
            aria-describedby={fieldErrors.subject ? 'reminder-subject-error reminder-tokens-help' : 'reminder-tokens-help'}
            onChange={(event) => setSubject(event.target.value)}
            className="mt-1"
          />
          {fieldErrors.subject ? <p id="reminder-subject-error" className="mt-1 text-sm text-destructive">{fieldErrors.subject}</p> : null}
        </div>
        <div>
          <label htmlFor="reminder-body" className="block font-medium">{labels.body}</label>
          <Textarea
            id="reminder-body"
            name="body"
            required
            rows={8}
            maxLength={2000}
            value={body}
            readOnly={readOnly}
            disabled={busy}
            error={Boolean(fieldErrors.body)}
            aria-invalid={Boolean(fieldErrors.body) || undefined}
            aria-describedby={fieldErrors.body ? 'reminder-body-error reminder-tokens-help' : 'reminder-tokens-help'}
            onChange={(event) => setBody(event.target.value)}
            className="mt-1 min-h-40"
          />
          {fieldErrors.body ? <p id="reminder-body-error" className="mt-1 text-sm text-destructive">{fieldErrors.body}</p> : null}
          <p id="reminder-tokens-help" className="mt-1 text-sm text-muted-foreground">{labels.tokensHelp}</p>
          <section className="mt-4 space-y-2 rounded-lg border p-4 break-words">
            <h2 className="font-semibold">{labels.preview}</h2>
            <strong>{sample(subject)}</strong>
            <p className="whitespace-pre-wrap">{sample(body)}</p>
          </section>
        </div>
        <div>
          <label htmlFor="reminder-lawful-basis" className="block font-medium">{labels.lawfulBasis}</label>
          <Textarea
            id="reminder-lawful-basis"
            name="lawfulBasis"
            required
            rows={3}
            maxLength={2000}
            value={lawfulBasis}
            readOnly={readOnly}
            disabled={busy}
            error={Boolean(fieldErrors.lawfulBasis)}
            aria-invalid={Boolean(fieldErrors.lawfulBasis) || undefined}
            aria-describedby={fieldErrors.lawfulBasis ? 'reminder-basis-error reminder-basis-help' : 'reminder-basis-help'}
            onChange={(event) => setLawfulBasis(event.target.value)}
            className="mt-1"
          />
          {fieldErrors.lawfulBasis ? <p id="reminder-basis-error" className="mt-1 text-sm text-destructive">{fieldErrors.lawfulBasis}</p> : null}
          <p id="reminder-basis-help" className="mt-1 text-sm text-muted-foreground">{labels.lawfulBasisHelp}</p>
        </div>
        {!readOnly ? (
          <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap">
            <button type="submit" disabled={busy} className={buttonVariants({ className: 'min-h-11 w-full sm:w-auto' })}>
              {busy ? labels.saving : labels.review}
            </button>
            {settings.status === 'approved' ? (
              <button
                type="button"
                disabled={busy}
                className={buttonVariants({ variant: 'outline', className: 'min-h-11 w-full sm:w-auto' })}
                onClick={() => requestReview('disable')}
              >
                {labels.disable}
              </button>
            ) : null}
          </div>
        ) : null}
      </form>
      <Dialog open={!!review && !readOnly} title={labels.review} closeLabel={labels.closeReview} onClose={() => setReview(null)}>
        <p>{review === 'approve' ? labels.schedule : labels.stop}</p>
        <ReviewDetails rows={[
          [labels.workspace, workspaceId],
          [labels.counts, settings.eligibleCount],
          [labels.pending, settings.pendingCount],
          [labels.timeZone, settings.timeZone],
        ]} />
        {review === 'approve' && <ReviewDetails rows={[
          [labels.subject, subject],
          [labels.body, <span className="whitespace-pre-wrap">{body}</span>],
          [labels.lawfulBasis, lawfulBasis],
        ]} />}
        <ReviewActions busy={busy} confirmLabel={review === 'approve' ? labels.approve : labels.disable}
          editLabel={labels.back} onEdit={() => setReview(null)} onConfirm={() => void submit()} />
      </Dialog>
      <p><Link className={textLinkClass} to="/workspaces/$workspaceId/settings" params={{ workspaceId: String(routeWorkspaceId) }}>{labels.settings}</Link></p>
    </div>
  )
}
