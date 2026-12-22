import { createServerFn } from '@tanstack/react-start'
import type { Problem } from './private-ui-types'
import { loadAuthedGet, mutateAuthed } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

export interface AIProviderDefinition {
  provider: string
  name: string
  authMode: string
  requiresKey: boolean
  requiresEndpoint: boolean
  requiresRegion: boolean
  requiresDeployment: boolean
  requiresAccessKey: boolean
  supportsBaseUrl: boolean
}

export interface AIPrivacyReview {
  provider: string
  model: string
  connectionId: number
  account: string
  endpoint?: string
  region?: string
  features?: string
  evidenceReference: string
  exceptions?: string
  reviewerUserId: number
  reviewerEmail?: string
  reviewerName?: string
  reviewedAt: string
  expiresAt: string
  status: 'owner-reviewed' | 'expired' | 'invalid' | string
}

export interface AIPrivacyReviewInput {
  workspaceId: number
  csrf: string
  provider: string
  model: string
  connectionId: number
  account: string
  evidenceReference: string
  exceptions: string
  retainedContentExcluded: boolean
  trainingProhibited: boolean
}

export interface AIConnection {
  id: number
  provider: string
  providerName: string
  name: string
  status: string
  statusDetail: string
  validatedAt?: string
  apiKeySet: boolean
  baseUrl?: string
  endpoint?: string
  region?: string
  deployment?: string
  accessKeySet: boolean
}

export interface AIProvidersView {
  definitions: AIProviderDefinition[]
  connections: AIConnection[]
}

export interface AIProviderDraft {
  workspaceId: number
  csrf: string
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

export interface AIModelView {
  provider: string
  model: string
  displayName?: string
  reasoningLevels: string[]
  maxInputTokens: number
  inputPriceMicrosPerMillion: number
  outputPriceMicrosPerMillion: number
  tools: boolean
  vision: boolean
  streaming: boolean
  structuredOutput: boolean
  source?: string
  verified: boolean
  enabled: boolean
}

export interface AICatalogModel {
  provider: string
  model: string
  displayName: string
  lifecycle: string
  contextLimit: number
  maxOutputTokens: number
  tools: boolean
  vision: boolean
  streaming: boolean
  structuredOutput: boolean
  reasoningLevels: string[]
  inputPriceMicrosPerMillion: number
  cachedInputPriceMicrosPerMillion: number
  cacheWritePriceMicrosPerMillion: number
  outputPriceMicrosPerMillion: number
  priceTiers: string
  benchmarks: Record<string, string>
  metadata: Record<string, string>
  provenance: string
  checkedAt: string
}

export interface AICatalogStatus {
  currentSnapshotId?: number
  pinnedSnapshotId?: number
  lastSyncedAt?: string
  lastAttemptAt?: string
  lastError: string
  status: string
  stale: boolean
  sources: Record<string, string>
}

export interface AIModelsView {
  models: AIModelView[]
  defaultProvider: string
  defaultModel: string
  catalog: AICatalogStatus
}

export interface AICatalogView {
  models: AICatalogModel[]
  total: number
  nextOffset?: number
  snapshotId: number
  status: AICatalogStatus
  snapshots?: Array<{ id: number; version: string; modelCount: number; fetchedAt: string; status: string }>
}

export interface AIModelTarget {
  workspaceId: number
  csrf: string
  provider: string
  model: string
  enabled?: boolean
}

const base = (workspaceId: number) => `/_internal/ui/v1/workspaces/${workspaceId}/settings/ai`

export const loadAIPrivacyReviews = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }) => {
    return loadAuthedGet<{ reviews: AIPrivacyReview[] }>(context, {
      path: `${base(data.workspaceId)}/provider-privacy`,
      deniedStatuses: [403],
      errorMessage: 'Unable to load provider privacy reviews',
    }, { onUnauthorized: () => clearSessionCookies() })
  })

export const saveAIPrivacyReview = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: AIPrivacyReviewInput) => input)
  .handler(async ({ data, context }) => {
    const { workspaceId, csrf, ...body } = data
    return mutateAuthed<{ reviews: AIPrivacyReview[] }>(context, {
      path: `${base(workspaceId)}/provider-privacy`, method: 'POST', csrf, body,
    }, { onUnauthorized: () => clearSessionCookies() })
  })

export const loadAIProviders = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }) => {
    return loadAuthedGet<AIProvidersView>(context, {
      path: `${base(data.workspaceId)}/providers`,
      deniedStatuses: [403],
      errorMessage: 'Unable to load AI provider connections',
    }, { onUnauthorized: () => clearSessionCookies() })
  })

export const saveAIProvider = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: AIProviderDraft) => input)
  .handler(async ({ data, context }) => {
    const { workspaceId, csrf, ...body } = data
    return mutateAuthed<AIProvidersView & { saved: AIConnection }>(context, {
      path: `${base(workspaceId)}/providers`, method: 'POST', csrf, body,
    }, { onUnauthorized: () => clearSessionCookies() })
  })

export const deleteAIProvider = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; csrf: string; connectionId: number; confirmed: boolean }) => input)
  .handler(async ({ data, context }) => {
    const { workspaceId, csrf, connectionId, confirmed } = data
    return mutateAuthed<{ deleted: boolean; affectedModels: number }>(context, {
      path: `${base(workspaceId)}/providers/${connectionId}/delete`, method: 'POST', csrf, body: { confirmed },
    }, { onUnauthorized: () => clearSessionCookies() })
  })

export const loadAIModels = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number }) => input)
  .handler(async ({ data, context }) => {
    return loadAuthedGet<AIModelsView>(context, {
      path: `${base(data.workspaceId)}/models`,
      deniedStatuses: [403],
      errorMessage: 'Unable to load AI models',
    }, { onUnauthorized: () => clearSessionCookies() })
  })

export const setAIModelDefault = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: AIModelTarget) => input)
  .handler(async ({ data, context }) => {
    const { workspaceId, csrf, provider, model } = data
    return mutateAuthed<AIModelsView>(context, {
      path: `${base(workspaceId)}/models/default`, method: 'POST', csrf, body: { provider, model },
    }, { onUnauthorized: () => clearSessionCookies() })
  })

export const setAIModelEnabled = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: AIModelTarget) => input)
  .handler(async ({ data, context }) => {
    const { workspaceId, csrf, provider, model, enabled } = data
    return mutateAuthed<AIModelsView>(context, {
      path: `${base(workspaceId)}/models/enabled`, method: 'POST', csrf, body: { provider, model, enabled },
    }, { onUnauthorized: () => clearSessionCookies() })
  })

export const deleteAIModel = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: AIModelTarget) => input)
  .handler(async ({ data, context }) => {
    const { workspaceId, csrf, provider, model } = data
    return mutateAuthed<AIModelsView>(context, {
      path: `${base(workspaceId)}/models/delete`, method: 'POST', csrf, body: { provider, model },
    }, { onUnauthorized: () => clearSessionCookies() })
  })

export interface AICatalogQuery {
  workspaceId: number
  provider?: string
  q?: string
  lifecycle?: string
  tools?: boolean
  vision?: boolean
  reasoning?: boolean
  streaming?: boolean
  structuredOutput?: boolean
  minContext?: number
  sort?: string
  offset?: number
  limit?: number
}

export const loadAICatalog = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: AICatalogQuery) => input)
  .handler(async ({ data, context }) => {
    const params = new URLSearchParams()
    for (const [key, value] of Object.entries(data)) {
      if (key === 'workspaceId' || value === undefined || value === '' || value === false) continue
      params.set(key, String(value))
    }
    const query = params.toString()
    return loadAuthedGet<AICatalogView>(context, {
      path: `${base(data.workspaceId)}/catalog${query ? `?${query}` : ''}`,
      deniedStatuses: [403],
      errorMessage: 'Unable to load the model catalog',
    }, { onUnauthorized: () => clearSessionCookies() })
  })

export type AIMutationOutcome<T> = { status: number; result: T | null; problem: Problem | null }
