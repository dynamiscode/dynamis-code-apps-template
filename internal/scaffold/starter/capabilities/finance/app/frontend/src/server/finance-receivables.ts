import { createServerFn } from '@tanstack/react-start'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { fetchAuthed, loadAuthedGet, mutateAuthed, publicOrigin } from './private-ui'
import type { PrivateUIContext } from './private-ui'
import type { MutationOutcome } from './private-ui-types'
import { receiptPath, type ReceiptContext } from './finance-receipts'
import { providerPath, type ProviderCollections } from './finance-provider-collections'
import type { ReceivableReminderView } from './receivable-reminders'

export type Receivable = { id: string; clientId: number; clientName?: string; engagementId: number | null; amount: string; outstanding?: string; currency: string; issueOn: string; dueOn: string; status: string; asOf: string; revision: number }
type List = { receivables: Receivable[]; canRead: boolean; canCreate: boolean; locale: string; page: number; hasNext: boolean }
type Detail = { receivable: Receivable; history: { revision: number; amount?: string; amountMinor: string; currency: string; issueOn: string; dueOn: string; correctionOn: string | null; reason: string; canceled: boolean; createdAt: string }[]; canUpdate: boolean; locale: string; reminder: ReceivableReminderView | null }
export type CollectionSchedule = { expectedOn: string; revision: number; history: { expectedOn: string; revision: number; author?: string; createdAt: string }[]; canUpdate: boolean }
const collectionPath = (workspace: number, id: string) => `${base(workspace)}/${encodeURIComponent(id)}/collection`
const base = (id: number) => `/_internal/ui/v1/workspaces/${id}/finance/receivables`

type AuthedContext = PrivateUIContext & { csrfCookie: string | null }

function guardMutation(context: AuthedContext, csrf: string): number | null {
 if (!context.session) return 401
 if (!publicOrigin || context.origin !== publicOrigin) return 403
 if (!csrf || csrf !== context.csrfCookie) return 403
 return null
}

async function safeMutation<T>(context: AuthedContext, input: { path: string; csrf: string; body: object }): Promise<MutationOutcome<T>> {
 const outcome = await mutateAuthed<T>(context, input, { onUnauthorized: () => clearSessionCookies() }).catch(() => null)
 return outcome ?? { status: 502, result: null, problem: null }
}

export const receivableClient = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; clientId: string }) => input)
  .handler(async ({ data, context }) => {
    const client = data.clientId.replace(/^key:/, '')
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1 || !/^[a-z0-9]{1,32}$/.test(client)) return null
    const result = await loadAuthedGet<{client:{id:string;displayName:string}; engagements:{id:string;name:string}[]}>(context, {
      path: `/_internal/ui/v1/workspaces/${data.workspaceId}/clients/${client}/detail`,
      deniedStatuses: [403,404], errorMessage: 'Unable to load client',
    }, {onUnauthorized:()=>clearSessionCookies()})
    if (result.status !== 'ok') return null
    const {id, displayName} = result.data.client
    if (/^\d+$/.test(data.clientId) && /^\d+$/.test(id) && data.clientId === id) return null
    return {id, displayName, engagements: result.data.engagements.map(({id,name})=>({id,name}))}
  })

export const loadReceivables = createServerFn({ method: 'GET' }).middleware([sessionMiddleware]).validator((input: { workspaceId: number; asOf: string; page: number; clientId?: string; engagementId?: string; age?: string; status?: string }) => input).handler(async ({ data, context }) => {
 const query = new URLSearchParams({ asOf: data.asOf, page: String(data.page) })
 if (data.clientId) query.set('clientId', data.clientId)
 if (data.engagementId) query.set('engagementId', data.engagementId)
 if (data.status) query.set('status', data.status)
 if (data.age) query.set('age',data.age)
 const result = await loadAuthedGet<List>(context, { path: `${base(data.workspaceId)}?${query}`, deniedStatuses: [403], errorMessage: 'Unable to load receivables' }, { onUnauthorized: () => clearSessionCookies() })
 return result.status === 'ok' ? { status: 'ok' as const, data: result.data, csrf: context.csrfCookie, operationKey: crypto.randomUUID() } : result
})
type ReceivableLoadInput = { workspaceId: number; id: string; asOf: string; receiptMode: string; providerMode: string; accountPage: number; accountId: string; collectionAfter: string; reviewId: string; saved?: string }

async function fetchReceivableDetail(context: AuthedContext, data: ReceivableLoadInput) {
 const result = await loadAuthedGet<Detail>(context, { path: `${base(data.workspaceId)}/${encodeURIComponent(data.id)}?${new URLSearchParams({asOf: data.asOf})}`, deniedStatuses: [403,404], errorMessage: 'Unable to load receivable' }, { onUnauthorized: () => clearSessionCookies() })
 return result.status === 'ok' ? { status: 'ok' as const, data: result.data, csrf: context.csrfCookie, operationKey: crypto.randomUUID() } : result
}

async function fetchReceivableSecondary(context: AuthedContext, data: ReceivableLoadInput) {
 const receipts = await loadAuthedGet<ReceiptContext>(context, { path: `${receiptPath(data.workspaceId, data.id)}?${new URLSearchParams({asOf:data.receiptMode ? '' : data.asOf,accountId:data.accountId})}`, deniedStatuses: [403,404], errorMessage: 'Unable to load receipts' }, { onUnauthorized: () => clearSessionCookies() }).catch(() => null)
 const collection = await loadAuthedGet<CollectionSchedule>(context, { path: collectionPath(data.workspaceId, data.id), deniedStatuses: [403,404], errorMessage: 'Unable to load collection schedule' }, { onUnauthorized: () => clearSessionCookies() }).catch(() => null)
 const providerHistory = await loadAuthedGet<ProviderCollections>(context, { path: `${providerPath(data.workspaceId, data.id)}?${new URLSearchParams({after:data.collectionAfter})}`, deniedStatuses: [403,404], errorMessage: 'Unable to load provider collections' }, { onUnauthorized: () => clearSessionCookies() }).catch(() => null)
 const providerPending = await loadAuthedGet<ProviderCollections>(context, { path: providerPath(data.workspaceId), deniedStatuses: [403,404], errorMessage: 'Unable to load unsettled collections' }, { onUnauthorized: () => clearSessionCookies() }).catch(() => null)
 const providerCategories = await loadAuthedGet<{categories:{id:string;name:string;archived:boolean}[]}>(context, {path:`/_internal/ui/v1/workspaces/${data.workspaceId}/settings/transactions/categories`,deniedStatuses:[403,404],errorMessage:'Unable to load expense categories'}, {onUnauthorized:()=>clearSessionCookies()}).catch(()=>null)
 const stripe = await loadAuthedGet<{canRead:boolean;canManage:boolean}>(context, {path:`/_internal/ui/v1/workspaces/${data.workspaceId}/stripe?page=1`,deniedStatuses:[403,404],errorMessage:'Unable to load Stripe settings'}, {onUnauthorized:()=>clearSessionCookies()}).catch(()=>null)
 const providerReview = data.reviewId ? await loadAuthedGet<{status:'matched'|'unmatched'|'not-applicable';providerStatus?:string;reconciliationStatus?:string}>(context,{path:`${providerPath(data.workspaceId)}/${encodeURIComponent(data.reviewId)}/review`,deniedStatuses:[403,404],errorMessage:'Unable to load provider review'}, {onUnauthorized:()=>clearSessionCookies()}).catch(()=>null) : null
 if (providerHistory?.status === 'signed-out' || providerPending?.status === 'signed-out' || providerCategories?.status === 'signed-out' || stripe?.status === 'signed-out' || providerReview?.status === 'signed-out') return { status: 'signed-out' as const }
 if (collection?.status === 'signed-out') return collection
 if (receipts?.status === 'signed-out') return receipts
 const accounts = data.receiptMode === 'select' || data.providerMode === 'accounts' ? await loadAuthedGet<{accounts:{id:string;name:string;currency:string}[];hasNext:boolean}>(context, {path:`/_internal/ui/v1/workspaces/${data.workspaceId}/finance/accounts?page=${data.accountPage}`,deniedStatuses:[403],errorMessage:'Unable to load accounts'}, {onUnauthorized:()=>clearSessionCookies()}).catch(() => null) : null
 const methods = data.receiptMode === 'record' ? await loadAuthedGet<{methods:{id:string;name:string;enabled:boolean}[]}>(context, {path:`/_internal/ui/v1/workspaces/${data.workspaceId}/settings/transactions/payment-methods`,deniedStatuses:[403],errorMessage:'Unable to load payment methods'}, {onUnauthorized:()=>clearSessionCookies()}).catch(() => null) : null
 return { status: 'ok' as const, collection: collection?.status === 'ok' ? collection.data : null, providerHistory: providerHistory?.status === 'ok' ? providerHistory.data : null, providerPending: providerPending?.status === 'ok' ? providerPending.data : null, providerCategories: providerCategories?.status === 'ok' ? providerCategories.data.categories : null, canReadStripe:stripe?.status === 'ok' && stripe.data.canManage, providerReview:providerReview?.status === 'ok' ? providerReview.data : null, receipts: receipts?.status === 'ok' ? receipts.data : null, accounts:accounts?.status === 'ok' ? accounts.data : null, methods:methods?.status === 'ok' ? methods.data.methods : null }
}

export const loadReceivableDetail = createServerFn({ method: 'GET' }).middleware([sessionMiddleware]).validator((input: ReceivableLoadInput) => input).handler(async ({ data, context }) => fetchReceivableDetail(context, data))
export const loadReceivableSecondary = createServerFn({ method: 'GET' }).middleware([sessionMiddleware]).validator((input: ReceivableLoadInput) => input).handler(async ({ data, context }) => fetchReceivableSecondary(context, data))

export const loadReceivable = createServerFn({ method: 'GET' }).middleware([sessionMiddleware]).validator((input: ReceivableLoadInput) => input).handler(async ({ data, context }) => {
 const detail = await fetchReceivableDetail(context, data)
 if (detail.status !== 'ok') return detail
 const secondary = await fetchReceivableSecondary(context, data)
 if (secondary.status === 'signed-out') return secondary
 return { ...secondary, data: detail.data, csrf: detail.csrf, operationKey: detail.operationKey }
})

export type ReceivableDraft = {
 clientId: string
 engagementId: string
 amount: string
 currency: string
 issueOn: string
 dueOn: string
 correctionOn?: string
 reason: string
 cancel?: boolean
 revision?: string
 operationKey: string
}

function receivableBody(draft: ReceivableDraft) {
 return {
  ...(/^\d*$/.test(draft.clientId) ? {clientId:Number(draft.clientId)} : {clientKey:draft.clientId}),
  ...(/^\d*$/.test(draft.engagementId) ? {engagementId:draft.engagementId ? Number(draft.engagementId) : null} : {engagementKey:draft.engagementId}),
  amount: draft.amount,
  currency: draft.currency,
  issueOn: draft.issueOn,
  dueOn: draft.dueOn,
  correctionOn: draft.correctionOn ?? '',
  reason: draft.reason,
  cancel: Boolean(draft.cancel),
  revision: Number(draft.revision ?? ''),
  operationKey: draft.operationKey,
 }
}

export const createReceivable = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
 .validator((input: { workspaceId: number; csrf: string; draft: ReceivableDraft }) => input)
 .handler(async ({ data, context }): Promise<MutationOutcome<{ id: string }>> => {
  const denied = guardMutation(context, data.csrf)
  if (denied) return { status: denied, result: null, problem: null }
  return safeMutation<{ id: string }>(context, { path: base(data.workspaceId), csrf: data.csrf, body: receivableBody(data.draft) })
 })

export const submitReceivableCorrection = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
 .validator((input: { workspaceId: number; id: string; csrf: string; draft: ReceivableDraft }) => input)
 .handler(async ({ data, context }): Promise<MutationOutcome<{ id: string }>> => {
  const denied = guardMutation(context, data.csrf)
  if (denied) return { status: denied, result: null, problem: null }
  return safeMutation<{ id: string }>(context, { path: `${base(data.workspaceId)}/${encodeURIComponent(data.id)}`, csrf: data.csrf, body: receivableBody(data.draft) })
 })

export type ReceivableCorrectionPreview =
 | { kind: 'ok'; current: Receivable }
 | { kind: 'stale'; current: Receivable }
 | { kind: 'unavailable'; status: number }

export const previewReceivableCorrection = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
 .validator((input: { workspaceId: number; id: string; csrf: string; revision: string }) => input)
 .handler(async ({ data, context }): Promise<ReceivableCorrectionPreview> => {
  const denied = guardMutation(context, data.csrf)
  if (denied) return { kind: 'unavailable', status: denied }
  const response = await fetchAuthed(context, { path: `${base(data.workspaceId)}/${encodeURIComponent(data.id)}`, method: 'GET' }).catch(() => undefined)
  if (!response) return { kind: 'unavailable', status: 502 }
  if (response.status === 401) clearSessionCookies()
  if (!response.ok) return { kind: 'unavailable', status: response.status }
  let detail: Detail
  try { detail = await response.json() as Detail } catch { return { kind: 'unavailable', status: 502 } }
  if (detail.receivable.revision !== Number(data.revision)) return { kind: 'stale', current: detail.receivable }
  return { kind: 'ok', current: detail.receivable }
 })

export const resolveReceivableCorrectionDate = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
 .validator((input: { workspaceId: number; id: string; csrf: string; revision: number; correctionOn: string; reason: string }) => input)
 .handler(async ({ data, context }): Promise<MutationOutcome<{ id: string }>> => {
  const denied = guardMutation(context, data.csrf)
  if (denied) return { status: denied, result: null, problem: null }
  const body = { clientId: 0, engagementId: null, amount: '', currency: '', issueOn: '', dueOn: '', correctionOn: data.correctionOn, reason: data.reason, cancel: false, revision: data.revision, operationKey: '' }
  return safeMutation<{ id: string }>(context, { path: `${base(data.workspaceId)}/${encodeURIComponent(data.id)}/revisions/${encodeURIComponent(String(data.revision))}/resolve-date`, csrf: data.csrf, body })
 })

export type CollectionUpdateOutcome =
 | { kind: 'saved' }
 | { kind: 'conflict'; schedule: CollectionSchedule | null; fetchFailed: boolean }
 | { kind: 'uncertain'; status: number }
 | { kind: 'denied'; status: number }
 | { kind: 'invalid'; status: number }
 | { kind: 'error'; status: number }

export const updateCollectionSchedule = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
 .validator((input: { workspaceId: number; id: string; csrf: string; expectedOn: string; revision: number; operationKey: string }) => input)
 .handler(async ({ data, context }): Promise<CollectionUpdateOutcome> => {
  const denied = guardMutation(context, data.csrf)
  if (denied) return { kind: 'denied', status: denied }
  const response = await fetchAuthed(context, {
   path: collectionPath(data.workspaceId, data.id),
   method: 'POST', csrf: data.csrf,
   body: JSON.stringify({ expectedOn: data.expectedOn, revision: data.revision, operationKey: data.operationKey }),
  }).catch(() => undefined)
  if (!response) return { kind: 'uncertain', status: 502 }
  if (response.status === 401) clearSessionCookies()
  if (response.ok) return { kind: 'saved' }
  if (response.status === 409) {
   try {
    const current = await fetchAuthed(context, { path: collectionPath(data.workspaceId, data.id), method: 'GET' })
    if (current.status === 401) clearSessionCookies()
    if (!current.ok) return { kind: 'conflict', schedule: null, fetchFailed: false }
    try { return { kind: 'conflict', schedule: await current.json() as CollectionSchedule, fetchFailed: false } } catch { return { kind: 'conflict', schedule: null, fetchFailed: false } }
   } catch { return { kind: 'conflict', schedule: null, fetchFailed: true } }
  }
  if (response.status >= 500) return { kind: 'uncertain', status: response.status }
  if (response.status === 401 || response.status === 403 || response.status === 404) return { kind: 'denied', status: response.status }
  if (response.status === 422) return { kind: 'invalid', status: response.status }
  return { kind: 'error', status: response.status }
 })
