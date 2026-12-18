import { cardClass } from '../../components/ui/card'
import { alertVariants } from '../../components/ui/alert'
import { Checkbox } from '../../components/ui/checkbox'
import { Input as ShadcnInput } from '../../components/ui/input'
import { Textarea } from '../../components/ui/textarea'
import { buttonVariants } from '../../components/ui/button'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { handlePublicIntakeNative, loadPublicIntake, submitPublicIntake, type IntakeFieldErrors } from '../../server/intake'
import type { PublicIntakeStatus } from '../../server/private-ui-types'

type FieldName = 'name' | 'phone' | 'email' | 'notes' | 'consent'

const unavailableMessage = 'This form is unavailable. It may have been turned off or expired.'
const genericErrorMessage = 'Unable to send your message. Please try again.'
const fieldOrder: FieldName[] = ['name', 'phone', 'email', 'notes', 'consent']

export const Route = createFileRoute('/intake/$token')({
  validateSearch: (search: Record<string, unknown>) => ({ entry: typeof search.entry === 'string' || typeof search.entry === 'number' ? String(search.entry) : '', price: typeof search.price === 'string' || typeof search.price === 'number' ? String(search.price) : '' }),
  loader: ({ params }) => loadPublicIntake({ data: { token: params.token } }),
  head: () => ({ meta: [{ title: 'Contact us' }] }),
  server: { handlers: { POST: ({ request, params }) => handlePublicIntakeNative(request, params.token) } },
  component: PublicIntakePage,
})

function PublicIntakePage() {
  const { available, consentText, offerings, requestKey } = Route.useLoaderData()
  const { token } = Route.useParams()
  const search = Route.useSearch()
  if (!available) {
    return <Unavailable />
  }
  const selected = offerings?.find((item) => String(item.entryId) === search.entry && String(item.priceId) === search.price)
  if ((search.entry || search.price) && search.entry !== 'general' && !selected) return <Unavailable />
  if (offerings?.length && !selected && search.entry !== 'general') return <main className="mx-auto w-full max-w-xl px-4 py-6">
    <h1>Ask about an offering</h1><p>Select an offering to ask about. Your request is not a purchase.</p>
    <ul>{offerings.map((item) => <li key={`${item.entryId}-${item.priceId}`} className="mt-6"><h2>{item.name}</h2><p>{item.variant}: {item.mode === 'manual' ? 'Price on request' : item.amount === null ? 'Price unavailable' : `${item.amount} ${item.currency}`}</p>{item.eligibility ? <p>{item.eligibility}</p> : null}<a className="underline" href={`/intake/${encodeURIComponent(token)}?entry=${item.entryId}&price=${item.priceId}`}>Ask about this</a></li>)}</ul>
    <p><a className="underline" href={`/intake/${encodeURIComponent(token)}?entry=general`}>Contact us without selecting an offering</a></p>
  </main>
  return <IntakeForm consentText={consentText ?? ''} selected={selected} requestKey={requestKey} />
}

function Unavailable() {
  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <section aria-labelledby="intake-heading" className={cardClass}>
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

function IntakeForm({ consentText, selected: initialSelected, requestKey }: { consentText: string; selected?: NonNullable<PublicIntakeStatus['offerings']>[number]; requestKey: string }) {
  const { token } = Route.useParams()
  const [selected] = useState(initialSelected)
  const [stableRequestKey] = useState(requestKey)
  const [formError, setFormError] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<IntakeFieldErrors>({})
  const [unavailable, setUnavailable] = useState(false)
  const [submitted, setSubmitted] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const submittingRef = useRef(false)
  const formErrorRef = useRef<HTMLDivElement>(null)
  const thanksRef = useRef<HTMLDivElement>(null)
  const fieldRefs = useRef<Partial<Record<FieldName, HTMLElement | null>>>({})

  useEffect(() => {
    if (formError) formErrorRef.current?.focus()
  }, [formError])

  useEffect(() => {
    if (submitted) thanksRef.current?.focus()
  }, [submitted])

  const focusFirstError = (fields: IntakeFieldErrors) => {
    for (const name of fieldOrder) {
      if (fields[name]) {
        fieldRefs.current[name]?.focus()
        return
      }
    }
  }

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (submittingRef.current) return
    const form = new FormData(event.currentTarget)
    const name = String(form.get('name') ?? '')
    const phone = String(form.get('phone') ?? '')
    const email = String(form.get('email') ?? '')
    const notes = String(form.get('notes') ?? '')
    const website = String(form.get('website') ?? '')
    const consent = form.get('consent') === 'on'
    setFormError(null)
    setFieldErrors({})
    submittingRef.current = true
    setSubmitting(true)
    try {
      const result = await submitPublicIntake({ data: { token, name, phone, email, notes, consent, website, ...(selected ? { entryId: selected.entryId, priceId: selected.priceId, entryRevision: selected.entryRevision, priceRevision: selected.priceRevision, requestKey: stableRequestKey } : {}) } })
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
          focusFirstError(result.fields)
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
      setSubmitting(false)
    }
  }

  if (submitted) {
    return (
      <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
        <section aria-labelledby="intake-heading" className={cardClass}>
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

  const fieldProps = (name: FieldName, hintId?: string) => {
    const message = fieldErrors[name]
    const describedBy = [hintId, message ? `${name}-error` : undefined].filter(Boolean).join(' ')
    return {
      invalid: message ? true : undefined,
      describedBy: describedBy || undefined,
      message,
    }
  }
  const nameError = fieldProps('name')
  const phoneError = fieldProps('phone', 'intake-contact-help')
  const emailError = fieldProps('email', 'intake-contact-help')
  const notesError = fieldProps('notes')
  const consentError = fieldProps('consent')
  const inputClass = 'min-h-11 w-full'

  return (
    <div className="mx-auto w-full max-w-xl px-4 py-6 sm:py-10">
      <section aria-labelledby="intake-heading" className={cardClass}>
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h1 id="intake-heading" className="text-2xl font-bold">
            Contact us
          </h1>
          {selected ? <div><h2>{selected.name}</h2><p>{selected.variant}: {selected.mode === 'manual' ? 'Price on request' : selected.amount === null ? 'Price unavailable' : `${selected.amount} ${selected.currency}`}</p>{selected.eligibility ? <p>{selected.eligibility}</p> : null}<p>This request is not a purchase.</p></div> : null}
          {unavailable ? <p role="alert">This offering or form is no longer available. Copy your draft and contact the organization.</p> : null}
          <p id="intake-contact-help" className="mt-1">
            Enter a phone number or email address.
          </p>

          {formError ? (
            <div ref={formErrorRef} tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'mt-4 outline-none' })}>
              <span>{formError}</span>
            </div>
          ) : null}

          <form className="mt-4" method="post" action={`/intake/${encodeURIComponent(token)}`} onSubmit={onSubmit} aria-busy={submitting} noValidate>
            {selected ? <><input type="hidden" name="entryId" value={selected.entryId} /><input type="hidden" name="priceId" value={selected.priceId} /><input type="hidden" name="entryRevision" value={selected.entryRevision} /><input type="hidden" name="priceRevision" value={selected.priceRevision} /><input type="hidden" name="requestKey" value={stableRequestKey} /><input type="hidden" name="offeringName" value={selected.name} /></> : null}
            <input type="text" name="website" tabIndex={-1} aria-hidden="true" autoComplete="off" className="hidden" />

            <label className="flex flex-col mt-4 w-full" htmlFor="name">
              <span className="text-sm pb-1 font-semibold">Name</span>
              <ShadcnInput
                ref={(el) => {
                  fieldRefs.current.name = el
                }}
                id="name"
                name="name"
                type="text"
                required
                maxLength={200}
                autoComplete="name"
                className={inputClass}
                aria-invalid={nameError.invalid}
                aria-describedby={nameError.describedBy}
              />
              {nameError.message ? (
                <span id="name-error" className="mt-1 block text-sm">
                  {nameError.message}
                </span>
              ) : null}
            </label>

            <label className="flex flex-col mt-4 w-full" htmlFor="phone">
              <span className="text-sm pb-1 font-semibold">Phone</span>
              <ShadcnInput
                ref={(el) => {
                  fieldRefs.current.phone = el
                }}
                id="phone"
                name="phone"
                type="tel"
                maxLength={50}
                autoComplete="tel"
                className={inputClass}
                aria-invalid={phoneError.invalid}
                aria-describedby={phoneError.describedBy}
              />
              {phoneError.message ? (
                <span id="phone-error" className="mt-1 block text-sm">
                  {phoneError.message}
                </span>
              ) : null}
            </label>

            <label className="flex flex-col mt-4 w-full" htmlFor="email">
              <span className="text-sm pb-1 font-semibold">Email</span>
              <ShadcnInput
                ref={(el) => {
                  fieldRefs.current.email = el
                }}
                id="email"
                name="email"
                type="email"
                maxLength={254}
                autoComplete="email"
                className={inputClass}
                aria-invalid={emailError.invalid}
                aria-describedby={emailError.describedBy}
              />
              {emailError.message ? (
                <span id="email-error" className="mt-1 block text-sm">
                  {emailError.message}
                </span>
              ) : null}
            </label>

            <label className="flex flex-col mt-4 w-full" htmlFor="notes">
              <span className="text-sm pb-1 font-semibold">Notes (optional)</span>
              <Textarea
                ref={(el) => {
                  fieldRefs.current.notes = el
                }}
                id="notes"
                name="notes"
                maxLength={2000}
                rows={4}
                className="w-full"
                aria-invalid={notesError.invalid}
                aria-describedby={notesError.describedBy}
              />
              {notesError.message ? (
                <span id="notes-error" className="mt-1 block text-sm">
                  {notesError.message}
                </span>
              ) : null}
            </label>

            <div className="mt-4">
              <label className="flex items-start gap-2" htmlFor="consent">
                <Checkbox
                  ref={(el) => {
                    fieldRefs.current.consent = el
                  }}
                  className="mt-0.5"
                  id="consent"
                  name="consent"
                  required
                  aria-invalid={consentError.invalid}
                  aria-describedby={consentError.describedBy}
                />
                <span className="min-w-0">{consentText}</span>
              </label>
              {consentError.message ? (
                <span id="consent-error" className="mt-1 block text-sm">
                  {consentError.message}
                </span>
              ) : null}
            </div>

            <button type="submit" disabled={submitting || unavailable} className={buttonVariants({ variant: 'default', className: 'mt-6 min-h-11 w-full' })}>
              {submitting ? 'Sending…' : 'Send'}
            </button>
          </form>
        </div>
      </section>
    </div>
  )
}
