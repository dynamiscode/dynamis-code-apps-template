import { useEffect, useRef, useState } from 'react'

type Detector = { detect: (source: HTMLVideoElement) => Promise<{ rawValue: string }[]> }
type DetectorConstructor = new (options: { formats: string[] }) => Detector

export function CheckInScanner({ action, csrf, bookingId, resourceId, locale }: { action: string; csrf: string; bookingId: string; resourceId: string; locale: 'en' | 'es' }) {
  const es = locale === 'es'
  const [active, setActive] = useState(false)
  const [cameraAvailable, setCameraAvailable] = useState(false)
  const [error, setError] = useState('')
  const video = useRef<HTMLVideoElement>(null)
  const form = useRef<HTMLFormElement>(null)
  const input = useRef<HTMLInputElement>(null)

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

  return <section className="flex flex-col gap-3" aria-labelledby="check-in-heading">
    <h2 id="check-in-heading" className="text-xl font-semibold">{es ? 'Buscar con código de asistencia' : 'Find by check-in code'}</h2>
    <p>{es ? 'Escanea o introduce el código. Después verifica a la persona y confirma su asistencia.' : 'Scan or enter the code. Then verify the person and confirm attendance.'}</p>
    {cameraAvailable && <button type="button" className="min-h-11 w-fit rounded-md border border-input px-4" onClick={() => { setError(''); setActive(!active) }}>{active ? (es ? 'Detener cámara' : 'Stop camera') : (es ? 'Usar cámara' : 'Use camera')}</button>}
    {active && <video ref={video} className="w-full max-w-sm" playsInline muted aria-label={es ? 'Vista de la cámara' : 'Camera preview'} />}
    {error && <p role="alert">{error}</p>}
    <form ref={form} method="post" action={action} className="flex flex-col items-start gap-2">
      <input type="hidden" name="csrf" value={csrf} /><input type="hidden" name="intent" value="group-check-in-resolve" /><input type="hidden" name="booking_id" value={bookingId} /><input type="hidden" name="resource_id" value={resourceId} />
      <label htmlFor="check-in-code">{es ? 'Código de asistencia' : 'Check-in code'}</label>
      <input ref={input} id="check-in-code" name="code" required autoComplete="off" className="min-h-11 w-full rounded-md border border-input bg-background px-3 py-2" />
      <button type="submit" className="min-h-11 rounded-md border border-input px-4">{es ? 'Buscar reserva' : 'Find reservation'}</button>
    </form>
  </section>
}
