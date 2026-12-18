import { useRef, useState } from 'react'
import { useSuspenseQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { FocusAlert, useFocusOnSignal } from '../../lib/focus-alert'
import { busyFormOptions, useAppForm } from '../../lib/app-form'
import { handlePublicIntakeNative, publicIntakeOptions, submitPublicIntake, type IntakeFieldErrors } from '../../server/intake'
import { RoutePending } from '../../lib/route-boundaries'
import { CardShell, StatePage } from '../../lib/state-page'
import { headingPageClass } from '../../lib/table-classes'
import { Checkbox } from '../../components/ui/checkbox'

type FieldName = 'name' | 'phone' | 'email' | 'notes' | 'consent'

const unavailableMessage = 'This form is unavailable. It may have been turned off or expired.'
const genericErrorMessage = 'Unable to send your message. Please try again.'
const fieldOrder: FieldName[] = ['name', 'phone', 'email', 'notes', 'consent']


export const Route = createFileRoute('/intake/$token')({
  // QUERY-17: critical page data, awaited via queryClient.query; a failed
  // load propagates to the error boundary as before.
  loader: ({ params, context }) => context.queryClient.query(publicIntakeOptions(params.token)),
  pendingComponent: RoutePending,
  head: () => ({ meta: [{ title: 'Contact us' }] }),
  server: { handlers: { POST: ({ request, params }) => handlePublicIntakeNative(request, params.token) } },
  component: PublicIntakePage,
})

function PublicIntakePage() {
  const loaderData = Route.useLoaderData()
  const { token } = Route.useParams()
  // QUERY-10: useSuspenseQuery over same options loader prefetched via
  // queryClient.query (mandatory, awaited). Signed-out/invalid resolved
  // values unchanged; loader data kept only as pre-hydration fallback.
  const { data: queryData } = useSuspenseQuery(publicIntakeOptions(token))
  const { available, consentText } = queryData ?? loaderData
  if (!available) {
    return <StatePage headingId="intake-heading" title="Form unavailable" text={unavailableMessage} />
  }
  return <IntakeForm consentText={consentText ?? ''} />
}


function IntakeForm({ consentText }: { consentText: string }) {
  const { token } = Route.useParams()
  const [formError, setFormError] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<IntakeFieldErrors>({})
  const [unavailable, setUnavailable] = useState(false)
  const [submitted, setSubmitted] = useState(false)
  const thanksRef = useRef<HTMLDivElement>(null)

  const [submitBusy, setSubmitBusy] = useState<string | null>(null)
  const form = useAppForm(busyFormOptions({
    busyKey: 'submit', setBusy: setSubmitBusy,
    defaultValues: { name: '', phone: '', email: '', notes: '', consent: false, website: '' },
    onSubmit: async (value) => {
      setFormError(null)
      setFieldErrors({})
      try {
        const result = await submitPublicIntake({ data: { token, name: value.name, phone: value.phone, email: value.email, notes: value.notes, consent: value.consent, website: value.website } })
        switch (result.outcome) {
          case 'submitted':
            setSubmitted(true)
            return
          case 'unavailable':
            setUnavailable(true)
            return
          case 'invalid':
            setFieldErrors(result.fields)
            setFormError(result.detail)
            for (const name of fieldOrder) {
              if (result.fields[name]) {
                document.getElementById(name)?.focus()
                break
              }
            }
            return
          case 'capacity':
            setFormError(result.detail)
            return
          default:
            setFormError(result.detail ?? genericErrorMessage)
        }
      } catch {
        setFormError(genericErrorMessage)
      }
    },
  }))
  const submitting = submitBusy !== null

  useFocusOnSignal(thanksRef, submitted)

  if (unavailable) {
    return <StatePage headingId="intake-heading" title="Form unavailable" text={unavailableMessage} />
  }

  if (submitted) {
    return (
      <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
        <section aria-labelledby="intake-heading" className="rounded-2xl bg-background shadow-card">
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <div ref={thanksRef} tabIndex={-1} className="outline-none">
              <h1 id="intake-heading" className={headingPageClass}>
                Thank you. Your message has been received.
              </h1>
            </div>
          </div>
        </section>
      </div>
    )
  }

  return (
    <CardShell headingId="intake-heading" title="Contact us">
          <p id="intake-contact-help" className="mt-1">
            Enter a phone number or email address.
          </p>

          {formError ? (
            <FocusAlert signal={formError} role="alert" variant="destructive" className="mt-4">
              <span>{formError}</span>
            </FocusAlert>
          ) : null}

          <form className="mt-4" method="post" action={`/intake/${encodeURIComponent(token)}`} onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }} aria-busy={submitting} noValidate><form.AppForm>
            <form.AppField name="website">
              {(field) => (
                // Honeypot deliberately native, not SDK/ui Input: state-bound so the JS
                // submit path still sees a bot fill, while `hidden` + tabIndex={-1} +
                // aria-hidden keep it invisible and unreachable for humans. The no-JS
                // native POST (handlePublicIntakeNative) reads name="website" directly
                // and its fallback page renders the same native element. See SDK-065 notes.
                <input
                  type="text"
                  name="website"
                  value={field.state.value ?? ''}
                  onChange={(event) => field.handleChange(event.target.value)}
                  onBlur={field.handleBlur}
                  tabIndex={-1}
                  aria-hidden="true"
                  autoComplete="off"
                  hidden
                />
              )}
            </form.AppField>

            <form.AppField name="name">
              {(field) => (
                <field.TextField
                  type="text"
                  required
                  maxLength={200}
                  autoComplete="name"
                  label="Name"
                  error={fieldErrors.name ?? null}
                />
              )}
            </form.AppField>

            <form.AppField name="phone">
              {(field) => (
                <field.TextField
                  type="tel"
                  maxLength={50}
                  autoComplete="tel"
                  label="Phone"
                  error={fieldErrors.phone ?? null}
                  aria-describedby="intake-contact-help"
                />
              )}
            </form.AppField>

            <form.AppField name="email">
              {(field) => (
                <field.TextField
                  type="email"
                  maxLength={254}
                  autoComplete="email"
                  label="Email"
                  error={fieldErrors.email ?? null}
                  aria-describedby="intake-contact-help"
                />
              )}
            </form.AppField>

            <form.AppField name="notes">
              {(field) => (
                <field.TextareaField
                  label="Notes (optional)"
                  maxLength={2000}
                  rows={4}
                  error={fieldErrors.notes ?? null}
                />
              )}
            </form.AppField>

            <form.AppField name="consent">
              {(field) => (
                <>
                  <label htmlFor="consent" className="mt-4 flex items-start gap-2">
                    <Checkbox
                      id="consent"
                      name="consent"
                      required
                      checked={Boolean(field.state.value)}
                      onCheckedChange={(next) => field.handleChange(next === true)}
                      onBlur={field.handleBlur}
                      aria-invalid={fieldErrors.consent ? true : undefined}
                      aria-describedby={fieldErrors.consent ? 'consent-error' : undefined}
                      className="mt-0.5 shrink-0"
                    />
                    <span className="min-w-0">{consentText}</span>
                  </label>
                  {fieldErrors.consent ? (
                    <p id="consent-error" className="mt-1 text-sm text-destructive">{fieldErrors.consent}</p>
                  ) : null}
                </>
              )}
            </form.AppField>

            <form.SubmitButton className="mt-6 min-h-11 w-full" pendingChildren="Sending…">
              Send
            </form.SubmitButton>
          </form.AppForm></form>
    </CardShell>
  )
}
