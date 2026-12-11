import { useEffect, useRef, useState } from 'react'
import { useSelector } from '@tanstack/react-form'
import { useSuspenseQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { Alert } from '../../components/ui/alert'
import { Textarea } from '../../components/ui/textarea'
import { useAppForm } from '../../lib/app-form'
import { handlePublicIntakeNative, publicIntakeOptions, submitPublicIntake, type IntakeFieldErrors } from '../../server/intake'

type FieldName = 'name' | 'phone' | 'email' | 'notes' | 'consent'

const unavailableMessage = 'This form is unavailable. It may have been turned off or expired.'
const genericErrorMessage = 'Unable to send your message. Please try again.'
const fieldOrder: FieldName[] = ['name', 'phone', 'email', 'notes', 'consent']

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
    return <Unavailable />
  }
  return <IntakeForm consentText={consentText ?? ''} />
}

function Unavailable() {
  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <section aria-labelledby="intake-heading" className="rounded-2xl bg-background shadow-xl">
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h1 id="intake-heading" className="text-2xl font-bold">
            Form unavailable
          </h1>
          <p className="mt-2">{unavailableMessage}</p>
        </div>
      </section>
    </div>
  )
}

function IntakeForm({ consentText }: { consentText: string }) {
  const { token } = Route.useParams()
  const [formError, setFormError] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<IntakeFieldErrors>({})
  const [unavailable, setUnavailable] = useState(false)
  const [submitted, setSubmitted] = useState(false)
  const submittingRef = useRef(false)
  const formErrorRef = useRef<HTMLDivElement>(null)
  const thanksRef = useRef<HTMLDivElement>(null)

  const form = useAppForm({
    defaultValues: { name: '', phone: '', email: '', notes: '', consent: false, website: '' },
    onSubmit: async ({ value }) => {
      if (submittingRef.current) return
      submittingRef.current = true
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
      } finally {
        submittingRef.current = false
      }
    },
  })
  const submitting = useSelector(form.store, (state) => state.isSubmitting)

  useEffect(() => {
    if (formError) formErrorRef.current?.focus()
  }, [formError])

  useEffect(() => {
    if (submitted) thanksRef.current?.focus()
  }, [submitted])

  if (unavailable) {
    return <Unavailable />
  }

  if (submitted) {
    return (
      <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
        <section aria-labelledby="intake-heading" className="rounded-2xl bg-background shadow-xl">
          <div className="flex flex-col gap-2 p-6 sm:p-8">
            <div ref={thanksRef} tabIndex={-1} className="outline-none">
              <h1 id="intake-heading" className="text-2xl font-bold">
                Thank you. Your message has been received.
              </h1>
            </div>
          </div>
        </section>
      </div>
    )
  }

  const inputClass = 'min-h-11 w-full'
  const labelClassName = 'mt-4 block pb-1 text-sm font-semibold'
  const errorClassName = 'mt-1 block text-sm'

  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <section aria-labelledby="intake-heading" className="rounded-2xl bg-background shadow-xl">
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h1 id="intake-heading" className="text-2xl font-bold">
            Contact us
          </h1>
          <p id="intake-contact-help" className="mt-1">
            Enter a phone number or email address.
          </p>

          {formError ? (
            <Alert ref={formErrorRef} tabIndex={-1} role="alert" variant="destructive" className="mt-4 outline-none">
              <span>{formError}</span>
            </Alert>
          ) : null}

          <form className="mt-4" method="post" action={`/intake/${encodeURIComponent(token)}`} onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }} aria-busy={submitting} noValidate>
            <form.AppField name="website">
              {(field) => <field.TextField type="text" tabIndex={-1} aria-hidden="true" autoComplete="off" className="hidden" />}
            </form.AppField>

            <form.AppField name="name">
              {(field) => (
                <field.TextField
                  type="text"
                  required
                  maxLength={200}
                  autoComplete="name"
                  label="Name"
                  labelClassName={labelClassName}
                  error={fieldErrors.name ?? null}
                  errorClassName={errorClassName}
                  className={inputClass}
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
                  labelClassName={labelClassName}
                  error={fieldErrors.phone ?? null}
                  errorClassName={errorClassName}
                  className={inputClass}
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
                  labelClassName={labelClassName}
                  error={fieldErrors.email ?? null}
                  errorClassName={errorClassName}
                  className={inputClass}
                  aria-describedby="intake-contact-help"
                />
              )}
            </form.AppField>

            <form.AppField name="notes">
              {(field) => (
                <>
                  <label className={labelClassName} htmlFor="notes">
                    Notes (optional)
                  </label>
                  <Textarea
                    id="notes"
                    name="notes"
                    maxLength={2000}
                    rows={4}
                    className="w-full"
                    value={field.state.value}
                    onChange={(event) => field.handleChange(event.target.value)}
                    onBlur={field.handleBlur}
                    aria-invalid={fieldErrors.notes ? true : undefined}
                    aria-describedby={fieldErrors.notes ? 'notes-error' : undefined}
                  />
                  {fieldErrors.notes ? (
                    <span id="notes-error" className="mt-1 block text-sm">
                      {fieldErrors.notes}
                    </span>
                  ) : null}
                </>
              )}
            </form.AppField>

            <form.AppField name="consent">
              {(field) => (
                <field.CheckboxField
                  required
                  label={<span className="min-w-0">{consentText}</span>}
                  wrapperClassName="mt-4 flex items-start gap-2"
                  className="mt-0.5 shrink-0"
                  error={fieldErrors.consent ?? null}
                  errorClassName={errorClassName}
                />
              )}
            </form.AppField>

            <form.SubmitButton className="mt-6 min-h-11 w-full" pendingChildren="Sending…">
              Send
            </form.SubmitButton>
          </form>
        </div>
      </section>
    </div>
  )
}
