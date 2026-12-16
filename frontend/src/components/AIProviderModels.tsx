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
import { formatUSDPerMillionFromMicros, parseUSDPerMillionToMicros } from '../lib/ai-settings'
import {
  deleteAIProvider, deleteAIModel, loadAICatalog, loadAIModels, loadAIProviders, saveAIProvider, saveAIModel,
  setAIModelDefault, setAIModelEnabled,
  type AICatalogModel, type AICatalogQuery, type AICatalogView, type AIConnection, type AIModelDraft, type AIModelView, type AIModelsView,
  type AIProviderDraft, type AIProvidersView,
} from '../server/ai-management'
import { useEffect, useState } from 'react'

const LABELS = createLabels({
    providersTitle: 'Providers', modelsTitle: 'Models', connectProvider: 'Connect provider', addCustomModel: 'Add custom model',
    providerHelp: 'Connect provider accounts with encrypted workspace credentials. Model metadata and pricing come from the synchronized catalog.',
    modelsHelp: 'Enable catalog models for this workspace, choose a workspace default, and override pricing or limits only when needed.',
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
  }, {
    providersTitle: 'Proveedores', modelsTitle: 'Modelos', connectProvider: 'Conectar proveedor', addCustomModel: 'Añadir modelo personalizado',
    providerHelp: 'Conecta cuentas de proveedores con credenciales cifradas del espacio. Los metadatos y precios de modelos vienen del catálogo sincronizado.',
    modelsHelp: 'Activa modelos del catálogo para este espacio, elige un modelo predeterminado y sobrescribe precios o límites solo cuando sea necesario.',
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
})

function providerStatusVariant(status: string): 'success' | 'warning' | 'destructive' | 'secondary' {
  if (status === 'valid') return 'success'
  if (status === 'limited' || status === 'configured') return 'warning'
  if (status === 'invalid' || status === 'unavailable') return 'destructive'
  return 'secondary'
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

export function AIProvidersPanel({ workspaceId, csrf, onChanged }: { workspaceId: number; csrf: string; onChanged?: () => void }) {
  const locale = useLocale()
  const t = LABELS[locale] as Record<string, string>
  const [view, setView] = useState<AIProvidersView | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [dialogOpen, setDialogOpen] = useState(false)
  const [form, setForm] = useState<ProviderDraftLocal>(emptyProviderForm())
  const [saving, setSaving] = useState(false)
  const [removeTarget, setRemoveTarget] = useState<AIConnection | null>(null)

  async function refresh() {
    const result = await loadAIProviders({ data: { workspaceId } })
    if (result.status === 'ok') { setView(result.data); setError(null) } else { setError(t.errorGeneric) }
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
          <p className="mt-1 max-w-2xl text-sm opacity-80">{t.providerHelp}</p>
        </div>
        <Button type="button" className="min-h-11" onClick={() => openConnect()}>{t.connectProvider}</Button>
      </div>
      {error ? <Alert variant="destructive" role="alert" className="mt-3"><span>{error}</span></Alert> : null}
      {!view ? <p className="mt-4 text-sm opacity-80">{t.loading}</p> : (
        <div className="mt-4 grid gap-3 md:grid-cols-2">
          {view.connections.length === 0 ? <p className="text-sm opacity-80">{t.noConnectedProviders}</p> : null}
          {view.connections.map((connection) => (
            <article key={connection.id} className="min-w-0 rounded-lg border border-border bg-surface p-4">
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div className="min-w-0">
                  <h3 className="break-words font-semibold">{connection.providerName}</h3>
                  <p className="break-all text-xs opacity-70">{connection.name}{connection.region ? ` · ${connection.region}` : ''}</p>
                </div>
                <Badge variant={providerStatusVariant(connection.status)}>{statusLabel(connection.status, t)}</Badge>
              </div>
              <p className="mt-2 break-words text-sm opacity-80">{connection.statusDetail}</p>
              <p className="mt-1 text-xs opacity-70">{connection.validatedAt ? `${t.validated}: ${connection.validatedAt}` : t.neverValidated}</p>
              <div className="mt-3 flex flex-wrap gap-2">
                <Button type="button" variant="outline" size="sm" className="min-h-11" onClick={() => openEdit(connection)}>{t.edit}</Button>
                <Button type="button" variant="destructive" size="sm" className="min-h-11" onClick={() => setRemoveTarget(connection)}>{t.remove}</Button>
              </div>
            </article>
          ))}
        </div>
      )}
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

      <Dialog open={dialogOpen} onClose={() => setDialogOpen(false)} title={form.id ? t.edit : t.connectProvider} closeLabel={t.close} size="md">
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
              {form.id ? <p className="mt-1 text-xs opacity-70">{t.keepKey}</p> : null}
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
                {form.id ? <p className="mt-1 text-xs opacity-70">{t.keepKey}</p> : null}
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

interface ModelDraftLocal {
  provider: string
  model: string
  displayName: string
  reasoningLevels: string[]
  maxInputTokens: string
  inputPrice: string
  outputPrice: string
  tools: boolean
  vision: boolean
  streaming: boolean
  structuredOutput: boolean
  enabled: boolean
  source: string
  verified: boolean
  isCustom: boolean
}

function emptyModelDraft(provider: string): ModelDraftLocal {
  return {
    provider, model: '', displayName: '', reasoningLevels: [], maxInputTokens: '', inputPrice: '', outputPrice: '',
    tools: false, vision: false, streaming: true, structuredOutput: false, enabled: true, source: 'custom', verified: false, isCustom: true,
  }
}

function modelDraftFromView(option: AIModelView): ModelDraftLocal {
  return {
    provider: option.provider, model: option.model, displayName: option.displayName ?? option.model,
    reasoningLevels: [...option.reasoningLevels], maxInputTokens: option.maxInputTokens > 0 ? String(option.maxInputTokens) : '',
    inputPrice: formatUSDPerMillionFromMicros(option.inputPriceMicrosPerMillion), outputPrice: formatUSDPerMillionFromMicros(option.outputPriceMicrosPerMillion),
    tools: option.tools, vision: option.vision, streaming: option.streaming, structuredOutput: option.structuredOutput,
    enabled: option.enabled, source: option.source ?? 'catalog', verified: option.verified, isCustom: false,
  }
}

function modelDraftFromCatalog(model: AICatalogModel): ModelDraftLocal {
  return {
    provider: model.provider, model: model.model, displayName: model.displayName || model.model,
    reasoningLevels: [...model.reasoningLevels], maxInputTokens: model.contextLimit > 0 ? String(model.contextLimit) : '',
    inputPrice: formatUSDPerMillionFromMicros(model.inputPriceMicrosPerMillion), outputPrice: formatUSDPerMillionFromMicros(model.outputPriceMicrosPerMillion),
    tools: model.tools, vision: model.vision, streaming: model.streaming, structuredOutput: model.structuredOutput,
    enabled: true, source: 'catalog', verified: true, isCustom: false,
  }
}

function toModelInput(draft: ModelDraftLocal): Omit<AIModelDraft, 'workspaceId' | 'csrf'> {
  return {
    provider: draft.provider, model: draft.model.trim(), displayName: draft.displayName.trim() || draft.model.trim(),
    reasoningLevels: draft.reasoningLevels, maxInputTokens: Number.parseInt(draft.maxInputTokens, 10) || 0,
    inputPriceMicrosPerMillion: parseUSDPerMillionToMicros(draft.inputPrice) ?? 0,
    outputPriceMicrosPerMillion: parseUSDPerMillionToMicros(draft.outputPrice) ?? 0,
    tools: draft.tools, vision: draft.vision, streaming: draft.streaming, structuredOutput: draft.structuredOutput,
    source: draft.source, verified: draft.verified, enabled: draft.enabled, makeDefault: false,
  }
}

export function AIModelsPanel({ workspaceId, csrf, onChanged }: { workspaceId: number; csrf: string; onChanged?: () => void }) {
  const locale = useLocale()
  const t = LABELS[locale] as Record<string, string>
  const [models, setModels] = useState<AIModelsView | null>(null)
  const [providers, setProviders] = useState<AIProvidersView | null>(null)
  const [catalog, setCatalog] = useState<AICatalogView | null>(null)
  const [catalogQuery, setCatalogQuery] = useState<AICatalogQuery>({ workspaceId, limit: 20 })
  const [error, setError] = useState<string | null>(null)
  const [dialogOpen, setDialogOpen] = useState(false)
  const [draft, setDraft] = useState<ModelDraftLocal>(emptyModelDraft('openai'))
  const [saving, setSaving] = useState(false)
  const [removeTarget, setRemoveTarget] = useState<AIModelView | null>(null)
  const [recommendedOpen, setRecommendedOpen] = useState(false)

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

  const connected = new Map((providers?.connections ?? []).map((connection) => [connection.provider, connection]))
  const connectedDefinitions = (providers?.definitions ?? []).filter((definition) => connected.has(definition.provider))
  const defaultProvider = models?.defaultProvider ?? ''
  const defaultModel = models?.defaultModel ?? ''

  function updateDraft(patch: Partial<ModelDraftLocal>) { setDraft((current) => ({ ...current, ...patch })) }

  function openCatalogModel(model: AICatalogModel) {
    if (!connected.has(model.provider)) return
    setError(null)
    setDraft(modelDraftFromCatalog(model))
    setDialogOpen(true)
  }

  function openCustom() {
    setError(null)
    setDraft(emptyModelDraft(connectedDefinitions[0]?.provider ?? 'openai'))
    setDialogOpen(true)
  }

  function openEdit(option: AIModelView) {
    setError(null)
    setDraft(modelDraftFromView(option))
    setDialogOpen(true)
  }

  async function saveDraft() {
    if (saving) return
    setSaving(true); setError(null)
    try {
      const outcome = await saveAIModel({ data: { workspaceId, csrf, ...toModelInput(draft) } })
      if (outcome.status >= 200 && outcome.status < 300) {
        setDialogOpen(false)
        await refreshModels(); await refreshCatalog(); onChanged?.()
      } else setError(outcome.problem?.detail ?? t.errorGeneric)
    } catch { setError(t.errorGeneric) } finally { setSaving(false) }
  }

  async function setDefault(option: AIModelView) {
    setError(null)
    const outcome = await setAIModelDefault({ data: { workspaceId, csrf, provider: option.provider, model: option.model } })
    if (outcome.status >= 200 && outcome.status < 300) { await refreshModels(); await refreshCatalog(); onChanged?.() } else setError(outcome.problem?.detail ?? t.errorGeneric)
  }

  async function toggleEnabled(option: AIModelView, enabled: boolean) {
    setError(null)
    const outcome = await setAIModelEnabled({ data: { workspaceId, csrf, provider: option.provider, model: option.model, enabled } })
    if (outcome.status >= 200 && outcome.status < 300) { await refreshModels(); onChanged?.() } else setError(outcome.problem?.detail ?? t.errorGeneric)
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
        const outcome = await saveAIModel({ data: { workspaceId, csrf, ...toModelInput(modelDraftFromCatalog(pick)), source: 'catalog', verified: true, enabled: true } })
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
            <p className="mt-1 max-w-2xl text-sm opacity-80">{t.modelsHelp}</p>
          </div>
          <div className="flex flex-wrap gap-2">
            {csrf && defaultModel === '' && filteredCatalog.length > 0 ? <Button type="button" variant="outline" className="min-h-11" disabled={saving} onClick={() => setRecommendedOpen(true)}>{t.enableRecommended}</Button> : null}
            <Button type="button" variant="outline" className="min-h-11" disabled={connectedDefinitions.length === 0} onClick={openCustom}>{t.addCustomModel}</Button>
          </div>
        </div>
        {error ? <Alert variant="destructive" role="alert" className="mt-3"><span>{error}</span></Alert> : null}
        {!models ? <p className="mt-4 text-sm opacity-80">{t.loading}</p> : models.models.length === 0 ? (
          <p className="mt-4 text-sm opacity-80">{t.noModels}</p>
        ) : (
          <div className="mt-4 max-w-full overflow-x-auto">
            <table className="block w-full text-left text-sm md:table" aria-label={t.workspaceModels}>
              <thead className="hidden md:table-header-group">
                <tr>
                  <th scope="col" className="px-3 py-3 font-semibold">{t.modelId}</th>
                  <th scope="col" className="px-3 py-3 font-semibold">{t.provider}</th>
                  <th scope="col" className="px-3 py-3 font-semibold">{t.inputPrice}</th>
                  <th scope="col" className="px-3 py-3 font-semibold">{t.enable}</th>
                  <th scope="col" className="px-3 py-3 font-semibold">{t.actions}</th>
                </tr>
              </thead>
              <tbody className="block md:table-row-group">
                {models.models.map((option) => {
                  const isDefault = option.provider === defaultProvider && option.model === defaultModel
                  const complete = priceComplete(option)
                  return (
                    <tr key={`${option.provider}:${option.model}`} className="mb-3 block rounded-lg border border-border bg-surface p-3 last:mb-0 md:mb-0 md:table-row md:rounded-none md:border-0 md:border-b md:border-border md:p-0">
                      <th scope="row" className="block font-medium md:table-cell md:px-3 md:py-3 md:align-top">
                        <span className="break-all">{option.displayName || option.model}</span>
                        <span className="mt-1 block break-all text-xs opacity-70">{option.model}</span>
                        <span className="mt-1 flex flex-wrap gap-1">
                          {isDefault ? <Badge variant="success">{t.defaultBadge}</Badge> : null}
                          {!option.verified ? <Badge variant="warning">{t.unverified}</Badge> : null}
                          {!complete ? <Badge variant="warning">{t.priceIncomplete}</Badge> : null}
                          {traitList(option).map((trait) => <Badge key={trait} variant="outline">{trait}</Badge>)}
                        </span>
                      </th>
                      <td className="block py-1 md:table-cell md:px-3 md:py-3 md:align-top">{option.provider}</td>
                      <td className="block py-1 text-xs md:table-cell md:px-3 md:py-3 md:align-top">
                        <span className="block">in {formatUSDPerMillionFromMicros(option.inputPriceMicrosPerMillion)}</span>
                        <span className="block">out {formatUSDPerMillionFromMicros(option.outputPriceMicrosPerMillion)}</span>
                      </td>
                      <td className="block py-1 md:table-cell md:px-3 md:py-3 md:align-top">
                        <label htmlFor={`ai-model-enabled-${option.provider}-${option.model}`} className="flex min-h-11 items-center gap-2">
                          <Checkbox id={`ai-model-enabled-${option.provider}-${option.model}`} checked={option.enabled} onCheckedChange={(checked) => void toggleEnabled(option, checked === true)} />
                          <span className="text-xs opacity-80">{option.enabled ? t.enable : t.notConnected}</span>
                        </label>
                      </td>
                      <td className="block py-1 md:table-cell md:px-3 md:py-3 md:align-top">
                        <div className="flex flex-wrap gap-2">
                          {!isDefault && option.enabled ? <Button type="button" variant="outline" size="sm" className="min-h-11" onClick={() => void setDefault(option)}>{t.makeDefault}</Button> : null}
                          <Button type="button" variant="outline" size="sm" className="min-h-11" onClick={() => openEdit(option)}>{t.edit}</Button>
                          <Button type="button" variant="destructive" size="sm" className="min-h-11" onClick={() => setRemoveTarget(option)}>{t.remove}</Button>
                        </div>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
      </section>

      <section className={panelVariants({ className: 'min-w-0' })} aria-labelledby="ai-catalog-heading">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h2 id="ai-catalog-heading" className={headingSectionClass}>{t.browseCatalog}</h2>
            <p className="mt-1 text-sm opacity-80">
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
              items={[{ value: '', label: t.allProviders }, ...(providers?.definitions ?? []).map((def) => ({ value: def.provider, label: def.name }))]}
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
        {!catalog ? <p className="mt-4 text-sm opacity-80">{t.loading}</p> : (
          <>
            <p className="mt-3 text-xs opacity-70">{catalog.total} models · snapshot {catalog.snapshotId}</p>
            <div className="mt-2 max-w-full overflow-x-auto">
              <table className="block w-full text-left text-sm md:table" aria-label={t.browseCatalog}>
                <thead className="hidden md:table-header-group">
                  <tr>
                    <th scope="col" className="px-3 py-3 font-semibold">{t.modelId}</th>
                    <th scope="col" className="px-3 py-3 font-semibold">{t.provider}</th>
                    <th scope="col" className="px-3 py-3 font-semibold">{t.context}</th>
                    <th scope="col" className="px-3 py-3 font-semibold">{t.price}</th>
                    <th scope="col" className="px-3 py-3 font-semibold">{t.actions}</th>
                  </tr>
                </thead>
                <tbody className="block md:table-row-group">
                  {filteredCatalog.map((model) => {
                    const isConnected = connected.has(model.provider)
                    const complete = model.contextLimit > 0 && model.inputPriceMicrosPerMillion > 0 && model.outputPriceMicrosPerMillion > 0
                    return (
                      <tr key={`${model.provider}:${model.model}`} className="mb-3 block rounded-lg border border-border p-3 last:mb-0 md:mb-0 md:table-row md:rounded-none md:border-0 md:border-b md:border-border md:p-0">
                        <th scope="row" className="block font-medium md:table-cell md:px-3 md:py-3 md:align-top">
                          <span className="break-all">{model.displayName || model.model}</span>
                          <span className="mt-1 block break-all text-xs opacity-70">{model.model}</span>
                          <span className="mt-1 flex flex-wrap gap-1">
                            {!complete ? <Badge variant="warning">{t.priceIncomplete}</Badge> : null}
                            {traitList(model).map((trait) => <Badge key={trait} variant="outline">{trait}</Badge>)}
                          </span>
                        </th>
                        <td className="block py-1 md:table-cell md:px-3 md:py-3 md:align-top">
                          {model.provider}
                          {!isConnected ? <span className="mt-1 block text-xs opacity-70">{t.notConnected}</span> : null}
                        </td>
                        <td className="block py-1 text-xs md:table-cell md:px-3 md:py-3 md:align-top">{model.contextLimit > 0 ? model.contextLimit.toLocaleString() : '—'}</td>
                        <td className="block py-1 text-xs md:table-cell md:px-3 md:py-3 md:align-top">
                          <span className="block">in {formatUSDPerMillionFromMicros(model.inputPriceMicrosPerMillion)}</span>
                          <span className="block">out {formatUSDPerMillionFromMicros(model.outputPriceMicrosPerMillion)}</span>
                        </td>
                        <td className="block py-1 md:table-cell md:px-3 md:py-3 md:align-top">
                          <Button type="button" variant="outline" size="sm" className="min-h-11" disabled={!isConnected || saving} onClick={() => openCatalogModel(model)}>{t.save}</Button>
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

      <Dialog open={dialogOpen} onClose={() => setDialogOpen(false)} title={draft.model ? t.edit : t.addCustomModel} closeLabel={t.close} size="md">
        <div className="flex flex-col gap-3">
          <div>
            <label htmlFor="ai-model-provider" className="block text-sm font-medium">{t.provider}</label>
            <Select
              id="ai-model-provider"
              value={draft.provider}
              disabled={!draft.isCustom}
              onValueChange={(value) => { if (typeof value === 'string') updateDraft({ provider: value }) }}
              className="mt-1 min-h-11 w-full"
              items={connectedDefinitions.map((def) => ({ value: def.provider, label: def.name }))}
            />
          </div>
          <div>
            <label htmlFor="ai-model-id" className="block text-sm font-medium">{t.modelId}</label>
            <Input id="ai-model-id" value={draft.model} readOnly={!draft.isCustom && draft.model !== ''} onChange={(event) => updateDraft({ model: event.target.value })} className="mt-1 min-h-11 w-full" />
          </div>
          <div>
            <label htmlFor="ai-model-display" className="block text-sm font-medium">{t.displayName}</label>
            <Input id="ai-model-display" value={draft.displayName} onChange={(event) => updateDraft({ displayName: event.target.value })} className="mt-1 min-h-11 w-full" />
          </div>
          {draft.isCustom ? <p className="text-xs opacity-70">{t.customModelHint}</p> : null}
          <div>
            <label htmlFor="ai-model-max-input" className="block text-sm font-medium">{t.maxInput}</label>
            <Input id="ai-model-max-input" inputMode="numeric" value={draft.maxInputTokens} onChange={(event) => updateDraft({ maxInputTokens: event.target.value })} className="mt-1 min-h-11 w-full" />
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label htmlFor="ai-model-input-price" className="block text-sm font-medium">{t.inputPrice}</label>
              <Input id="ai-model-input-price" inputMode="decimal" value={draft.inputPrice} onChange={(event) => updateDraft({ inputPrice: event.target.value })} className="mt-1 min-h-11 w-full" />
            </div>
            <div>
              <label htmlFor="ai-model-output-price" className="block text-sm font-medium">{t.outputPrice}</label>
              <Input id="ai-model-output-price" inputMode="decimal" value={draft.outputPrice} onChange={(event) => updateDraft({ outputPrice: event.target.value })} className="mt-1 min-h-11 w-full" />
            </div>
          </div>
          <p className="text-xs opacity-70">{t.inputPriceHint}</p>
          <fieldset>
            <legend className="text-sm font-medium">{t.reasoning}</legend>
            <div className="mt-2 flex flex-wrap gap-4">
              {['low', 'medium', 'high'].map((level) => (
                <label key={level} className="flex min-h-11 items-center gap-2 text-sm">
                  <Checkbox checked={draft.reasoningLevels.includes(level)} onCheckedChange={(checked) => updateDraft({ reasoningLevels: checked === true ? [...draft.reasoningLevels, level] : draft.reasoningLevels.filter((value) => value !== level) })} />
                  {level}
                </label>
              ))}
            </div>
          </fieldset>
          <div className="flex flex-wrap gap-4 text-sm">
            <label className="flex min-h-11 items-center gap-2"><Checkbox checked={draft.tools} onCheckedChange={(checked) => updateDraft({ tools: checked === true })} />{t.tools}</label>
            <label className="flex min-h-11 items-center gap-2"><Checkbox checked={draft.vision} onCheckedChange={(checked) => updateDraft({ vision: checked === true })} />{t.vision}</label>
            <label className="flex min-h-11 items-center gap-2"><Checkbox checked={draft.streaming} onCheckedChange={(checked) => updateDraft({ streaming: checked === true })} />{t.streaming}</label>
            <label className="flex min-h-11 items-center gap-2"><Checkbox checked={draft.structuredOutput} onCheckedChange={(checked) => updateDraft({ structuredOutput: checked === true })} />{t.structuredOutput}</label>
            <label className="flex min-h-11 items-center gap-2"><Checkbox checked={draft.enabled} onCheckedChange={(checked) => updateDraft({ enabled: checked === true })} />{t.enable}</label>
          </div>
          <div className="flex flex-wrap justify-end gap-2">
            <Button type="button" variant="outline" className="min-h-11" onClick={() => setDialogOpen(false)}>{t.cancel}</Button>
            <Button type="button" className="min-h-11" disabled={saving || !csrf || !draft.model.trim() || !draft.provider} onClick={() => void saveDraft()}>{t.saveModel}</Button>
          </div>
        </div>
      </Dialog>

      <Dialog open={removeTarget !== null} onClose={() => setRemoveTarget(null)} title={t.remove} closeLabel={t.close} size="sm">
        <p>{t.removeProviderConfirm}</p>
        <div className="flex flex-wrap justify-end gap-2">
          <Button type="button" variant="outline" className="min-h-11" onClick={() => setRemoveTarget(null)}>{t.cancel}</Button>
          <Button type="button" variant="destructive" className="min-h-11" onClick={() => void removeModel()}>{t.remove}</Button>
        </div>
      </Dialog>

      <Dialog open={recommendedOpen} onClose={() => setRecommendedOpen(false)} title={t.recommendedTitle} closeLabel={t.close} size="sm">
        <p>{t.recommendedBody}</p>
        <div className="flex flex-wrap justify-end gap-2">
          <Button type="button" variant="outline" className="min-h-11" onClick={() => setRecommendedOpen(false)}>{t.cancel}</Button>
          <Button type="button" className="min-h-11" onClick={() => void enableRecommended()}>{t.recommendedConfirm}</Button>
        </div>
      </Dialog>
    </div>
  )
}
