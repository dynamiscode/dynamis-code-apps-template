import { createServerFn } from '@tanstack/react-start'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { fetchAuthed, publicOrigin } from './private-ui'
import type { PrivateUIContext } from './private-ui'
import { providerPath, type ProviderCollection, type ProviderCollections } from './finance-provider-collections'

export type ProviderRefundDraft = { amount: string; effectiveOn: string; reference: string; reason: string; accountId: string }
export type ProviderRefundHistory = { remaining: string; refunds: { amount: string; effectiveOn: string; reference: string; accountId: string; movementId: string; reason?: string }[] }
export type ProviderRefundSettlement = { fee: string; accountId: string; settledOn: string; reconciliationRequired: boolean }
export type ProviderRefundContextOk = { collection: ProviderCollection; refunds: ProviderRefundHistory; settlement: ProviderRefundSettlement | null; canRefund: boolean }
export type ProviderRefundLoadError =
 | { kind: 'invalid'; status: 400 }
 | { kind: 'history-error'; status: number; held: boolean; network: boolean }
 | { kind: 'collection-unavailable'; status: number }
 | { kind: 'settlement-error'; status: number; reconciliation: boolean }
export type ProviderRefundContextResult = { kind: 'ok'; data: ProviderRefundContextOk } | ProviderRefundLoadError

type AuthedContext = PrivateUIContext & { csrfCookie: string | null }

function guardMutation(context: AuthedContext, csrf: string): number | null {
 if (!context.session) return 401
 if (!publicOrigin || context.origin !== publicOrigin) return 403
 if (!csrf || csrf !== context.csrfCookie) return 403
 return null
}

async function loadRefundContext(context: AuthedContext, workspaceId: number, receivableId: string, collectionId: string): Promise<ProviderRefundContextResult> {
 if (!/^[1-9]\d{0,18}$/.test(collectionId)) return { kind: 'invalid', status: 400 }
 const endpoint = `${providerPath(workspaceId)}/${encodeURIComponent(collectionId)}/refunds`
 const query = new URLSearchParams({ after: String(BigInt(collectionId) - 1n) })
 const loaded = await Promise.all([
  fetchAuthed(context, { path: `${providerPath(workspaceId, receivableId)}?${query}`, method: 'GET' }),
  fetchAuthed(context, { path: endpoint, method: 'GET' }),
 ]).catch(() => undefined)
 if (!loaded) return { kind: 'history-error', status: 502, held: false, network: true }
 const [collectionResponse, refundsResponse] = loaded
 if (collectionResponse.status === 401 || refundsResponse.status === 401) clearSessionCookies()
 if (!collectionResponse.ok || !refundsResponse.ok) {
  const status = !collectionResponse.ok ? collectionResponse.status : refundsResponse.status
  return { kind: 'history-error', status, held: status === 409, network: false }
 }
 let collectionData: ProviderCollections
 let refunds: ProviderRefundHistory
 try {
  collectionData = await collectionResponse.json() as ProviderCollections
  refunds = await refundsResponse.json() as ProviderRefundHistory
 } catch { return { kind: 'history-error', status: 502, held: false, network: true } }
 const collection = collectionData.collections.find(item => item.id === collectionId && item.receivableId === receivableId)
 if (!collection) return { kind: 'collection-unavailable', status: 409 }
 let settlement: ProviderRefundSettlement | null = null
 if (collection.settlementId) {
  try {
   const settlementResponse = await fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${workspaceId}/finance/provider-settlements/${encodeURIComponent(collection.settlementId)}`, method: 'GET' })
   if (settlementResponse.status === 401) clearSessionCookies()
   if (!settlementResponse.ok) return { kind: 'settlement-error', status: 409, reconciliation: false }
   let parsed: ProviderRefundSettlement
   try { parsed = await settlementResponse.json() as ProviderRefundSettlement } catch { return { kind: 'settlement-error', status: 502, reconciliation: false } }
   if (parsed.reconciliationRequired) return { kind: 'settlement-error', status: 409, reconciliation: true }
   settlement = parsed
  } catch { return { kind: 'settlement-error', status: 502, reconciliation: false } }
 }
 return { kind: 'ok', data: { collection, refunds, settlement, canRefund: collectionData.canRefund } }
}

export const loadProviderRefundContext = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
 .validator((input: { workspaceId: number; receivableId: string; collectionId: string }) => input)
 .handler(async ({ data, context }): Promise<ProviderRefundContextResult> => {
  if (!context.session) return { kind: 'history-error', status: 401, held: false, network: false }
  return loadRefundContext(context, data.workspaceId, data.receivableId, data.collectionId)
 })

export type ProviderRefundField = 'amount' | 'effectiveOn' | 'reference' | 'accountId'
export type ProviderRefundFieldError = 'invalid-amount' | 'invalid-date' | 'invalid-date-settled' | 'invalid-reference' | 'invalid-account' | 'account-mismatch'

export type ProviderRefundReviewOutcome =
 | { kind: 'ok'; context: ProviderRefundContextOk; account: { name: string; balance: string } | null; expectedRevision: string }
 | { kind: 'context-error'; error: ProviderRefundLoadError }
 | { kind: 'status'; reason: 'reconciliation' | 'permission'; context: ProviderRefundContextOk }
 | { kind: 'field-errors'; errors: Partial<Record<ProviderRefundField, ProviderRefundFieldError>>; context: ProviderRefundContextOk }
 | { kind: 'validate-error'; reason: 'hold' | 'forbidden' | 'invalid' | 'failed'; status: number; context: ProviderRefundContextOk }
 | { kind: 'account-error'; reason: 'unavailable'; status: number; context: ProviderRefundContextOk }
 | { kind: 'denied'; status: number }

export const reviewProviderRefund = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
 .validator((input: { workspaceId: number; receivableId: string; collectionId: string; csrf: string; draft: ProviderRefundDraft }) => input)
 .handler(async ({ data, context }): Promise<ProviderRefundReviewOutcome> => {
  const denied = guardMutation(context, data.csrf)
  if (denied) return { kind: 'denied', status: denied }
  const loaded = await loadRefundContext(context, data.workspaceId, data.receivableId, data.collectionId)
  if (loaded.kind !== 'ok') return { kind: 'context-error', error: loaded }
  const ctx = loaded.data
  if (!ctx.canRefund || ctx.collection.reconciliationRequired) return { kind: 'status', reason: ctx.collection.reconciliationRequired ? 'reconciliation' : 'permission', context: ctx }
  const endpoint = `${providerPath(data.workspaceId)}/${encodeURIComponent(data.collectionId)}/refunds`
  const validation = await fetchAuthed(context, { path: `${endpoint}/validate-amount`, method: 'POST', csrf: data.csrf, body: JSON.stringify({ amount: data.draft.amount }) }).catch(() => undefined)
  if (!validation) return { kind: 'validate-error', reason: 'failed', status: 502, context: ctx }
  if (validation.status === 401) clearSessionCookies()
  if (!validation.ok) {
   const reason = validation.status === 409 ? 'hold' : validation.status === 403 ? 'forbidden' : validation.status === 400 || validation.status === 422 ? 'invalid' : 'failed'
   return { kind: 'validate-error', reason, status: validation.status, context: ctx }
  }
  let result: unknown
  try { result = await validation.json() } catch { return { kind: 'validate-error', reason: 'failed', status: 502, context: ctx } }
  if (typeof result !== 'object' || result === null || !('valid' in result) || typeof result.valid !== 'boolean') return { kind: 'validate-error', reason: 'failed', status: 502, context: ctx }
  const errors: Partial<Record<ProviderRefundField, ProviderRefundFieldError>> = {}
  if (!result.valid) errors.amount = 'invalid-amount'
  const date = data.draft.effectiveOn
  const parsedDate = new Date(`${date}T00:00:00Z`)
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date) || !Number.isFinite(parsedDate.getTime()) || parsedDate.toISOString().slice(0, 10) !== date || date < ctx.collection.collectedOn || (ctx.settlement && date < ctx.settlement.settledOn)) {
   errors.effectiveOn = ctx.settlement ? 'invalid-date-settled' : 'invalid-date'
  }
  if (!data.draft.reference.trim() || [...data.draft.reference.trim()].length > 200) errors.reference = 'invalid-reference'
  if (ctx.settlement && !/^[23456789abcdefghjkmnpqrstuvwxyz]+$/.test(data.draft.accountId)) errors.accountId = 'invalid-account'
  if (Object.keys(errors).length) return { kind: 'field-errors', errors, context: ctx }
  let expectedRevision = ''
  let account: { name: string; balance: string } | null = null
  if (ctx.settlement) {
   const accountResponse = await fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${data.workspaceId}/finance/accounts/${encodeURIComponent(data.draft.accountId)}`, method: 'GET' }).catch(() => undefined)
   if (!accountResponse) return { kind: 'account-error', reason: 'unavailable', status: 502, context: ctx }
   if (accountResponse.status === 401) clearSessionCookies()
   if (!accountResponse.ok) return { kind: 'account-error', reason: 'unavailable', status: accountResponse.status, context: ctx }
   let accountData: { account: { name: string; currency: string; balance: string; movementVersion: string; archived: boolean } }
   try { accountData = await accountResponse.json() as typeof accountData } catch { return { kind: 'account-error', reason: 'unavailable', status: 502, context: ctx } }
   if (accountData.account.archived || accountData.account.currency !== ctx.collection.currency) return { kind: 'field-errors', errors: { accountId: 'account-mismatch' }, context: ctx }
   expectedRevision = accountData.account.movementVersion
   account = { name: accountData.account.name, balance: accountData.account.balance }
  }
  return { kind: 'ok', context: ctx, account, expectedRevision }
 })

export type ProviderRefundSubmitOutcome =
 | { kind: 'saved' }
 | { kind: 'unknown'; status: number }
 | { kind: 'failed'; reason: 'invalid' | 'forbidden' | 'conflict' | 'failed'; status: number; context: ProviderRefundContextOk }
 | { kind: 'context-error'; error: ProviderRefundLoadError }
 | { kind: 'status'; reason: 'reconciliation' | 'permission'; context: ProviderRefundContextOk }
 | { kind: 'denied'; status: number }

export const submitProviderRefund = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
 .validator((input: { workspaceId: number; receivableId: string; collectionId: string; csrf: string; draft: ProviderRefundDraft; currency: string; expectedRevision: string; operationKey: string }) => input)
 .handler(async ({ data, context }): Promise<ProviderRefundSubmitOutcome> => {
  const denied = guardMutation(context, data.csrf)
  if (denied) return { kind: 'denied', status: denied }
  const loaded = await loadRefundContext(context, data.workspaceId, data.receivableId, data.collectionId)
  if (loaded.kind !== 'ok') return { kind: 'context-error', error: loaded }
  const ctx = loaded.data
  if (!ctx.canRefund || ctx.collection.reconciliationRequired) return { kind: 'status', reason: ctx.collection.reconciliationRequired ? 'reconciliation' : 'permission', context: ctx }
  const body = {
   amount: data.draft.amount,
   currency: data.currency,
   effectiveOn: data.draft.effectiveOn,
   reference: data.draft.reference,
   reason: data.draft.reason,
   accountId: data.draft.accountId,
   expectedRevision: data.expectedRevision,
   operationKey: data.operationKey,
  }
  const endpoint = `${providerPath(data.workspaceId)}/${encodeURIComponent(data.collectionId)}/refunds`
  const response = await fetchAuthed(context, { path: endpoint, method: 'POST', csrf: data.csrf, body: JSON.stringify(body) }).catch(() => undefined)
  if (!response) return { kind: 'unknown', status: 502 }
  if (response.status === 401) clearSessionCookies()
  if (response.ok) return { kind: 'saved' }
  if (response.status >= 500) return { kind: 'unknown', status: response.status }
  const reason = response.status === 400 || response.status === 422 ? 'invalid' : response.status === 403 ? 'forbidden' : response.status === 409 ? 'conflict' : 'failed'
  return { kind: 'failed', reason, status: response.status, context: ctx }
 })
