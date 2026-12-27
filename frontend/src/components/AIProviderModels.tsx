import { Alert } from './ui/alert'
import { Badge } from './ui/badge'
import { Button } from './ui/button'
import { Checkbox } from './ui/checkbox'
import { Dialog } from './ui/dialog'
import { Input } from './ui/input'
import { Select } from './ui/select'
import { panelVariants } from './ui/panel'
import { headingSectionClass } from '../lib/table-classes'
import { useLocale, createLabels } from '../lib/locale'
import { formatUSDPerMillionFromMicros } from '../lib/ai-settings'
import { ServerColumnSelector, visibleColumnPrefs, type ListColumnsState } from './ColumnSelector'
import {
  deleteAIProvider, deleteAIModel, loadAICatalog, loadAIModels, loadAIPrivacyReviews, loadAIProviders,
  saveAIPrivacyReview, saveAIProvider,
  setAIModelDefault, setAIModelEnabled,
  type AICatalogModel, type AICatalogQuery, type AICatalogView, type AIConnection, type AIModelView, type AIModelsView,
  type AIPrivacyReview, type AIProviderDraft, type AIProvidersView,
} from '../server/ai-management'
import { useEffect, useState } from 'react'

const LABELS = createLabels({
    providersTitle: 'Providers', modelsTitle: 'Models', connectProvider: 'Connect provider', addCustomModel: 'Add custom model',
    providerHelp: 'Connect provider accounts with encrypted workspace credentials. Only connected providers appear in Models.',
    modelsHelp: 'Enable models from connected providers and choose a workspace default. Model values come only from the synchronized catalog.',
    browseCatalog: 'Browse catalog', workspaceModels: 'Workspace models', noModels: 'No models enabled for this workspace yet.',
    provider: 'Provider', name: 'Connection name', apiKey: 'API key', keepKey: 'Leave blank to keep the saved key.',
    baseUrl: 'Base URL', endpoint: 'Endpoint', region: 'Region', deployment: 'Deployment', accessKey: 'Access key', secretKey: 'Secret key',
    save: 'Save', cancel: 'Cancel', delete: 'Remove', edit: 'Edit', remove: 'Remove', status: 'Status', actions: 'Actions',
    validated: 'Validated', neverValidated: 'Not validated', saveProvider: 'Save provider', removeProvider: 'Remove provider',
    removeProviderConfirm: 'Remove this provider connection? Workspace models for this provider will be disabled.',
    modelId: 'Model ID', displayName: 'Display name', maxInput: 'Max input tokens', inputPrice: 'Input price / 1M (USD)', outputPrice: 'Output price / 1M (USD)',
    inputPriceHint: 'Enter USD per million tokens, for example 2.50.', tools: 'Tools', vision: 'Vision', streaming: 'Streaming',
    structuredOutput: 'Structured output', reasoning: 'Reasoning', enable: 'Enabled', defaultBadge: 'Default', makeDefault: 'Make default',
    saveModel: 'Save model', customModelHint: 'Custom models are workspace-only and marked Unverified.', catalogSearch: 'Search catalog models',
    allProviders: 'All providers', connected: 'Connected', notConnected: 'Not connected', context: 'Context', price: 'Price',
    defaultLabel: 'Default', search: 'Search', nextPage: 'Next', previousPage: 'Previous', applyFilters: 'Apply filters',
    catalogUnavailable: 'Catalog unavailable — sync required.', lastSync: 'Last sync', stale: 'Stale', statusReady: 'Ready', statusStale: 'Stale',
    statusFailed: 'Failed', errorGeneric: 'The request failed. Try again.', loading: 'Loading…', providerConnected: 'Connected',
    providerInvalid: 'Invalid key', providerLimited: 'Limited permission', providerUnavailable: 'Provider unavailable', providerConfigured: 'Configured',
    providerUnverified: 'Unverified', enableRecommended: 'Enable recommended set', recommendedTitle: 'Enable recommended models?',
    recommendedBody: 'This enables the first complete catalog models for connected providers. You can change them afterward.',
    recommendedConfirm: 'Enable set', noConnectedProviders: 'Connect a provider before adding models.',
    catalogSynced: 'Catalog updated', unverified: 'Unverified', close: 'Close', priceIncomplete: 'Incomplete pricing',
    removeModelConfirm: 'Remove this model from the workspace allowlist?',
    privacyTitle: 'Data-protection review', privacyHelp: 'Connection status does not establish data protection. Before a model can be used, an owner reviews the actual account or project, endpoint, region, credential scope, model, enabled features, provider agreement, settings and subprocessors.',
    privacyRisk: 'Confirm routine abuse-monitoring logs and retained application state exclude workspace content except documented exceptions, and that provider training on workspace content is prohibited. Owner-reviewed is not independently verified; provider-side changes can go unnoticed before review expires after 30 days.',
    privacyAccount: 'Account or project (non-secret)', privacyEvidence: 'Evidence reference (HTTPS URL or document reference, no secrets)', privacyExceptions: 'Exceptions reference (optional, no secrets)',
    privacyRetentionConfirm: 'I reviewed that routine abuse-monitoring logs and retained application state exclude workspace content, subject to the documented exceptions.',
    privacyTrainingConfirm: 'I reviewed that provider training on workspace content is prohibited.',
    privacyReview: 'Review data protection', privacyUnreviewed: 'Unreviewed', privacyUnavailable: 'Status unavailable',
    privacyOwnerReviewed: 'Owner-reviewed', privacyExpired: 'Expired', privacyInvalid: 'Invalid — configuration changed',
    privacyExpiry: 'Expires', privacyReviewer: 'Reviewer', privacyReviewedAt: 'Reviewed', privacyScope: 'Covered configuration and evidence',
    privacyEvidenceRef: 'Evidence', privacyExceptionsRef: 'Exceptions', privacyNone: 'No enabled models for this workspace.',
    privacyLoadFailed: 'Unable to load data-protection reviews. Do not assume a provider is reviewed.',
    privacyModel: 'Model', privacyConnection: 'Connection', privacyWorkspaceCredential: 'Workspace credential',
    privacySave: 'Save owner review', privacyNoneAvailable: 'Not available',
  }, {
    providersTitle: 'Proveedores', modelsTitle: 'Modelos', connectProvider: 'Conectar proveedor', addCustomModel: 'Añadir modelo personalizado',
    providerHelp: 'Conecta cuentas de proveedores con credenciales cifradas del espacio. Solo los proveedores conectados aparecen en Modelos.',
    modelsHelp: 'Activa modelos de proveedores conectados y elige un predeterminado. Los valores vienen solo del catálogo sincronizado.',
    browseCatalog: 'Explorar catálogo', workspaceModels: 'Modelos del espacio', noModels: 'Aún no hay modelos activados en este espacio.',
    provider: 'Proveedor', name: 'Nombre de conexión', apiKey: 'Clave de API', keepKey: 'Déjala vacía para conservar la clave guardada.',
    baseUrl: 'URL base', endpoint: 'Endpoint', region: 'Región', deployment: 'Implementación', accessKey: 'Clave de acceso', secretKey: 'Clave secreta',
    save: 'Guardar', cancel: 'Cancelar', delete: 'Eliminar', edit: 'Editar', remove: 'Quitar', status: 'Estado', actions: 'Acciones',
    validated: 'Validada', neverValidated: 'Sin validar', saveProvider: 'Guardar proveedor', removeProvider: 'Quitar proveedor',
    removeProviderConfirm: '¿Quitar esta conexión de proveedor? Los modelos del espacio para este proveedor se desactivarán.',
    modelId: 'ID del modelo', displayName: 'Nombre visible', maxInput: 'Tokens máximos de entrada', inputPrice: 'Precio entrada / 1M (USD)', outputPrice: 'Precio salida / 1M (USD)',
    inputPriceHint: 'Introduce USD por millón de tokens, por ejemplo 2.50.', tools: 'Herramientas', vision: 'Visión', streaming: 'Streaming',
    structuredOutput: 'Salida estructurada', reasoning: 'Razonamiento', enable: 'Activado', defaultBadge: 'Predeterminado', makeDefault: 'Hacer predeterminado',
    saveModel: 'Guardar modelo', customModelHint: 'Los modelos personalizados solo existen en este espacio y se marcan como Sin verificar.', catalogSearch: 'Buscar modelos del catálogo',
    allProviders: 'Todos los proveedores', connected: 'Conectado', notConnected: 'No conectado', context: 'Contexto', price: 'Precio',
    defaultLabel: 'Predeterminado', search: 'Buscar', nextPage: 'Siguiente', previousPage: 'Anterior', applyFilters: 'Aplicar filtros',
    catalogUnavailable: 'Catálogo no disponible — sincronización necesaria.', lastSync: 'Última sincronización', stale: 'Desactualizado', statusReady: 'Listo', statusStale: 'Desactualizado',
    statusFailed: 'Error', errorGeneric: 'La solicitud falló. Inténtalo de nuevo.', loading: 'Cargando…', providerConnected: 'Conectado',
    providerInvalid: 'Clave inválida', providerLimited: 'Permisos limitados', providerUnavailable: 'Proveedor no disponible', providerConfigured: 'Configurado',
    providerUnverified: 'Sin verificar', enableRecommended: 'Activar conjunto recomendado', recommendedTitle: '¿Activar modelos recomendados?',
    recommendedBody: 'Esto activa los primeros modelos completos del catálogo para proveedores conectados. Puedes cambiarlos después.',
    recommendedConfirm: 'Activar conjunto', noConnectedProviders: 'Conecta un proveedor antes de añadir modelos.',
    catalogSynced: 'Catálogo actualizado', unverified: 'Sin verificar', close: 'Cerrar', priceIncomplete: 'Precios incompletos',
    removeModelConfirm: '¿Quitar este modelo de la lista del espacio?',
    privacyTitle: 'Revisión de protección de datos', privacyHelp: 'El estado de la conexión no demuestra protección de datos. Antes de usar un modelo, un propietario revisa la cuenta o proyecto real, endpoint, región, alcance de la credencial, modelo, funciones activadas, acuerdo, configuración y subprocesadores.',
    privacyRisk: 'Confirma que los registros rutinarios de abuso y el estado retenido excluyen el contenido del espacio salvo excepciones documentadas, y que se prohíbe el entrenamiento del proveedor con contenido del espacio. Revisado por el propietario no significa verificado independientemente; los cambios en el proveedor pueden pasar desapercibidos antes de vencer a los 30 días.',
    privacyAccount: 'Cuenta o proyecto (sin secretos)', privacyEvidence: 'Referencia de evidencia (URL HTTPS o referencia documental, sin secretos)', privacyExceptions: 'Referencia de excepciones (opcional, sin secretos)',
    privacyRetentionConfirm: 'Revisé que los registros rutinarios de abuso y el estado retenido excluyen el contenido del espacio, salvo las excepciones documentadas.',
    privacyTrainingConfirm: 'Revisé que se prohíbe el entrenamiento del proveedor con contenido del espacio.',
    privacyReview: 'Revisar protección de datos', privacyUnreviewed: 'Sin revisar', privacyUnavailable: 'Estado no disponible',
    privacyOwnerReviewed: 'Revisado por el propietario', privacyExpired: 'Vencido', privacyInvalid: 'No válido — la configuración cambió',
    privacyExpiry: 'Vence', privacyReviewer: 'Revisor', privacyReviewedAt: 'Revisado', privacyScope: 'Configuración y evidencia cubiertas',
    privacyEvidenceRef: 'Evidencia', privacyExceptionsRef: 'Excepciones', privacyNone: 'No hay modelos activados en este espacio.',
    privacyLoadFailed: 'No se pudieron cargar las revisiones de protección de datos. No supongas que el proveedor está revisado.',
    privacyModel: 'Modelo', privacyConnection: 'Conexión', privacyWorkspaceCredential: 'Credencial del espacio',
    privacySave: 'Guardar revisión del propietario', privacyNoneAvailable: 'No disponible',
})

function providerStatusVariant(status: string): 'success' | 'warning' | 'destructive' | 'secondary' {
  if (status === 'valid') return 'success'
  if (status === 'limited' || status === 'configured') return 'warning'
  if (status === 'invalid' || status === 'unavailable') return 'destructive'
  return 'secondary'
}

function privacyStatusVariant(status: string): 'success' | 'warning' | 'destructive' | 'secondary' {
  if (status === 'owner-reviewed') return 'success'
  if (status === 'expired' || status === 'invalid') return 'destructive'
  return 'warning'
}

function privacyStatusLabel(status: string, t: Record<string, string>): string {
  switch (status) {
    case 'owner-reviewed': return t.privacyOwnerReviewed
    case 'expired': return t.privacyExpired
    case 'invalid': return t.privacyInvalid
    case 'unreviewed': return t.privacyUnreviewed
    default: return t.privacyUnavailable
  }
}

function statusLabel(status: string, t: Record<string, string>): string {
  switch (status) {
    case 'valid': return t.providerConnected
    case 'invalid': return t.providerInvalid
    case 'limited': return t.providerLimited
    case 'unavailable': return t.providerUnavailable
    case 'configured': return t.providerConfigured
    default: return t.providerUnverified
  }
}

function traitList(model: { tools: boolean; vision: boolean; reasoningLevels: string[]; structuredOutput: boolean }): string[] {
  const result: string[] = []
  if (model.tools) result.push('Tools')
  if (model.vision) result.push('Vision')
  if (model.reasoningLevels.length > 0) result.push('Reasoning')
  if (model.structuredOutput) result.push('Structured')
  return result
}

function priceComplete(model: { maxInputTokens: number; inputPriceMicrosPerMillion: number; outputPriceMicrosPerMillion: number }): boolean {
  return model.maxInputTokens > 0 && model.inputPriceMicrosPerMillion > 0 && model.outputPriceMicrosPerMillion > 0
}

function emptyProviderForm(): Omit<AIProviderDraft, 'workspaceId' | 'csrf'> {
  return { provider: 'openai', name: '', apiKey: '', baseUrl: '', endpoint: '', region: '', deployment: '', accessKeyId: '', secretAccessKey: '' }
}

interface ProviderDraftLocal {
  id?: number
  provider: string
  name: string
  apiKey: string
  baseUrl: string
  endpoint: string
  region: string
  deployment: string
  accessKeyId: string
  secretAccessKey: string
}

export function AIProvidersPanel({ workspaceId, csrf, onChanged, initialPrivacyColumns = null }: { workspaceId: number; csrf: string; onChanged?: () => void; initialPrivacyColumns?: ListColumnsState | null }) {
  const locale = useLocale()
  const t = LABELS[locale] as Record<string, string>
  const [view, setView] = useState<AIProvidersView | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [dialogOpen, setDialogOpen] = useState(false)
  const [form, setForm] = useState<ProviderDraftLocal>(emptyProviderForm())
  const [saving, setSaving] = useState(false)
  const [removeTarget, setRemoveTarget] = useState<AIConnection | null>(null)
  const [reviews, setReviews] = useState<AIPrivacyReview[] | null>(null)
  const [privacyModels, setPrivacyModels] = useState<AIModelView[]>([])
  const [reviewTarget, setReviewTarget] = useState<{ provider: string; model: string; connectionId: number; label: string } | null>(null)
  const [reviewForm, setReviewForm] = useState({ account: '', evidenceReference: '', exceptions: '', retainedContentExcluded: false, trainingProhibited: false })
  const [privacyColumns, setPrivacyColumns] = useState<ListColumnsState | null>(initialPrivacyColumns)
  useEffect(() => { setPrivacyColumns(initialPrivacyColumns) }, [workspaceId, initialPrivacyColumns])
  const privacyColumnOptions = [
    { key: 'model', label: t.privacyModel },
    { key: 'connection', label: t.privacyConnection },
    { key: 'status', label: t.status },
    { key: 'expiry', label: t.privacyExpiry },
  ]
  const visiblePrivacyColumns = visibleColumnPrefs(privacyColumnOptions, privacyColumns, privacyColumns?.fixed ?? ['model'])

  async function refresh() {
    const [result, reviewResult, modelResult] = await Promise.all([
      loadAIProviders({ data: { workspaceId } }),
      loadAIPrivacyReviews({ data: { workspaceId } }),
      loadAIModels({ data: { workspaceId } }),
    ])
    if (result.status === 'ok') { setView(result.data); setError(null) } else { setError(t.errorGeneric) }
    setReviews(reviewResult.status === 'ok' ? reviewResult.data.reviews : null)
    setPrivacyModels(modelResult.status === 'ok' ? modelResult.data.models : [])
  }

  useEffect(() => { void refresh() }, [workspaceId])

  const definition = view?.definitions.find((item) => item.provider === form.provider)

  function openConnect(provider?: string) {
    setError(null)
    setForm({ ...emptyProviderForm(), provider: provider ?? 'openai' })
    setDialogOpen(true)
  }

  function openEdit(connection: AIConnection) {
    setError(null)
    setForm({
      id: connection.id, provider: connection.provider, name: connection.name, apiKey: '', baseUrl: connection.baseUrl ?? '',
      endpoint: connection.endpoint ?? '', region: connection.region ?? '', deployment: connection.deployment ?? '',
      accessKeyId: '', secretAccessKey: '',
    })
    setDialogOpen(true)
  }

  async function save() {
    if (saving) return
    setSaving(true); setError(null)
    try {
      const outcome = await saveAIProvider({ data: { workspaceId, csrf, ...form, name: form.name || definition?.name || form.provider } })
      if (outcome.status >= 200 && outcome.status < 300) {
        setDialogOpen(false)
        await refresh()
        onChanged?.()
      } else setError(outcome.problem?.detail ?? t.errorGeneric)
    } catch { setError(t.errorGeneric) } finally { setSaving(false) }
  }

  function activeConnection(provider: string): AIConnection | undefined {
    return [...(view?.connections ?? [])]
      .filter((connection) => connection.provider === provider && ['valid', 'limited', 'configured'].includes(connection.status))
      .sort((left, right) => left.id - right.id)[0]
  }

  function openReview(model: AIModelView) {
    const connection = activeConnection(model.provider)
    setError(null)
    setReviewForm({ account: '', evidenceReference: '', exceptions: '', retainedContentExcluded: false, trainingProhibited: false })
    setReviewTarget({
      provider: model.provider, model: model.model, connectionId: connection?.id ?? 0,
      label: connection ? `${connection.name} · ${model.displayName || model.model}` : `${t.privacyWorkspaceCredential} · ${model.displayName || model.model}`,
    })
  }

  async function saveReview() {
    if (!reviewTarget || saving || !reviewForm.retainedContentExcluded || !reviewForm.trainingProhibited) return
    setSaving(true); setError(null)
    try {
      const outcome = await saveAIPrivacyReview({
        data: {
          workspaceId, csrf, provider: reviewTarget.provider, model: reviewTarget.model, connectionId: reviewTarget.connectionId,
          account: reviewForm.account, evidenceReference: reviewForm.evidenceReference, exceptions: reviewForm.exceptions,
          retainedContentExcluded: reviewForm.retainedContentExcluded, trainingProhibited: reviewForm.trainingProhibited,
        },
      })
      if (outcome.status >= 200 && outcome.status < 300) {
        setReviewTarget(null)
        await refresh()
        onChanged?.()
      } else setError(outcome.problem?.detail ?? t.errorGeneric)
    } catch { setError(t.errorGeneric) } finally { setSaving(false) }
  }

  async function remove() {
    const target = removeTarget
    if (!target) return
    setRemoveTarget(null); setError(null)
    try {
      const outcome = await deleteAIProvider({ data: { workspaceId, csrf, connectionId: target.id, confirmed: true } })
      if (outcome.status >= 200 && outcome.status < 300) { await refresh(); onChanged?.() } else setError(outcome.problem?.detail ?? t.errorGeneric)
    } catch { setError(t.errorGeneric) }
  }

  return (
    <section className={panelVariants({ className: 'min-w-0' })} aria-labelledby="ai-providers-heading">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 id="ai-providers-heading" className={headingSectionClass}>{t.providersTitle}</h2>
          <p className="mt-1 max-w-2xl text-sm text-muted-foreground">{t.providerHelp}</p>
        </div>
        <Button type="button" className="min-h-11" onClick={() => openConnect()}>{t.connectProvider}</Button>
      </div>
      {error ? <Alert variant="destructive" role="alert" className="mt-3"><span>{error}</span></Alert> : null}
      {!view ? <p className="mt-4 text-sm text-muted-foreground">{t.loading}</p> : (
        <div className="mt-4 grid gap-3 md:grid-cols-2">
          {view.connections.length === 0 ? <p className="text-sm text-muted-foreground">{t.noConnectedProviders}</p> : null}
          {view.connections.map((connection) => (
            <article key={connection.id} className="min-w-0 rounded-lg border border-border bg-surface p-4">
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div className="min-w-0">
                  <h3 className="break-words font-semibold">{connection.providerName}</h3>
                  <p className="break-all text-xs text-muted-foreground">{connection.name}{connection.region ? ` · ${connection.region}` : ''}</p>
                </div>
                <Badge variant={providerStatusVariant(connection.status)}>{statusLabel(connection.status, t)}</Badge>
              </div>
              <p className="mt-2 break-words text-sm text-muted-foreground">{connection.statusDetail}</p>
              <p className="mt-1 text-xs text-muted-foreground">{connection.validatedAt ? `${t.validated}: ${connection.validatedAt}` : t.neverValidated}</p>
              <div className="mt-3 flex flex-wrap gap-2">
                <Button type="button" variant="outline" size="sm" className="min-h-11" onClick={() => openEdit(connection)}>{t.edit}</Button>
                <Button type="button" variant="destructive" size="sm" className="min-h-11" onClick={() => setRemoveTarget(connection)}>{t.remove}</Button>
              </div>
            </article>
          ))}
        </div>
      )}
      <section className="mt-5 min-w-0" aria-labelledby="ai-privacy-heading">
        <h3 id="ai-privacy-heading" className="font-semibold">{t.privacyTitle}</h3>
        <p className="mt-1 max-w-3xl text-sm text-muted-foreground">{t.privacyHelp}</p>
        <p className="mt-1 max-w-3xl text-xs text-muted-foreground">{t.privacyRisk}</p>
        {reviews === null ? <Alert variant="warning" role="status" className="mt-3"><span>{t.privacyLoadFailed}</span></Alert> : null}
        {privacyModels.filter((model) => model.enabled).length === 0 ? (
          <p className="mt-3 text-sm text-muted-foreground">{t.privacyNone}</p>
        ) : (
          <>
            {privacyColumns ? <div className="mt-3 flex flex-wrap items-center gap-2">
              <ServerColumnSelector
                workspaceId={workspaceId}
                listKey="ai.provider_privacy"
                csrf={csrf}
                columns={privacyColumns}
                options={privacyColumnOptions}
                fixedKeys={['model']}
                locale={locale}
                ariaLabel={`${locale === 'es' ? 'Columnas' : 'Columns'}: ${t.privacyTitle}`}
                panelId="ai-provider-privacy-columns"
                onColumnsChange={setPrivacyColumns}
              />
            </div> : null}
            <div className="mt-2 max-w-full overflow-x-auto">
              <table className="block w-full text-left text-sm md:table" aria-label={t.privacyTitle}>
                <thead className="hidden md:table-header-group">
                  <tr>
                    {visiblePrivacyColumns.map((column) => (
                      <th key={column.key} scope="col" className="px-3 py-3 font-semibold">{column.label}</th>
                    ))}
                    <th scope="col" className="px-3 py-3 font-semibold">{t.actions}</th>
                  </tr>
                </thead>
                <tbody className="block md:table-row-group">
                  {privacyModels.filter((model) => model.enabled).map((model) => {
                    const connection = activeConnection(model.provider)
                    const review = reviews?.find((item) => item.provider === model.provider && item.model === model.model)
                    const status = reviews === null ? 'unavailable' : review?.status ?? 'unreviewed'
                    const cells = {
                      model: (
                        <th key="model" scope="row" className="block font-medium md:table-cell md:px-3 md:py-3 md:align-top">
                          <span className="break-all">{model.displayName || model.model}</span>
                          <span className="mt-1 block break-all text-xs text-muted-foreground">{model.provider} · {model.model}</span>
                          {review ? (
                            <details className="mt-2 text-xs font-normal text-muted-foreground">
                              <summary className="cursor-pointer">{t.privacyScope}</summary>
                              <div className="mt-1 flex flex-col gap-1">
                                <span className="break-words">{t.privacyAccount}: {review.account}</span>
                                <span className="break-words">{t.privacyEvidenceRef}: <span className="break-all">{review.evidenceReference}</span></span>
                                {review.exceptions ? <span className="break-words">{t.privacyExceptionsRef}: <span className="break-all">{review.exceptions}</span></span> : null}
                                {review.features ? <span className="break-words">{review.features}</span> : null}
                                {review.endpoint || review.region ? <span className="break-words">{review.endpoint || ''}{review.endpoint && review.region ? ' · ' : ''}{review.region || ''}</span> : null}
                                <span className="break-words">{t.privacyReviewer}: {review.reviewerName || review.reviewerEmail || `#${review.reviewerUserId}`}</span>
                                <span className="break-words">{t.privacyReviewedAt}: {review.reviewedAt}</span>
                              </div>
                            </details>
                          ) : null}
                        </th>
                      ),
                      connection: (
                        <td key="connection" className="block py-1 md:table-cell md:px-3 md:py-3 md:align-top">
                          {connection ? connection.name : t.privacyWorkspaceCredential}
                          {connection ? <span className="mt-1 block"><Badge variant={providerStatusVariant(connection.status)}>{statusLabel(connection.status, t)}</Badge></span> : null}
                        </td>
                      ),
                      status: (
                        <td key="status" className="block py-1 md:table-cell md:px-3 md:py-3 md:align-top">
                          <Badge variant={privacyStatusVariant(status)}>{privacyStatusLabel(status, t)}</Badge>
                        </td>
                      ),
                      expiry: (
                        <td key="expiry" className="block py-1 text-xs md:table-cell md:px-3 md:py-3 md:align-top">{review?.expiresAt ?? '—'}</td>
                      ),
                    }
                    return (
                      <tr key={`${model.provider}:${model.model}`} className="mb-3 block rounded-lg border border-border bg-surface p-3 last:mb-0 md:mb-0 md:table-row md:rounded-none md:border-0 md:border-b md:border-border md:p-0">
                        {visiblePrivacyColumns.map((column) => cells[column.key as keyof typeof cells])}
                        <td className="block py-1 md:table-cell md:px-3 md:py-3 md:align-top">
                          <Button type="button" variant="outline" size="sm" className="min-h-11" disabled={!csrf || reviews === null} onClick={() => openReview(model)}>{t.privacyReview}</Button>
                        </td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
          </>
        )}
      </section>

      <div className="mt-5">
        <h3 className="font-semibold">{t.providersTitle}</h3>
        <div className="mt-2 flex flex-wrap gap-2">
          {view?.definitions.map((def) => (
            <Button key={def.provider} type="button" variant="outline" className="min-h-11" onClick={() => openConnect(def.provider)}>
              {def.name}
            </Button>
          ))}
        </div>
      </div>

      <Dialog surface="panel" open={dialogOpen} onClose={() => setDialogOpen(false)} title={form.id ? t.edit : t.connectProvider} closeLabel={t.close} size="md">
        <div className="flex flex-col gap-3">
          {!form.id ? (
            <div>
              <label htmlFor="ai-provider-type" className="block text-sm font-medium">{t.provider}</label>
              <Select
                id="ai-provider-type"
                value={form.provider}
                onValueChange={(value) => { if (typeof value === 'string') setForm((current) => ({ ...current, provider: value })) }}
                className="mt-1 min-h-11 w-full"
                items={(view?.definitions ?? []).map((def) => ({ value: def.provider, label: def.name }))}
              />
            </div>
          ) : null}
          <div>
            <label htmlFor="ai-provider-name" className="block text-sm font-medium">{t.name}</label>
            <Input id="ai-provider-name" value={form.name} onChange={(event) => setForm((current) => ({ ...current, name: event.target.value }))} className="mt-1 min-h-11 w-full" />
          </div>
          {definition?.requiresKey ? (
            <div>
              <label htmlFor="ai-provider-key" className="block text-sm font-medium">{t.apiKey}</label>
              {form.id ? <p className="mt-1 text-xs text-muted-foreground">{t.keepKey}</p> : null}
              <Input id="ai-provider-key" type="password" autoComplete="off" value={form.apiKey} onChange={(event) => setForm((current) => ({ ...current, apiKey: event.target.value }))} className="mt-1 min-h-11 w-full" />
            </div>
          ) : null}
          {definition?.requiresEndpoint || definition?.supportsBaseUrl ? (
            <div>
              <label htmlFor="ai-provider-base-url" className="block text-sm font-medium">{t.baseUrl}</label>
              <Input id="ai-provider-base-url" value={form.baseUrl} onChange={(event) => setForm((current) => ({ ...current, baseUrl: event.target.value }))} className="mt-1 min-h-11 w-full" />
            </div>
          ) : null}
          {definition?.requiresEndpoint ? (
            <div>
              <label htmlFor="ai-provider-endpoint" className="block text-sm font-medium">{t.endpoint}</label>
              <Input id="ai-provider-endpoint" value={form.endpoint} onChange={(event) => setForm((current) => ({ ...current, endpoint: event.target.value }))} className="mt-1 min-h-11 w-full" />
            </div>
          ) : null}
          {definition?.requiresRegion ? (
            <div>
              <label htmlFor="ai-provider-region" className="block text-sm font-medium">{t.region}</label>
              <Input id="ai-provider-region" value={form.region} onChange={(event) => setForm((current) => ({ ...current, region: event.target.value }))} className="mt-1 min-h-11 w-full" />
            </div>
          ) : null}
          {definition?.requiresDeployment ? (
            <div>
              <label htmlFor="ai-provider-deployment" className="block text-sm font-medium">{t.deployment}</label>
              <Input id="ai-provider-deployment" value={form.deployment} onChange={(event) => setForm((current) => ({ ...current, deployment: event.target.value }))} className="mt-1 min-h-11 w-full" />
            </div>
          ) : null}
          {definition?.requiresAccessKey ? (
            <>
              <div>
                <label htmlFor="ai-provider-access-key" className="block text-sm font-medium">{t.accessKey}</label>
                <Input id="ai-provider-access-key" value={form.accessKeyId} onChange={(event) => setForm((current) => ({ ...current, accessKeyId: event.target.value }))} className="mt-1 min-h-11 w-full" />
              </div>
              <div>
                <label htmlFor="ai-provider-secret-key" className="block text-sm font-medium">{t.secretKey}</label>
                {form.id ? <p className="mt-1 text-xs text-muted-foreground">{t.keepKey}</p> : null}
                <Input id="ai-provider-secret-key" type="password" autoComplete="off" value={form.secretAccessKey} onChange={(event) => setForm((current) => ({ ...current, secretAccessKey: event.target.value }))} className="mt-1 min-h-11 w-full" />
              </div>
            </>
          ) : null}
          {error ? <Alert variant="destructive" role="alert"><span>{error}</span></Alert> : null}
          <div className="flex flex-wrap justify-end gap-2">
            <Button type="button" variant="outline" className="min-h-11" onClick={() => setDialogOpen(false)}>{t.cancel}</Button>
            <Button type="button" className="min-h-11" disabled={saving || !csrf || !definition} onClick={() => void save()}>{t.saveProvider}</Button>
          </div>
        </div>
      </Dialog>

      <Dialog open={reviewTarget !== null} onClose={() => setReviewTarget(null)} title={t.privacyTitle} closeLabel={t.close} size="md">
        <div className="flex flex-col gap-3">
          <p className="text-sm">{t.privacyHelp}</p>
          <p className="text-sm">{t.privacyRisk}</p>
          {reviewTarget ? <p className="break-words text-sm font-medium">{reviewTarget.label}</p> : null}
          <div>
            <label htmlFor="privacy-account" className="block text-sm font-medium">{t.privacyAccount}</label>
            <Input id="privacy-account" value={reviewForm.account} onChange={(event) => setReviewForm((current) => ({ ...current, account: event.target.value }))} className="mt-1 min-h-11 w-full" />
          </div>
          <div>
            <label htmlFor="privacy-evidence" className="block text-sm font-medium">{t.privacyEvidence}</label>
            <Input id="privacy-evidence" value={reviewForm.evidenceReference} onChange={(event) => setReviewForm((current) => ({ ...current, evidenceReference: event.target.value }))} className="mt-1 min-h-11 w-full" />
          </div>
          <div>
            <label htmlFor="privacy-exceptions" className="block text-sm font-medium">{t.privacyExceptions}</label>
            <Input id="privacy-exceptions" value={reviewForm.exceptions} onChange={(event) => setReviewForm((current) => ({ ...current, exceptions: event.target.value }))} className="mt-1 min-h-11 w-full" />
          </div>
          <label className="flex items-start gap-2 text-sm">
            <input type="checkbox" checked={reviewForm.retainedContentExcluded} onChange={(event) => setReviewForm((current) => ({ ...current, retainedContentExcluded: event.target.checked }))} className="mt-1 h-4 w-4 shrink-0" />
            <span>{t.privacyRetentionConfirm}</span>
          </label>
          <label className="flex items-start gap-2 text-sm">
            <input type="checkbox" checked={reviewForm.trainingProhibited} onChange={(event) => setReviewForm((current) => ({ ...current, trainingProhibited: event.target.checked }))} className="mt-1 h-4 w-4 shrink-0" />
            <span>{t.privacyTrainingConfirm}</span>
          </label>
          {error ? <Alert variant="destructive" role="alert"><span>{error}</span></Alert> : null}
          <div className="flex flex-wrap justify-end gap-2">
            <Button type="button" variant="outline" className="min-h-11" onClick={() => setReviewTarget(null)}>{t.cancel}</Button>
            <Button type="button" className="min-h-11" disabled={saving || !csrf || !reviewForm.retainedContentExcluded || !reviewForm.trainingProhibited || !reviewForm.account.trim() || !reviewForm.evidenceReference.trim()} onClick={() => void saveReview()}>{t.privacySave}</Button>
          </div>
        </div>
      </Dialog>

      <Dialog open={removeTarget !== null} onClose={() => setRemoveTarget(null)} title={t.removeProvider} closeLabel={t.close} size="sm">
        <p>{t.removeProviderConfirm}</p>
        <div className="flex flex-wrap justify-end gap-2">
          <Button type="button" variant="outline" className="min-h-11" onClick={() => setRemoveTarget(null)}>{t.cancel}</Button>
          <Button type="button" variant="destructive" className="min-h-11" onClick={() => void remove()}>{t.removeProvider}</Button>
        </div>
      </Dialog>
    </section>
  )
}

export function AIModelsPanel({ workspaceId, csrf, onChanged, initialWorkspaceModelColumns = null, initialCatalogColumns = null }: { workspaceId: number; csrf: string; onChanged?: () => void; initialWorkspaceModelColumns?: ListColumnsState | null; initialCatalogColumns?: ListColumnsState | null }) {
  const locale = useLocale()
  const t = LABELS[locale] as Record<string, string>
  const [models, setModels] = useState<AIModelsView | null>(null)
  const [providers, setProviders] = useState<AIProvidersView | null>(null)
  const [catalog, setCatalog] = useState<AICatalogView | null>(null)
  const [catalogQuery, setCatalogQuery] = useState<AICatalogQuery>({ workspaceId, limit: 20 })
  const [error, setError] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)
  const [removeTarget, setRemoveTarget] = useState<AIModelView | null>(null)
  const [recommendedOpen, setRecommendedOpen] = useState(false)
  const [workspaceModelColumns, setWorkspaceModelColumns] = useState<ListColumnsState | null>(initialWorkspaceModelColumns)
  const [catalogColumns, setCatalogColumns] = useState<ListColumnsState | null>(initialCatalogColumns)
  useEffect(() => {
    setWorkspaceModelColumns(initialWorkspaceModelColumns)
    setCatalogColumns(initialCatalogColumns)
  }, [workspaceId, initialWorkspaceModelColumns, initialCatalogColumns])
  const workspaceModelColumnOptions = [
    { key: 'modelId', label: t.modelId },
    { key: 'provider', label: t.provider },
    { key: 'inputPrice', label: t.inputPrice },
    { key: 'enable', label: t.enable },
  ]
  const visibleWorkspaceModelColumns = visibleColumnPrefs(
    workspaceModelColumnOptions,
    workspaceModelColumns,
    workspaceModelColumns?.fixed ?? ['modelId'],
  )
  const catalogColumnOptions = [
    { key: 'modelId', label: t.modelId },
    { key: 'provider', label: t.provider },
    { key: 'context', label: t.context },
    { key: 'price', label: t.price },
  ]
  const visibleCatalogColumns = visibleColumnPrefs(catalogColumnOptions, catalogColumns, catalogColumns?.fixed ?? ['modelId'])

  async function refreshModels() {
    const [modelsResult, providersResult] = await Promise.all([
      loadAIModels({ data: { workspaceId } }), loadAIProviders({ data: { workspaceId } }),
    ])
    if (modelsResult.status === 'ok') setModels(modelsResult.data); else setError(t.errorGeneric)
    if (providersResult.status === 'ok') setProviders(providersResult.data)
  }

  async function refreshCatalog(query: AICatalogQuery = catalogQuery) {
    const result = await loadAICatalog({ data: query })
    if (result.status === 'ok') { setCatalog(result.data); setError(null) } else setError(t.errorGeneric)
  }

  useEffect(() => {
    void refreshModels()
    void refreshCatalog({ ...catalogQuery })
  }, [workspaceId])

  const connected = new Map((providers?.connections ?? []).filter((connection) => ['valid', 'limited', 'configured'].includes(connection.status)).map((connection) => [connection.provider, connection]))
  const connectedDefinitions = (providers?.definitions ?? []).filter((definition) => connected.has(definition.provider))
  const defaultProvider = models?.defaultProvider ?? ''
  const defaultModel = models?.defaultModel ?? ''

  async function setDefault(option: AIModelView) {
    setError(null)
    const outcome = await setAIModelDefault({ data: { workspaceId, csrf, provider: option.provider, model: option.model } })
    if (outcome.status >= 200 && outcome.status < 300) { await refreshModels(); onChanged?.() } else setError(outcome.problem?.detail ?? t.errorGeneric)
  }

  async function toggleEnabled(option: { provider: string; model: string }, enabled: boolean) {
    setError(null)
    const outcome = await setAIModelEnabled({ data: { workspaceId, csrf, provider: option.provider, model: option.model, enabled } })
    if (outcome.status >= 200 && outcome.status < 300) { await refreshModels(); await refreshCatalog(); onChanged?.() } else setError(outcome.problem?.detail ?? t.errorGeneric)
  }

  async function removeModel() {
    const target = removeTarget
    if (!target) return
    setRemoveTarget(null); setError(null)
    const outcome = await deleteAIModel({ data: { workspaceId, csrf, provider: target.provider, model: target.model } })
    if (outcome.status >= 200 && outcome.status < 300) { await refreshModels(); await refreshCatalog(); onChanged?.() } else setError(outcome.problem?.detail ?? t.errorGeneric)
  }

  function applyCatalogFilters() {
    const next = { ...catalogQuery, offset: 0 }
    const validProviders = new Set(connectedDefinitions.map((definition) => definition.provider))
    if (next.provider && !validProviders.has(next.provider)) next.provider = undefined
    setCatalogQuery(next)
    void refreshCatalog(next)
  }

  function pageCatalog(offset: number) {
    const next = { ...catalogQuery, offset }
    setCatalogQuery(next)
    void refreshCatalog(next)
  }

  async function enableRecommended() {
    setRecommendedOpen(false)
    if (!catalog || saving) return
    const picks = catalog.models.filter((model) => connected.has(model.provider) && model.contextLimit > 0 && model.inputPriceMicrosPerMillion > 0 && model.outputPriceMicrosPerMillion > 0).slice(0, 3)
    if (picks.length === 0) { setError(t.errorGeneric); return }
    setSaving(true); setError(null)
    try {
      for (const pick of picks) {
        const outcome = await setAIModelEnabled({ data: { workspaceId, csrf, provider: pick.provider, model: pick.model, enabled: true } })
        if (outcome.status < 200 || outcome.status >= 300) { setError(outcome.problem?.detail ?? t.errorGeneric); break }
      }
      await refreshModels(); await refreshCatalog(); onChanged?.()
    } finally { setSaving(false) }
  }

  const filteredCatalog = catalog?.models ?? []
  const catalogStatus = models?.catalog.status ?? 'failed'

  return (
    <div className="flex flex-col gap-4">
      <section className={panelVariants({ className: 'min-w-0' })} aria-labelledby="ai-models-panel-heading">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h2 id="ai-models-panel-heading" className={headingSectionClass}>{t.workspaceModels}</h2>
            <p className="mt-1 max-w-2xl text-sm text-muted-foreground">{t.modelsHelp}</p>
          </div>
          {connectedDefinitions.length > 0 && csrf && defaultModel === '' && filteredCatalog.length > 0 ? <Button type="button" variant="outline" className="min-h-11" disabled={saving} onClick={() => setRecommendedOpen(true)}>{t.enableRecommended}</Button> : null}
        </div>
        {error ? <Alert variant="destructive" role="alert" className="mt-3"><span>{error}</span></Alert> : null}
        {!providers ? <p className="mt-4 text-sm text-muted-foreground">{t.loading}</p> : connectedDefinitions.length === 0 ? (
          <Alert variant="warning" role="status" className="mt-4"><span>{t.noConnectedProviders}</span></Alert>
        ) : !models ? <p className="mt-4 text-sm text-muted-foreground">{t.loading}</p> : models.models.length === 0 ? (
          <p className="mt-4 text-sm text-muted-foreground">{t.noModels}</p>
        ) : (
          <>
            {workspaceModelColumns ? <div className="mt-4 flex flex-wrap items-center gap-2">
              <ServerColumnSelector
                workspaceId={workspaceId}
                listKey="ai.provider_models"
                csrf={csrf}
                columns={workspaceModelColumns}
                options={workspaceModelColumnOptions}
                fixedKeys={['modelId']}
                locale={locale}
                ariaLabel={`${locale === 'es' ? 'Columnas' : 'Columns'}: ${t.workspaceModels}`}
                panelId="ai-provider-models-columns"
                onColumnsChange={setWorkspaceModelColumns}
              />
            </div> : null}
            <div className="mt-2 max-w-full overflow-x-auto">
              <table className="block w-full text-left text-sm md:table" aria-label={t.workspaceModels}>
                <thead className="hidden md:table-header-group">
                  <tr>
                    {visibleWorkspaceModelColumns.map((column) => (
                      <th key={column.key} scope="col" className="px-3 py-3 font-semibold">{column.label}</th>
                    ))}
                    <th scope="col" className="px-3 py-3 font-semibold">{t.actions}</th>
                  </tr>
                </thead>
                <tbody className="block md:table-row-group">
                  {models.models.map((option) => {
                    const isDefault = option.provider === defaultProvider && option.model === defaultModel
                    const complete = priceComplete(option)
                    const cells = {
                      modelId: (
                        <th key="modelId" scope="row" className="block font-medium md:table-cell md:px-3 md:py-3 md:align-top">
                          <span className="break-all">{option.displayName || option.model}</span>
                          <span className="mt-1 block break-all text-xs text-muted-foreground">{option.model}</span>
                          <span className="mt-1 flex flex-wrap gap-1">
                            {isDefault ? <Badge variant="success">{t.defaultBadge}</Badge> : null}
                            {!complete ? <Badge variant="warning">{t.priceIncomplete}</Badge> : null}
                            {traitList(option).map((trait) => <Badge key={trait} variant="outline">{trait}</Badge>)}
                          </span>
                        </th>
                      ),
                      provider: (
                        <td key="provider" className="block py-1 md:table-cell md:px-3 md:py-3 md:align-top">{option.provider}</td>
                      ),
                      inputPrice: (
                        <td key="inputPrice" className="block py-1 text-xs md:table-cell md:px-3 md:py-3 md:align-top">
                          <span className="block">in {formatUSDPerMillionFromMicros(option.inputPriceMicrosPerMillion)}</span>
                          <span className="block">out {formatUSDPerMillionFromMicros(option.outputPriceMicrosPerMillion)}</span>
                        </td>
                      ),
                      enable: (
                        <td key="enable" className="block py-1 md:table-cell md:px-3 md:py-3 md:align-top">
                          <label htmlFor={`ai-model-enabled-${option.provider}-${option.model}`} className="flex min-h-11 items-center gap-2">
                            <Checkbox id={`ai-model-enabled-${option.provider}-${option.model}`} checked={option.enabled} onCheckedChange={(checked) => void toggleEnabled(option, checked === true)} />
                            <span className="text-xs text-muted-foreground">{option.enabled ? t.enable : t.notConnected}</span>
                          </label>
                        </td>
                      ),
                    }
                    return (
                      <tr key={`${option.provider}:${option.model}`} className="mb-3 block rounded-lg border border-border bg-surface p-3 last:mb-0 md:mb-0 md:table-row md:rounded-none md:border-0 md:border-b md:border-border md:p-0">
                        {visibleWorkspaceModelColumns.map((column) => cells[column.key as keyof typeof cells])}
                        <td className="block py-1 md:table-cell md:px-3 md:py-3 md:align-top">
                          <div className="flex flex-wrap gap-2">
                            {!isDefault && option.enabled ? <Button type="button" variant="outline" size="sm" className="min-h-11" onClick={() => void setDefault(option)}>{t.makeDefault}</Button> : null}
                            <Button type="button" variant="destructive" size="sm" className="min-h-11" onClick={() => setRemoveTarget(option)}>{t.remove}</Button>
                          </div>
                        </td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
          </>
        )}
      </section>

      {connectedDefinitions.length > 0 ? (
        <section className={panelVariants({ className: 'min-w-0' })} aria-labelledby="ai-catalog-heading">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div>
              <h2 id="ai-catalog-heading" className={headingSectionClass}>{t.browseCatalog}</h2>
              <p className="mt-1 text-sm text-muted-foreground">
                {catalogStatus === 'ready' ? t.statusReady : catalogStatus === 'stale' ? t.statusStale : t.statusFailed}
                {models?.catalog.lastSyncedAt ? ` · ${t.lastSync}: ${models.catalog.lastSyncedAt}` : ''}
              </p>
            </div>
            {catalog ? <Badge variant={catalog.status.stale ? 'warning' : 'success'}>{catalog.status.stale ? t.stale : t.statusReady}</Badge> : null}
          </div>
          {catalogStatus === 'failed' ? <Alert variant="warning" role="status" className="mt-3"><span>{t.catalogUnavailable}</span></Alert> : null}
          <form className="mt-4 grid gap-3 sm:grid-cols-2 lg:grid-cols-4" onSubmit={(event) => { event.preventDefault(); applyCatalogFilters() }}>
            <label className="min-w-0 text-sm">
              <span className="block font-medium">{t.search}</span>
              <Input value={catalogQuery.q ?? ''} onChange={(event) => setCatalogQuery((current) => ({ ...current, q: event.target.value }))} className="mt-1 min-h-11 w-full" />
            </label>
            <div className="min-w-0 text-sm">
              <label htmlFor="ai-catalog-provider" className="block font-medium">{t.provider}</label>
              <Select
                id="ai-catalog-provider"
                value={catalogQuery.provider ?? ''}
                onValueChange={(value) => { if (typeof value === 'string') setCatalogQuery((current) => ({ ...current, provider: value || undefined })) }}
                className="mt-1 min-h-11 w-full"
                items={[{ value: '', label: t.allProviders }, ...connectedDefinitions.map((def) => ({ value: def.provider, label: def.name }))]}
              />
            </div>
            <div className="min-w-0 text-sm">
              <label htmlFor="ai-catalog-sort" className="block font-medium">{t.price}</label>
              <Select
                id="ai-catalog-sort"
                value={catalogQuery.sort ?? ''}
                onValueChange={(value) => { if (typeof value === 'string') setCatalogQuery((current) => ({ ...current, sort: value || undefined })) }}
                className="mt-1 min-h-11 w-full"
                items={[{ value: '', label: t.defaultLabel }, { value: 'name', label: t.displayName }, { value: 'context', label: t.context }, { value: 'input_price', label: t.inputPrice }, { value: 'output_price', label: t.outputPrice }]}
              />
            </div>
            <div className="flex flex-wrap items-end gap-2 text-sm">
              <label className="flex min-h-11 items-center gap-2"><Checkbox checked={Boolean(catalogQuery.tools)} onCheckedChange={(checked) => setCatalogQuery((current) => ({ ...current, tools: checked === true }))} />{t.tools}</label>
              <label className="flex min-h-11 items-center gap-2"><Checkbox checked={Boolean(catalogQuery.vision)} onCheckedChange={(checked) => setCatalogQuery((current) => ({ ...current, vision: checked === true }))} />{t.vision}</label>
              <label className="flex min-h-11 items-center gap-2"><Checkbox checked={Boolean(catalogQuery.reasoning)} onCheckedChange={(checked) => setCatalogQuery((current) => ({ ...current, reasoning: checked === true }))} />{t.reasoning}</label>
              <Button type="submit" className="min-h-11">{t.applyFilters}</Button>
            </div>
          </form>
          {!catalog ? <p className="mt-4 text-sm text-muted-foreground">{t.loading}</p> : (
            <>
              <p className="mt-3 text-xs text-muted-foreground">{catalog.total} models · snapshot {catalog.snapshotId}</p>
              {catalogColumns ? <div className="mt-2 flex flex-wrap items-center gap-2">
                <ServerColumnSelector
                  workspaceId={workspaceId}
                  listKey="ai.provider_catalog"
                  csrf={csrf}
                  columns={catalogColumns}
                  options={catalogColumnOptions}
                  fixedKeys={['modelId']}
                  locale={locale}
                  ariaLabel={`${locale === 'es' ? 'Columnas' : 'Columns'}: ${t.browseCatalog}`}
                  panelId="ai-provider-catalog-columns"
                  onColumnsChange={setCatalogColumns}
                />
              </div> : null}
              <div className="mt-2 max-w-full overflow-x-auto">
                <table className="block w-full text-left text-sm md:table" aria-label={t.browseCatalog}>
                  <thead className="hidden md:table-header-group">
                    <tr>
                      {visibleCatalogColumns.map((column) => (
                        <th key={column.key} scope="col" className="px-3 py-3 font-semibold">{column.label}</th>
                      ))}
                      <th scope="col" className="px-3 py-3 font-semibold">{t.actions}</th>
                    </tr>
                  </thead>
                  <tbody className="block md:table-row-group">
                    {filteredCatalog.map((model) => {
                      const isConnected = connected.has(model.provider)
                      const complete = model.contextLimit > 0 && model.inputPriceMicrosPerMillion > 0 && model.outputPriceMicrosPerMillion > 0
                      const enabled = models?.models.some((item) => item.provider === model.provider && item.model === model.model && item.enabled)
                      const cells = {
                        modelId: (
                          <th key="modelId" scope="row" className="block font-medium md:table-cell md:px-3 md:py-3 md:align-top">
                            <span className="break-all">{model.displayName || model.model}</span>
                            <span className="mt-1 block break-all text-xs text-muted-foreground">{model.model}</span>
                            <span className="mt-1 flex flex-wrap gap-1">
                              {!complete ? <Badge variant="warning">{t.priceIncomplete}</Badge> : null}
                              {traitList(model).map((trait) => <Badge key={trait} variant="outline">{trait}</Badge>)}
                            </span>
                          </th>
                        ),
                        provider: (
                          <td key="provider" className="block py-1 md:table-cell md:px-3 md:py-3 md:align-top">{model.provider}</td>
                        ),
                        context: (
                          <td key="context" className="block py-1 text-xs md:table-cell md:px-3 md:py-3 md:align-top">{model.contextLimit > 0 ? model.contextLimit.toLocaleString() : '—'}</td>
                        ),
                        price: (
                          <td key="price" className="block py-1 text-xs md:table-cell md:px-3 md:py-3 md:align-top">
                            <span className="block">in {formatUSDPerMillionFromMicros(model.inputPriceMicrosPerMillion)}</span>
                            <span className="block">out {formatUSDPerMillionFromMicros(model.outputPriceMicrosPerMillion)}</span>
                          </td>
                        ),
                      }
                      return (
                        <tr key={`${model.provider}:${model.model}`} className="mb-3 block rounded-lg border border-border p-3 last:mb-0 md:mb-0 md:table-row md:rounded-none md:border-0 md:border-b md:border-border md:p-0">
                          {visibleCatalogColumns.map((column) => cells[column.key as keyof typeof cells])}
                          <td className="block py-1 md:table-cell md:px-3 md:py-3 md:align-top">
                            {enabled ? (
                              <Button type="button" variant="outline" size="sm" className="min-h-11" disabled={saving} onClick={() => void toggleEnabled(model, false)}>{t.remove}</Button>
                            ) : (
                              <Button type="button" variant="outline" size="sm" className="min-h-11" disabled={!isConnected || !complete || saving} onClick={() => void toggleEnabled(model, true)}>{t.save}</Button>
                            )}
                          </td>
                        </tr>
                      )
                    })}
                  </tbody>
                </table>
              </div>
              <div className="mt-3 flex flex-wrap items-center justify-between gap-2">
                <Button type="button" variant="outline" className="min-h-11" disabled={(catalogQuery.offset ?? 0) <= 0} onClick={() => pageCatalog(Math.max(0, (catalogQuery.offset ?? 0) - (catalogQuery.limit ?? 20)))}>{t.previousPage}</Button>
                <Button type="button" variant="outline" className="min-h-11" disabled={!catalog.nextOffset} onClick={() => pageCatalog(catalog.nextOffset ?? 0)}>{t.nextPage}</Button>
              </div>
            </>
          )}
        </section>
      ) : null}

      <Dialog open={removeTarget !== null} onClose={() => setRemoveTarget(null)} title={t.remove} closeLabel={t.close} size="sm">
        <p>{t.removeModelConfirm}</p>
        <div className="flex flex-wrap justify-end gap-2">
          <Button type="button" variant="outline" className="min-h-11" onClick={() => setRemoveTarget(null)}>{t.cancel}</Button>
          <Button type="button" variant="destructive" className="min-h-11" onClick={() => void removeModel()}>{t.remove}</Button>
        </div>
      </Dialog>

      <Dialog surface="panel" open={recommendedOpen} onClose={() => setRecommendedOpen(false)} title={t.recommendedTitle} closeLabel={t.close} size="sm">
        <p>{t.recommendedBody}</p>
        <div className="flex flex-wrap justify-end gap-2">
          <Button type="button" variant="outline" className="min-h-11" onClick={() => setRecommendedOpen(false)}>{t.cancel}</Button>
          <Button type="button" className="min-h-11" onClick={() => void enableRecommended()}>{t.recommendedConfirm}</Button>
        </div>
      </Dialog>
    </div>
  )
}

