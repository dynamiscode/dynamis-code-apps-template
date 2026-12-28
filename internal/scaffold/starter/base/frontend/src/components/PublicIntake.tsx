import { useEffect, useRef, useState } from 'react'
import { FocusAlert, useFocusOnSignal } from '../lib/focus-alert'
import { busyFormOptions, useAppForm } from '../lib/app-form'
import { loadPublicIntake, submitPublicIntake, type IntakeFieldErrors } from '../server/intake'
import { CardShell, StatePage } from '../lib/state-page'
import { headingPageClass } from '../lib/table-classes'
import { intakeOfferingHref, intakeOfferingPrice, type IntakeMode } from '../lib/intake-links'
import { Checkbox } from './ui/checkbox'
import { Radio, RadioGroup } from './ui/radio'
import type { PublicIntakeStatus, PublicIntakeSubmitRequest } from '../server/private-ui-types'

export type { IntakeMode }
type Offering = NonNullable<PublicIntakeStatus['offerings']>[number]
type FieldName = 'name' | 'phone' | 'email' | 'notes' | 'consent'

const unavailableMessage = 'This form is unavailable. It may have been turned off or expired.'
const genericErrorMessage = 'Unable to send your message. Please try again.'
const fieldOrder: FieldName[] = ['name', 'phone', 'email', 'notes', 'consent']

function offeringKey(item: Offering) {
  return `${item.entryId}-${item.priceId}`
}

function readFragmentToken(): string {
  try {
    const raw = window.location.hash.replace(/^#/, '')
    return raw ? decodeURIComponent(raw) : ''
  } catch {
    return ''
  }
}

export function PublicIntake({
  mode,
  token: pathToken,
  initial,
  entry,
  price,
}: {
  mode: IntakeMode
  token?: string
  initial?: PublicIntakeStatus & { requestKey: string }
  entry: string
  price: string
}) {
  const [fragmentToken, setFragmentToken] = useState('')
  const [fragmentReady, setFragmentReady] = useState(mode === 'path')
  const [status, setStatus] = useState<(PublicIntakeStatus & { requestKey: string }) | null>(initial ?? null)
  const token = mode === 'path' ? (pathToken ?? '') : fragmentToken

  useEffect(() => {
    if (mode !== 'fragment') return
    const read = () => {
      setFragmentToken(readFragmentToken())
      setFragmentReady(true)
    }
    read()
    window.addEventListener('hashchange', read)
    return () => window.removeEventListener('hashchange', read)
  }, [mode])

  useEffect(() => {
    if (mode !== 'fragment' || !fragmentReady) return
    if (!fragmentToken) {
      setStatus({ available: false, requestKey: crypto.randomUUID() })
      return
    }
    let active = true
    setStatus(null)
    loadPublicIntake({ data: { token: fragmentToken } })
      .then((result) => {
        if (active) setStatus(result)
      })
      .catch(() => {
        if (active) setStatus({ available: false, requestKey: crypto.randomUUID() })
      })
    return () => {
      active = false
    }
  }, [mode, fragmentReady, fragmentToken])

  if (!fragmentReady || !status) {
    return <StatePage headingId="intake-heading" title="Contact us" text="Loading…" />
  }
  if (!status.available) {
    return <StatePage headingId="intake-heading" title="Form unavailable" text={unavailableMessage} />
  }
  const offerings = status.offerings ?? []
  const selected = offerings.find((item) => String(item.entryId) === entry && String(item.priceId) === price)
  if ((entry || price) && entry !== 'general' && !selected) {
    return (
      <StatePage headingId="intake-heading" title="Offering unavailable" text="This offering is no longer available. Contact the organization for help.">
        <p className="mt-4">
          <a className="underline" href={intakeOfferingHref(mode, token, offerings.length ? '' : 'general')}>
            {offerings.length ? 'View available offerings' : 'Contact us without selecting an offering'}
          </a>
        </p>
      </StatePage>
    )
  }
  if (offerings.length && !selected && entry !== 'general') {
    return (
      <CardShell headingId="intake-heading" title="Ask about an offering">
        <p>Select an offering to ask about. Your request is not a purchase.</p>
        <ul>
          {offerings.map((item) => (
            <li key={offeringKey(item)} className="wrap-anywhere border-b border-border p-3 odd:bg-muted">
              <h2 className="font-semibold">
                <a className="inline-flex min-h-11 items-center underline" href={intakeOfferingHref(mode, token, String(item.entryId), String(item.priceId))}>
                  Ask about {item.name} — {item.variant}
                </a>
              </h2>
              <p className="tabular-nums">{intakeOfferingPrice(item.mode, item.amount, item.currency)}</p>
              {item.eligibility ? <p>{item.eligibility}</p> : null}
            </li>
          ))}
        </ul>
        <p className="mt-6">
          <a className="underline" href={intakeOfferingHref(mode, token, 'general')}>
            Contact us without selecting an offering
          </a>
        </p>
      </CardShell>
    )
  }
  return (
    <IntakeForm
      key={`${mode}:${token}`}
      token={token}
      consentText={status.consentText ?? ''}
      consentVersion={status.consentVersion ?? ''}
      selected={selected}
      offerings={offerings}
      requestKey={status.requestKey}
    />
  )
}

function IntakeForm({
  token,
  consentText: initialConsentText,
  consentVersion: initialConsentVersion,
  selected: initialSelected,
  offerings,
  requestKey,
}: {
  token: string
  consentText: string
  consentVersion: string
  selected?: Offering
  offerings: Offering[]
  requestKey: string
}) {
  const [consentText, setConsentText] = useState(initialConsentText)
  const [consentVersion, setConsentVersion] = useState(initialConsentVersion)
  const [selected, setSelected] = useState(initialSelected)
  const [formError, setFormError] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<IntakeFieldErrors>({})
  const [unavailable, setUnavailable] = useState(false)
  const [submitted, setSubmitted] = useState(false)
  const [stableRequestKey] = useState(requestKey)
  const [uncertain, setUncertain] = useState<PublicIntakeSubmitRequest | null>(null)
  const canSubmit = !unavailable && (!uncertain || Boolean(uncertain.requestKey))
  const thanksRef = useRef<HTMLDivElement>(null)
  const resetConsent = useRef<() => void>(() => {})

  const [submitBusy, setSubmitBusy] = useState<string | null>(null)
  const form = useAppForm(busyFormOptions({
    busyKey: 'submit', setBusy: setSubmitBusy,
    defaultValues: { name: '', phone: '', email: '', notes: '', consent: false, website: '' },
    onSubmit: async (value) => {
      if (!canSubmit) return
      setFormError(null)
      setFieldErrors({})
      const data = uncertain ?? {
        ...value, token, consentVersion,
        ...(selected ? { entryId: selected.entryId, priceId: selected.priceId, entryRevision: selected.entryRevision, priceRevision: selected.priceRevision, requestKey: stableRequestKey } : {}),
      }
      function markUncertain() {
        setUncertain(data)
        setFormError(data.requestKey
          ? "We couldn't confirm delivery. Retry the same request to avoid sending a duplicate."
          : "We couldn't confirm delivery. Contact the organization before sending again.")
      }
      try {
        const result = await submitPublicIntake({ data })
        switch (result.outcome) {
          case 'uncertain':
            markUncertain()
            return
          case 'submitted':
            setSubmitted(true)
            return
          case 'unavailable':
            setUnavailable(true)
            return
          case 'consent-changed': {
            setUncertain(null)
            resetConsent.current()
            try {
              const latest = await loadPublicIntake({ data: { token } })
              if (!latest.available || !latest.consentVersion) {
                setUnavailable(true)
                return
              }
              setConsentText(latest.consentText ?? '')
              setConsentVersion(latest.consentVersion)
              setFormError('The consent statement changed. Review it and agree again.')
            } catch {
              setFormError(genericErrorMessage)
            }
            return
          }
          case 'invalid':
            setUncertain(null)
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
            setUncertain(null)
            setFormError(result.detail)
            return
          default:
            setFormError(result.detail ?? genericErrorMessage)
        }
      } catch {
        markUncertain()
      }
    },
  }))
  resetConsent.current = () => form.setFieldValue('consent', false)
  const submitting = submitBusy !== null
  const locked = submitting || Boolean(uncertain)

  useFocusOnSignal(thanksRef, submitted)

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
      {selected ? (
        <div className="wrap-anywhere">
          <h2 className="font-semibold">{selected.name}</h2>
          <p>{selected.variant}: {intakeOfferingPrice(selected.mode, selected.amount, selected.currency)}</p>
          {selected.eligibility ? <p>{selected.eligibility}</p> : null}
          <p>This request is not a purchase.</p>
        </div>
      ) : null}
      {offerings.length && !unavailable && !uncertain ? (
        <details>
          <summary className="min-h-11 cursor-pointer py-2 underline">
            {selected ? 'Change offering' : 'Choose an offering'}
          </summary>
          <RadioGroup
            aria-label="Offering"
            disabled={submitting}
            value={selected ? offeringKey(selected) : 'general'}
            onValueChange={(value) => {
              setSelected(offerings.find((item) => offeringKey(item) === value))
              resetConsent.current()
            }}
          >
            {offerings.map((item) => (
              <label key={offeringKey(item)} className="flex min-h-11 items-start gap-2 py-2">
                <Radio value={offeringKey(item)} className="mt-1" />
                <span className="min-w-0 wrap-anywhere">
                  {item.name} — {item.variant}: {intakeOfferingPrice(item.mode, item.amount, item.currency)}
                  {item.eligibility ? <span className="block">{item.eligibility}</span> : null}
                </span>
              </label>
            ))}
            <label className="flex min-h-11 items-center gap-2">
              <Radio value="general" />
              No offering
            </label>
          </RadioGroup>
        </details>
      ) : null}
      {unavailable ? (
        <FocusAlert signal={unavailable} role="alert" variant="warning" className="mt-4">
          <span>This offering or form is no longer available. Copy your draft and contact the organization.</span>
        </FocusAlert>
      ) : null}
      <p id="intake-contact-help" className="mt-1">
        Enter a phone number or email address.
      </p>

      {formError ? (
        <FocusAlert signal={formError} role="alert" variant="destructive" className="mt-4">
          <span>{formError}</span>
        </FocusAlert>
      ) : null}

      <form className="mt-4" onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }} aria-busy={submitting} noValidate><form.AppForm>
        <form.AppField name="website">
          {(field) => (
            // Honeypot deliberately native, not SDK/ui Input: state-bound so the JS
            // submit path still sees a bot fill, while `hidden` + tabIndex={-1} +
            // aria-hidden keep it invisible and unreachable for humans.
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
              readOnly={locked}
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
              readOnly={locked}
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
              readOnly={locked}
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
              readOnly={locked}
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
                  disabled={locked}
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

        {canSubmit ? (
          <form.SubmitButton className="mt-6 min-h-11 w-full" pendingChildren="Sending…">
            {uncertain ? 'Retry same request' : 'Send'}
          </form.SubmitButton>
        ) : null}
      </form.AppForm></form>
    </CardShell>
  )
}
