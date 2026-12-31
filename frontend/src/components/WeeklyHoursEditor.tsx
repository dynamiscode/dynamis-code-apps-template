import { useLayoutEffect, useRef, useState } from 'react'
import { useBlocker } from '@tanstack/react-router'
import { useSelector } from '@tanstack/react-form'
import { useAppForm } from '../lib/app-form'
import type { SchedulingResource, SchedulingWorkingHours, UpdateSchedulingHoursRequest } from '../server/private-ui-types'
import { AlertDialog } from './ui/alert-dialog'
import { Button } from './ui/button'

type Shift = { days: string[]; start: string; end: string }
type Props = {
  resource: SchedulingResource
  timeZone: string
  canRead: boolean
  disabled: boolean
  labels: Record<string, string>
  es: boolean
  save: (body: UpdateSchedulingHoursRequest) => Promise<{ status: number }>
  refresh: () => Promise<unknown>
}

const days = ['1', '2', '3', '4', '5', '6', '0']
const weekdays = days.slice(0, 5)
const order = (a: SchedulingWorkingHours, b: SchedulingWorkingHours) =>
  a.weekday - b.weekday || a.start.localeCompare(b.start)

export function WeeklyHoursEditor(props: Props) {
  const [editing, setEditing] = useState(false)
  const [saved, setSaved] = useState(false)
  const trigger = useRef<HTMLButtonElement>(null)
  const restoreFocus = useRef(false)
  useLayoutEffect(() => {
    if (editing || props.disabled || !restoreFocus.current) return
    restoreFocus.current = false
    if (document.activeElement === document.body) trigger.current?.focus()
  }, [editing, props.disabled])
  const close = (published: boolean) => {
    restoreFocus.current = true
    setEditing(false)
    setSaved(published)
  }
  if (editing) return <WeekDraft {...props} close={close} />
  return (
    <>
      <Button type="button" ref={trigger} variant="secondary" className="min-h-11" disabled={props.disabled}
        onClick={() => setEditing(true)}>
        {props.labels.editHours}<span className="sr-only"> · {props.resource.name}</span>
      </Button>
      {saved && <p role="status">{props.es ? 'Horario guardado' : 'Week saved'} · {props.resource.name}</p>}
    </>
  )
}

function WeekDraft({ resource, timeZone, canRead, disabled, labels, es, save, refresh, close }: Props & {
  close: (published: boolean) => void
}) {
  const [expected] = useState(() => ({ hours: resource.workingHours, timeZone, replaceHidden: !canRead }))
  const [review, setReview] = useState(false)
  const [expanded, setExpanded] = useState(true)
  const [error, setError] = useState('')
  const [blocked, setBlocked] = useState(false)
  const [pending, setPending] = useState(false)
  const heading = useRef<HTMLHeadingElement>(null)
  const message = useRef<HTMLParagraphElement>(null)
  const editor = useRef<HTMLFormElement>(null)
  const id = 'hours-' + resource.id
  const [initial] = useState(() => ({
    shifts: expected.hours.map(({ weekday, start, end }): Shift => ({ days: [String(weekday)], start, end })),
  }))
  const form = useAppForm({
    defaultValues: initial,
    onSubmit: async () => {
      if (disabled || pending || blocked) return
      const invalid = shifts.findIndex(row => !row.days.length || !row.start || !row.end || row.start >= row.end)
      if (invalid >= 0) {
        fail((es ? 'Turno ' : 'Shift ') + (invalid + 1) + (es
          ? ' · Elige los días y una hora de fin posterior al inicio.'
          : ' · Choose days and an end time later than the start.'))
        return
      }
      const overlap = hours.find((h, i) => i > 0 && h.weekday === hours[i - 1].weekday && h.start < hours[i - 1].end)
      if (overlap) {
        fail(labels['day_' + overlap.weekday] + ' · ' + labels.invalidHours)
        return
      }
      if (!review) {
        showReview(true)
        return
      }
      setPending(true)
      let status = 0
      try {
        status = (await save({ hours, expected })).status
      } catch {
        // The server may have committed even when the response was lost.
      }
      if (status === 422) {
        setReview(false)
        setPending(false)
        fail(labels.invalidHours)
        return
      }
      if (status === 200) {
        try {
          await refresh()
          close(true)
          return
        } catch {
          fail(es ? 'Se guardó el horario, pero no se pudo actualizar la vista.' : 'Week saved, but the schedule could not refresh.')
        }
      } else if (status === 409) {
        fail(es ? 'El horario, la zona horaria o el acceso cambió. Comprueba la semana actual.' : 'Hours, time zone or access changed. Check the current week.')
      } else if ([401, 403, 404].includes(status)) {
        fail(es ? 'Ya no tienes acceso a este horario.' : 'This schedule is no longer available to you.')
      } else {
        fail(es ? 'No se confirmó el cambio. Comprueba la semana actual antes de volver a intentarlo.' : 'Save unconfirmed. Check the current week before trying again.')
      }
      setBlocked(true)
      setPending(false)
    },
  })
  const shifts = useSelector(form.store, state => state.values.shifts)
  const hours = shifts.flatMap(row => row.days.map(day => ({
    weekday: Number(day), start: row.start, end: row.end,
  }))).sort(order)
  const dirty = useSelector(form.store, state => state.isDirty)
  const blocker = useBlocker({
    disabled: !dirty && !pending,
    shouldBlockFn: ({ current, next }) =>
      current.pathname !== next.pathname || JSON.stringify(current.search) !== JSON.stringify(next.search),
    withResolver: true,
  })
  function focusAfterChange(target: () => HTMLElement | null | undefined) {
    const source = document.activeElement
    if (source !== document.body && !editor.current?.contains(source)) return
    requestAnimationFrame(() => {
      if (document.activeElement === source || document.activeElement === document.body) target()?.focus()
    })
  }
  function fail(text: string) {
    setError(text)
    focusAfterChange(() => message.current)
  }
  function showReview(next: boolean) {
    setError('')
    setReview(next)
    focusAfterChange(() => heading.current)
  }
  function change(index: number, replacements: Shift[]) {
    const updated = [...shifts]
    updated.splice(index, 1, ...replacements)
    form.setFieldValue('shifts', updated)
    setError('')
    focusAfterChange(() => editor.current?.querySelector<HTMLElement>('#' + id + '-' + index + ', [data-add-shift]'))
  }
  const busy = disabled || pending
  return (
    <form ref={editor} className="mt-2 flex flex-col gap-3" noValidate
      onSubmit={event => { event.preventDefault(); void form.handleSubmit() }}>
      <form.AppForm>
        <Button type="button" variant="secondary" className="min-h-11 w-fit" aria-controls={id} aria-expanded={expanded}
          disabled={busy} onClick={() => setExpanded(!expanded)}>
          {blocked ? (expanded ? (es ? 'Ocultar borrador' : 'Hide draft') : (es ? 'Ver borrador' : 'Show draft'))
            : expanded ? (es ? 'Ocultar horario' : 'Hide editor') : (es ? 'Retomar horario' : 'Resume editing hours')}
        </Button>
        <div id={id} hidden={!expanded}>
          <h3 ref={heading} tabIndex={-1} className="font-semibold break-words">
            {blocked ? (es ? 'Borrador de solo lectura' : 'Read-only draft')
              : review ? (es ? 'Revisar semana' : 'Review week') : labels.editHours} · {resource.name} · {expected.timeZone}
          </h3>
          {!canRead && <p className="my-2 font-medium">{es
            ? 'No puedes ver el horario actual. Guardar reemplaza toda la semana, incluso los horarios que no ves.'
            : 'You cannot view current hours. Saving replaces the entire week, including hours you cannot see.'}</p>}
          {error && <p ref={message} tabIndex={-1} role="alert" className="my-2 text-destructive">{error}</p>}
          {review ? (
            <ul className="my-3 space-y-2">
              {days.map(day => (
                <li key={day}>
                  <strong>{labels['day_' + day]}</strong>{' '}
                  {hours.filter(h => h.weekday === Number(day)).map(h => h.start + '–' + h.end).join(', ') || (es ? 'Cerrado' : 'Closed')}
                </li>
              ))}
            </ul>
          ) : (
            <>
              <p className="my-2">{es ? 'Elige los días de cada turno. Añade otro turno para dividir el día.' : 'Choose days for each shift. Add another shift for a split day.'}</p>
              {shifts.map((shift, i) => (
                <fieldset key={i} id={id + '-' + i} tabIndex={-1} className="my-3 min-w-0 border-t border-border py-2">
                  <legend className="font-semibold">{es ? 'Turno' : 'Shift'} {i + 1}</legend>
                  <div className="flex flex-wrap gap-3">
                    {(['start', 'end'] as const).map(key => (
                      <div key={key}>
                        <form.AppField name={`shifts[${i}].${key}`}>
                          {field => <field.TimeField id={id + '-' + i + '-' + key} name={key} required disabled={busy}
                            label={labels[key]} labelClassName="block font-medium" className="mt-1 min-h-11" />}
                        </form.AppField>
                      </div>
                    ))}
                  </div>
                  <div className="my-2 flex flex-wrap gap-x-4">
                    <form.AppField name={`shifts[${i}].days`}>
                      {field => <>{days.map(day => (
                        <field.CheckboxField key={day} id={id + '-' + i + '-day-' + day}
                          label={labels['day_' + day]} value={day} disabled={busy} />
                      ))}</>}
                    </form.AppField>
                  </div>
                  <div className="flex flex-wrap gap-2">
                    <Button type="button" variant="outline" className="min-h-11" disabled={busy}
                      onClick={() => form.setFieldValue(`shifts[${i}].days`, [...new Set([...shift.days, ...weekdays])])}>
                      {es ? 'Elegir lunes a viernes' : 'Select Monday–Friday'}
                    </Button>
                    {shift.days.length > 1 && <Button type="button" variant="outline" className="min-h-11" disabled={busy}
                      onClick={() => change(i, shift.days.map(day => ({ ...shift, days: [day] })))}>
                      {es ? 'Editar días por separado' : 'Edit days separately'}
                    </Button>}
                    <Button type="button" variant="ghost" className="min-h-11" disabled={busy} onClick={() => change(i, [])}>
                      {es ? 'Quitar turno' : 'Remove shift'} {i + 1}
                    </Button>
                  </div>
                </fieldset>
              ))}
              <Button type="button" data-add-shift variant="secondary" className="min-h-11" disabled={busy}
                onClick={() => change(shifts.length, [{ days: [], start: '', end: '' }])}>
                {es ? 'Añadir turno' : 'Add shift'}
              </Button>
            </>
          )}
          <div className="mt-3 flex flex-wrap gap-2">
            {!blocked && <form.SubmitButton disabled={busy || (!dirty && canRead)} className="min-h-11"
              pendingChildren={es ? 'Guardando…' : 'Saving…'}>
              {!review ? (es ? 'Revisar semana' : 'Review week')
                : !hours.length ? (es ? 'Cerrar todos los días' : 'Close all days')
                : canRead ? (es ? 'Guardar semana' : 'Save week') : (es ? 'Reemplazar semana oculta' : 'Replace hidden week')}
            </form.SubmitButton>}
            {review && !blocked && <Button type="button" disabled={busy} variant="outline" className="min-h-11" onClick={() => showReview(false)}>
              {es ? 'Volver a editar' : 'Back to editing'}
            </Button>}
            {blocked && <Button type="button" disabled={busy} variant="outline" className="min-h-11"
              onClick={async () => {
                setPending(true)
                try {
                  await refresh()
                  if (canRead) {
                    fail(es ? 'Compara el horario actual con el borrador. Descarta el borrador para empezar de nuevo.' : 'Compare the current hours with this draft. Discard the draft to start again.')
                  } else {
                    fail(es ? 'No puedes ver el horario actual. Pide a alguien con acceso que lo compruebe antes de volver a intentarlo.' : 'You cannot see current hours. Ask someone with access to verify before trying again.')
                  }
                } catch { fail(labels.failure) }
                finally { setPending(false) }
              }}>
              {canRead ? (es ? 'Actualizar horario' : 'Check current hours') : (es ? 'Comprobar acceso' : 'Check access')}
            </Button>}
            <Button type="button" variant="ghost" disabled={busy} className="min-h-11" onClick={() => close(false)}>
              {es ? 'Descartar borrador' : 'Discard draft'}
            </Button>
          </div>
        </div>
        {blocker.status === 'blocked' && <AlertDialog open title={es ? '¿Salir sin guardar?' : 'Leave without saving?'}
          description={es ? 'Se perderá el borrador del horario.' : 'Leaving discards this draft week.'}
          cancelLabel={es ? 'Quedarme' : 'Stay'} confirmLabel={es ? 'Descartar y salir' : 'Discard and leave'}
          confirmVariant="destructive" confirmDisabled={pending}
          onOpenChange={open => { if (!open) blocker.reset() }} onConfirm={blocker.proceed} />}
      </form.AppForm>
    </form>
  )
}
