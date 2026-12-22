import { useEffect, useRef, useState, type FormEvent } from 'react'

export type AttendanceSubmission = {
  kind: 'attendance' | 'correction'
  status: 'attended' | 'absent'
  reason?: string
  idempotencyKey: string
  expectedEventId?: string
}

export function GroupAttendance({ onSubmit, busy: externalBusy, bookingId, reservationId, requestKey, attendance, canAttend, canCorrect, locale, lastEventId, courtesyState }: {
  onSubmit: (input: AttendanceSubmission) => Promise<boolean>
  busy?: boolean
  bookingId: string
  reservationId: string
  requestKey: string
  attendance: 'attended' | 'absent' | null
  canAttend: boolean
  canCorrect: boolean
  locale: 'en' | 'es'
  lastEventId?: string
  courtesyState?: string
}) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [review, setReview] = useState<{ kind: 'absence' | 'correction'; status: 'attended' | 'absent'; reason: string; key: string } | null>(null)
  const errorRef = useRef<HTMLParagraphElement>(null)
  const headingRef = useRef<HTMLHeadingElement>(null)
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  useEffect(() => { if (review) headingRef.current?.focus() }, [review])
  if (!canAttend && !canCorrect && !attendance) return null
  const es = locale === 'es'
  const fieldClass = 'min-h-11 w-full rounded-md border border-input bg-background px-3 py-2'
  const disabled = Boolean(busy || externalBusy)
  const failure = es ? 'No se pudo revisar la asistencia. Inténtalo de nuevo.' : 'Unable to review attendance. Try again.'

  async function apply(input: AttendanceSubmission) {
    if (disabled) return
    setError(null)
    setBusy(true)
    try {
      const ok = await onSubmit(input)
      if (ok) { setReview(null); return }
      setError(failure)
    } catch { setError(failure) } finally { setBusy(false) }
  }


  return <div className="mt-3 flex flex-col gap-3">
    {error ? <p ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p> : null}
    {review ? <section role="alertdialog" aria-labelledby={`attendance-review-${reservationId}`} className="flex flex-col gap-2 rounded-md border border-border p-4">
      <h3 id={`attendance-review-${reservationId}`} ref={headingRef} tabIndex={-1} className="font-semibold outline-none">
        {review.kind === 'absence' ? (es ? 'Confirmar ausencia' : 'Confirm absence') : (es ? 'Revisar corrección de asistencia' : 'Review attendance correction')}
      </h3>
      <p>{es ? 'Sesión' : 'Session'}: {bookingId}</p>
      <p>{es ? 'Asistencia solicitada' : 'Requested attendance'}: {review.status === 'attended' ? (es ? 'Asistió' : 'Attended') : (es ? 'No asistió' : 'Absent')}</p>
      {review.reason ? <p>{es ? 'Motivo' : 'Reason'}: {review.reason}</p> : null}
      {courtesyState && courtesyState !== 'none' ? <p>{review.status === 'attended'
        ? (es ? 'La sesión de cortesía se marcará como utilizada. Una reserva o uso en conflicto puede impedir esta corrección.' : 'The complimentary session will be marked used. A conflicting reservation or use may prevent this correction.')
        : (es ? 'La sesión de cortesía se liberará.' : 'The complimentary session will be released.')}</p> : null}
      <div className="flex flex-wrap gap-2">
        <button type="button" disabled={disabled} onClick={() => void apply({ kind: review.kind === 'absence' ? 'attendance' : 'correction', status: review.status, ...(review.kind === 'correction' ? { reason: review.reason, expectedEventId: lastEventId ?? '' } : {}), idempotencyKey: review.key })} className="min-h-11 rounded-md border border-input px-4">{es ? 'Confirmar' : 'Confirm'}</button>
        <button type="button" disabled={disabled} onClick={() => { setReview(null); setError(null) }} className="min-h-11 rounded-md border border-input px-4">{es ? 'Cancelar' : 'Cancel'}</button>
      </div>
    </section> : <>
      {!attendance && canAttend ? <div className="flex flex-wrap items-center gap-2">
        <button type="button" disabled={disabled} onClick={() => void apply({ kind: 'attendance', status: 'attended', idempotencyKey: `${requestKey}:attended` })} className="min-h-11 rounded-md border border-input px-4">{es ? 'Asistió' : 'Attended'}</button>
        <button type="button" disabled={disabled} onClick={() => setReview({ kind: 'absence', status: 'absent', reason: '', key: `${requestKey}:absent` })} className="min-h-11 rounded-md border border-input px-4">{es ? 'Revisar ausencia' : 'Review absence'}</button>
      </div> : null}
      {attendance && canCorrect ? <form className="flex flex-col gap-2" noValidate onSubmit={(event: FormEvent<HTMLFormElement>) => {
        event.preventDefault()
        const data = new FormData(event.currentTarget)
        setReview({ kind: 'correction', status: String(data.get('status') ?? '') === 'attended' ? 'attended' : 'absent', reason: String(data.get('reason') ?? ''), key: `${requestKey}:correction:${crypto.randomUUID()}` })
      }}>
        <label htmlFor={`correction-status-${reservationId}`}>{es ? 'Estado corregido' : 'Corrected attendance'}</label>
        <select id={`correction-status-${reservationId}`} name="status" required className={fieldClass} defaultValue={attendance === 'attended' ? 'absent' : 'attended'}>
          {attendance === 'absent' ? <option value="attended">{es ? 'Asistió' : 'Attended'}</option> : <option value="absent">{es ? 'No asistió' : 'Absent'}</option>}
        </select>
        <label htmlFor={`correction-reason-${reservationId}`}>{es ? 'Motivo' : 'Reason'}</label>
        <textarea id={`correction-reason-${reservationId}`} name="reason" required maxLength={1000} className={fieldClass} />
        <button type="submit" disabled={disabled} className="min-h-11 w-fit rounded-md border border-input px-4">{es ? 'Revisar corrección' : 'Review correction'}</button>
      </form> : null}
    </>}
  </div>
}
