import { useEffect, useRef, useState, type FormEvent } from 'react'
import { useRouter } from '@tanstack/react-router'
import { confirmGroupCheckIn, resolveGroupCheckIn } from '../server/scheduling'

type Detector = { detect: (source: HTMLVideoElement) => Promise<{ rawValue: string }[]> }
type DetectorConstructor = new (options: { formats: string[] }) => Detector
type Reservation = { id: string; clientName: string; status: string; attendance: string }

export function CheckInScanner({ workspaceId, csrf, bookingId, locale, reservations }: { workspaceId: number; csrf: string; bookingId: string; locale: 'en' | 'es'; reservations: Reservation[] }) {
  const router = useRouter()
  const es = locale === 'es'
  const [active, setActive] = useState(false)
  const [cameraAvailable, setCameraAvailable] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [pending, setPending] = useState<{ code: string; reservationId: string; clientName: string } | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const video = useRef<HTMLVideoElement>(null)
  const form = useRef<HTMLFormElement>(null)
  const input = useRef<HTMLInputElement>(null)
  const errorRef = useRef<HTMLParagraphElement>(null)
  const confirmRef = useRef<HTMLHeadingElement>(null)
  useEffect(() => { if (error) errorRef.current?.focus() }, [error])
  useEffect(() => { if (pending) confirmRef.current?.focus() }, [pending])

  useEffect(() => {
    setCameraAvailable(Boolean((window as typeof window & { BarcodeDetector?: DetectorConstructor }).BarcodeDetector && navigator.mediaDevices?.getUserMedia))
  }, [])

  useEffect(() => {
    if (!active) return
    let stopped = false
    let stream: MediaStream | undefined
    let timer: number | undefined
    const start = async () => {
      const Detector = (window as typeof window & { BarcodeDetector?: DetectorConstructor }).BarcodeDetector
      if (!Detector || !navigator.mediaDevices?.getUserMedia) throw new Error('unsupported')
      const detector = new Detector({ formats: ['qr_code'] })
      stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: 'environment' }, audio: false })
      if (stopped) { stream.getTracks().forEach((track) => track.stop()); return }
      if (!video.current) throw new Error('video unavailable')
      video.current.srcObject = stream
      await video.current.play()
      const scan = async () => {
        if (stopped || !video.current) return
        try {
          const codes = await detector.detect(video.current)
          if (stopped) return
          if (codes[0]?.rawValue && input.current && form.current) {
            input.current.value = codes[0].rawValue
            stopped = true
            stream?.getTracks().forEach((track) => track.stop())
            form.current.requestSubmit()
            return
          }
          timer = window.setTimeout(scan, 250)
        } catch { setError(es ? 'No se pudo leer la cámara. Introduce el código.' : 'The camera could not scan. Enter the code instead.'); setActive(false) }
      }
      void scan()
    }
    void start().catch(() => { if (!stopped) { setError(es ? 'Cámara no disponible. Introduce el código.' : 'Camera unavailable. Enter the code instead.'); setActive(false) } })
    return () => { stopped = true; clearTimeout(timer); stream?.getTracks().forEach((track) => track.stop()) }
  }, [active, es])

  const unavailable = () => es ? 'Este código no está disponible. Pide uno nuevo o usa la lista.' : 'This code is unavailable. Ask for a new code or use the roster.'
  async function onResolve(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy) return
    const data = new FormData(event.currentTarget)
    const code = String(data.get('code') ?? '')
    setError(''); setNotice(null); setBusy(true)
    try {
      const outcome = await resolveGroupCheckIn({ data: { workspaceId, bookingId, csrf, code } })
      const reservationId = outcome.status >= 200 && outcome.status < 300 ? outcome.result?.reservationId : undefined
      const reservation = reservationId ? reservations.find((item) => item.id === reservationId && item.status === 'confirmed' && !item.attendance) : undefined
      if (!reservation) { setError(unavailable()); return }
      setPending({ code, reservationId: reservation.id, clientName: reservation.clientName })
    } catch { setError(es ? 'El registro no está disponible. Inténtalo de nuevo o usa la lista.' : 'Check-in is unavailable. Try again or use the roster.') } finally { setBusy(false) }
  }
  async function onConfirm() {
    if (!pending || busy) return
    setBusy(true); setError('')
    try {
      const outcome = await confirmGroupCheckIn({ data: { workspaceId, bookingId, csrf, code: pending.code } })
      if (outcome.status >= 200 && outcome.status < 300) {
        setPending(null); setNotice(es ? 'Asistencia confirmada.' : 'Attendance confirmed.')
        await router.invalidate()
        return
      }
      setError(unavailable())
    } catch { setError(es ? 'El registro no está disponible. Inténtalo de nuevo o usa la lista.' : 'Check-in is unavailable. Try again or use the roster.') } finally { setBusy(false) }
  }

  return <section className="flex flex-col gap-3" aria-labelledby="check-in-heading">
    <h2 id="check-in-heading" className="text-xl font-semibold">{es ? 'Buscar con código de asistencia' : 'Find by check-in code'}</h2>
    <p>{es ? 'Escanea o introduce el código. Después verifica a la persona y confirma su asistencia.' : 'Scan or enter the code. Then verify the person and confirm attendance.'}</p>
    {cameraAvailable && <button type="button" className="min-h-11 w-fit rounded-md border border-input px-4" onClick={() => { setError(''); setActive(!active) }}>{active ? (es ? 'Detener cámara' : 'Stop camera') : (es ? 'Usar cámara' : 'Use camera')}</button>}
    {active && <video ref={video} className="w-full max-w-sm" playsInline muted aria-label={es ? 'Vista de la cámara' : 'Camera preview'} />}
    {error && <p ref={errorRef} tabIndex={-1} role="alert" className="outline-none">{error}</p>}
    {notice && <p role="status">{notice}</p>}
    {pending ? <section className="flex flex-col gap-2 rounded-md border border-border p-4" aria-labelledby="check-in-confirm-heading">
      <h3 id="check-in-confirm-heading" ref={confirmRef} tabIndex={-1} className="text-lg font-semibold outline-none">{es ? 'Confirmar asistencia' : 'Confirm attendance'}</h3>
      <p>{es ? 'Persona seleccionada' : 'Selected person'}: <strong>{pending.clientName}</strong></p>
      <p>{es ? 'Verifica a la persona antes de confirmar la asistencia. El escaneo no registró asistencia.' : 'Verify the person before confirming attendance. Scanning did not record attendance.'}</p>
      <div className="flex flex-wrap gap-2">
        <button type="button" disabled={busy} onClick={() => void onConfirm()} className="min-h-11 rounded-md border border-input px-4">{es ? 'Confirmar asistencia' : 'Confirm attendance'}</button>
        <button type="button" disabled={busy} onClick={() => { setPending(null); setError('') }} className="min-h-11 rounded-md border border-input px-4">{es ? 'Cancelar' : 'Cancel'}</button>
      </div>
    </section> : <form method="post" ref={form} noValidate onSubmit={(event) => void onResolve(event)} className="flex flex-col items-start gap-2">
      <label htmlFor="check-in-code">{es ? 'Código de asistencia' : 'Check-in code'}</label>
      <input ref={input} id="check-in-code" name="code" required autoComplete="off" className="min-h-11 w-full rounded-md border border-input bg-background px-3 py-2" />
      <button type="submit" disabled={busy} className="min-h-11 rounded-md border border-input px-4">{es ? 'Buscar reserva' : 'Find reservation'}</button>
    </form>}
  </section>
}
