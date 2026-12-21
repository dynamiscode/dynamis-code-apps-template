import { useEffect, useRef, useState } from 'react'
import { buttonVariants } from './ui/button'
import { loadFollowUpSettings, saveFollowUpSettings, type FollowUpSettingsView } from '../server/follow-ups'
import { useLocale } from '../lib/locale'

export function ClientFollowUpSettings({ workspaceId }: { workspaceId: number }) {
  const locale = useLocale()
  const es = locale === 'es'
  const [view, setView] = useState<FollowUpSettingsView | null>(null)
  const [csrf, setCsrf] = useState('')
  const [status, setStatus] = useState<'loading' | 'ready' | 'denied' | 'unavailable'>('loading')
  const [enabled, setEnabled] = useState(false)
  const [subject, setSubject] = useState('')
  const [body, setBody] = useState('')
  const [revision, setRevision] = useState(0)
  const [busy, setBusy] = useState(false)
  const [saved, setSaved] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const errorRef = useRef<HTMLDivElement>(null)

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  useEffect(() => {
    let active = true
    loadFollowUpSettings({ data: { workspaceId } }).then((result) => {
      if (!active) return
      if (result.status === 'ok') {
        setView(result.view); setCsrf(result.csrf ?? '')
        setEnabled(result.view.settings.enabled); setSubject(result.view.settings.subject); setBody(result.view.settings.body)
        setRevision(result.view.settings.revision); setStatus('ready')
      } else if (result.status === 'denied') {
        setStatus('denied')
      } else {
        setStatus('unavailable')
      }
    }).catch(() => { if (active) setStatus('unavailable') })
    return () => { active = false }
  }, [workspaceId])

  async function save() {
    if (!view) return
    if (enabled && (!subject.trim() || !body.trim())) {
      setError(es ? 'Escribe el asunto y el mensaje aprobados antes de activar el seguimiento.' : 'Enter the approved subject and message before enabling follow-ups.')
      return
    }
    setBusy(true); setError(null); setSaved(false)
    try {
      const outcome = await saveFollowUpSettings({ data: { workspaceId, csrf, enabled, subject, body, expectedRevision: revision } })
      if (outcome.status === 'signed-out') {
        window.location.assign(`/login?return_to=${encodeURIComponent(window.location.pathname)}`)
        return
      }
      if (outcome.status === 'problem') {
        const labels: Record<string, string> = es ? {
          'followup-settings-conflict': 'La configuración cambió mientras guardabas. Revisa los valores actuales e inténtalo de nuevo.',
          'followup-settings-invalid': 'Revisa el asunto (200 caracteres) y el mensaje (2.000 caracteres) antes de guardar.',
          'workspace-forbidden': 'Solo los propietarios y administradores pueden cambiar la configuración de seguimientos.',
        } : {
          'followup-settings-conflict': 'Follow-up settings changed while you were saving. Review the current values and try again.',
          'followup-settings-invalid': 'Check the subject (200 characters) and message (2,000 characters) before saving.',
          'workspace-forbidden': 'Only owners and administrators can change follow-up settings.',
        }
        setError(labels[outcome.code] ?? outcome.detail)
        if (outcome.code === 'followup-settings-conflict') {
          const latest = await loadFollowUpSettings({ data: { workspaceId } }).catch(() => null)
          if (latest?.status === 'ok') {
            setView(latest.view); setCsrf(latest.csrf ?? '')
            setEnabled(latest.view.settings.enabled); setSubject(latest.view.settings.subject); setBody(latest.view.settings.body)
            setRevision(latest.view.settings.revision)
          }
        }
        return
      }
      setView(outcome.view)
      setEnabled(outcome.view.settings.enabled); setSubject(outcome.view.settings.subject); setBody(outcome.view.settings.body)
      setRevision(outcome.view.settings.revision); setSaved(true)
    } catch {
      setError(es ? 'No se pudo guardar la configuración de seguimientos. Los valores escritos se conservan.' : 'Follow-up settings could not be saved. Your entered values are preserved.')
    } finally {
      setBusy(false)
    }
  }

  if (status === 'loading') return <p role="status">{es ? 'Cargando configuración de seguimientos…' : 'Loading follow-up settings…'}</p>
  if (status === 'denied') return <p>{es ? 'Solo los propietarios y administradores pueden configurar los seguimientos.' : 'Only owners and administrators can configure follow-ups.'}</p>
  if (status === 'unavailable' || !view) return <p role="status">{es ? 'La configuración de seguimientos no está disponible.' : 'Follow-up settings are unavailable.'}</p>

  return (
    <section aria-labelledby="followup-settings-heading" className="flex flex-col gap-3 rounded-lg border border-border bg-card p-4 sm:p-6">
      <h2 id="followup-settings-heading" className="text-xl font-semibold">{es ? 'Seguimiento de cortesía' : 'Complimentary follow-up'}</h2>
      <p>{es ? 'El personal autorizado puede programar un correo promocional aprobado 24 horas después de una asistencia de cortesía registrada. Se requiere permiso promocional vigente y dirección verificada; se usa únicamente el Resend del espacio de trabajo.' : 'Authorized staff can schedule one approved promotional email 24 hours after complimentary attendance is recorded. Current promotional permission and a verified address are required; only workspace Resend is used.'}</p>
      <p>{es ? 'Marcadores disponibles' : 'Available placeholders'}: {'{client_name}'}, {'{workspace_name}'}, {'{session_name}'}.</p>
      {saved ? <p role="status" className="text-foreground">{es ? 'Configuración de seguimientos guardada.' : 'Follow-up settings saved.'}</p> : null}
      {error ? <div ref={errorRef} tabIndex={-1} role="alert" className="rounded-md border border-destructive p-3 text-destructive outline-none">{error}</div> : null}
      <form method="post" className="flex flex-col gap-3" onSubmit={(event) => { event.preventDefault(); void save() }} noValidate>
        <label className="flex min-h-11 items-start gap-2" htmlFor="followup-settings-enabled">
          <input id="followup-settings-enabled" type="checkbox" checked={enabled} onChange={(event) => setEnabled(event.target.checked)} disabled={busy} />
          <span>{es ? 'Permitir que el personal autorizado programe seguimientos de cortesía.' : 'Allow authorized staff to schedule complimentary follow-ups.'}</span>
        </label>
        <label className="flex flex-col gap-1" htmlFor="followup-settings-subject">
          {es ? 'Asunto aprobado' : 'Approved subject'}
          <input id="followup-settings-subject" type="text" maxLength={200} required={enabled} value={subject} onChange={(event) => setSubject(event.target.value)} disabled={busy} className="min-h-11 w-full rounded-md border border-input bg-background px-3 py-2" />
        </label>
        <label className="flex flex-col gap-1" htmlFor="followup-settings-body">
          {es ? 'Mensaje aprobado (texto plano)' : 'Approved message (plain text)'}
          <textarea id="followup-settings-body" rows={6} maxLength={2000} required={enabled} value={body} onChange={(event) => setBody(event.target.value)} disabled={busy} className="min-h-24 w-full rounded-md border border-input bg-background px-3 py-2" />
        </label>
        <p>{es ? 'Cambiar la plantilla o desactivar los seguimientos suprime el trabajo pendiente. Un enlace de retirada se añade automáticamente a cada correo promocional.' : 'Changing the template or disabling follow-ups suppresses pending work. An unsubscribe link is added automatically to each promotional email.'}</p>
        <div><button type="submit" className={buttonVariants({ className: 'min-h-11' })} disabled={busy}>{es ? 'Guardar configuración de seguimientos' : 'Save follow-up settings'}</button></div>
      </form>
    </section>
  )
}
