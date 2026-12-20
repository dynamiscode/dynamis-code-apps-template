export function GroupAttendance({ action, csrf, bookingId, resourceId, reservationId, requestKey, attendance, canAttend, canCorrect, locale }: {
  action: string; csrf: string; bookingId: string; resourceId: string; reservationId: string; requestKey: string
  attendance: 'attended' | 'absent' | null; canAttend: boolean; canCorrect: boolean; locale: 'en' | 'es'
}) {
  if (!canAttend && !canCorrect) return null
  const es = locale === 'es'
  const hidden = (name: string, value: string) => <input type="hidden" name={name} value={value} />
  const fieldClass = 'min-h-11 w-full rounded-md border border-input bg-background px-3 py-2'
  return <div className="mt-3 flex flex-col gap-3">
    {!attendance && canAttend ? <form method="post" action={action} className="flex flex-wrap items-center gap-2">
      {hidden('csrf', csrf)}{hidden('resource_id', resourceId)}{hidden('booking_id', bookingId)}{hidden('reservation_id', reservationId)}{hidden('request_key', requestKey)}{hidden('return_session', bookingId)}
      <button type="submit" name="intent" value="group-attendance" className="min-h-11 rounded-md border border-input px-4">{es ? 'Asistió' : 'Attended'}</button>
      <button type="submit" name="intent" value="group-review-absence" className="min-h-11 rounded-md border border-input px-4">{es ? 'Revisar ausencia' : 'Review absence'}</button>
    </form> : null}
    {attendance && canCorrect ? <form method="post" action={action} className="flex flex-col gap-2">
      {hidden('csrf', csrf)}{hidden('intent', 'group-review-correction')}{hidden('resource_id', resourceId)}{hidden('booking_id', bookingId)}{hidden('reservation_id', reservationId)}{hidden('request_key', requestKey)}{hidden('return_session', bookingId)}
      <label htmlFor={`correction-status-${reservationId}`}>{es ? 'Estado corregido' : 'Corrected attendance'}</label>
      <select id={`correction-status-${reservationId}`} name="status" required className={fieldClass} defaultValue={attendance === 'attended' ? 'absent' : 'attended'}>
        {attendance === 'absent' ? <option value="attended">{es ? 'Asistió' : 'Attended'}</option> : <option value="absent">{es ? 'No asistió' : 'Absent'}</option>}
      </select>
      <label htmlFor={`correction-reason-${reservationId}`}>{es ? 'Motivo' : 'Reason'}</label>
      <textarea id={`correction-reason-${reservationId}`} name="reason" required maxLength={1000} className={fieldClass} />
      <button type="submit" className="min-h-11 w-fit rounded-md border border-input px-4">{es ? 'Revisar corrección' : 'Review correction'}</button>
    </form> : null}
  </div>
}
