import type { ReactNode } from 'react'

export type FinanceEvidenceFile = { id?: string; originalName?: string; detectedMime?: string | null; size?: number }

type Heading = 'h2' | 'h3' | 'none'

type Props = {
  workspaceId: string
  locale: string
  reference?: string
  referenceLabel?: string
  evidenceFileId?: string
  evidenceAvailable?: boolean
  file?: FinanceEvidenceFile
  heading?: Heading
}

export function FinanceEvidence({ workspaceId, locale, reference, referenceLabel, evidenceFileId, evidenceAvailable, file, heading = 'h2' }: Props) {
  const t = (en: string, es: string) => locale === 'es' ? es : en
  const HeadingTag = heading === 'none' ? null : heading
  const headingClass = heading === 'h2' ? 'text-xl font-semibold' : 'font-semibold'
  const title = t('Supporting evidence', 'Respaldo documental')
  const referenceText = reference?.trim()
  const fileHref = evidenceFileId ? `/workspaces/${encodeURIComponent(workspaceId)}/files/${encodeURIComponent(evidenceFileId)}` : ''
  let content: ReactNode
  if (evidenceAvailable === false) {
    content = <p role="status">{t('The linked evidence file is no longer available. Your access may have been revoked; financial history is unchanged.', 'El archivo de evidencia vinculado ya no está disponible. Es posible que tu acceso haya sido revocado; el historial financiero no cambia.')}</p>
  } else if (fileHref) {
    content = <p><a className="underline underline-offset-2" href={fileHref}>{t('View supporting document', 'Ver documento de respaldo')}</a>{file?.originalName ? <> · {file.originalName}</> : null}{typeof file?.size === 'number' ? <> · {file.size} bytes</> : null}</p>
  } else {
    content = <p>{t('No supporting document is linked.', 'No hay documento de respaldo vinculado.')}</p>
  }
  return <section className="space-y-2" aria-label={heading === 'none' ? title : undefined}>
    {HeadingTag && <HeadingTag className={headingClass}>{title}</HeadingTag>}
    {content}
    {referenceText ? <p><span className="font-medium">{referenceLabel ?? t('Support reference', 'Referencia de respaldo')}:</span> {referenceText}</p> : null}
    {referenceText ? <p>{t('A text reference does not verify the original document.', 'Una referencia de texto no verifica el documento original.')}</p> : null}
  </section>
}
