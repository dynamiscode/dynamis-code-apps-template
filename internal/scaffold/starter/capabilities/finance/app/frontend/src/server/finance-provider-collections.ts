import { createServerFn } from '@tanstack/react-start'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'
import { fetchAuthed, publicOrigin, readProblem } from './private-ui'
import type { PrivateUIContext } from './private-ui'
import type { Problem } from './private-ui-types'

export type CollectionEvidenceFile = { id?: string; originalName?: string; detectedMime?: string | null; size?: number }
export type CollectionAttestation = { id: string; amount: string; currency: string; evidenceReference: string; reason: string; fileId?: string; evidenceAvailable?: boolean; file?: CollectionEvidenceFile; createdBy?: string; createdAt: string }
export type CollectionRefund = { id: string; amount: string; currency: string; effectiveOn: string; reference: string; reason: string; accountId: string; movementId: string; createdAt: string }
export type ProviderCollection = { clientName?: string; id: string; receivableId: string; amount: string; amountMinor: string; inTransit?: string; inTransitMinor?: string; currency: string; collectedOn: string; provider: string; providerReference: string; providerAccount: string; providerEnvironment: string; providerObjectType: string; reason: string; settlementId: string | null; reconciliationRequired: boolean; createdAt: string; attestations?: CollectionAttestation[]; refunds?: CollectionRefund[] }
export type ProviderCollections = { collections: ProviderCollection[]; canIdentify: boolean; canSettle: boolean; canRefund: boolean; canAttest: boolean; nextCursor: string }
export const providerPath = (workspace: number, id?: string) => `/_internal/ui/v1/workspaces/${workspace}/finance/${id ? `receivables/${encodeURIComponent(id)}/` : ''}provider-collections`

type AuthedContext = PrivateUIContext & { csrfCookie: string | null }

function guardMutation(context: AuthedContext, csrf: string): number | null {
 if (!context.session) return 401
 if (!publicOrigin || context.origin !== publicOrigin) return 403
 if (!csrf || csrf !== context.csrfCookie) return 403
 return null
}

async function responseOutcome(response: Response | undefined): Promise<ProviderActionOutcome> {
 if (!response) return { status: 502, ok: false, uncertain: true, problem: null }
 if (response.status === 401) clearSessionCookies()
 if (response.ok) return { status: response.status, ok: true, uncertain: false, problem: null }
 const problem = await readProblem(response).catch(() => null) ?? null
 return { status: response.status, ok: false, uncertain: response.status >= 500, problem }
}

function postProvider(context: AuthedContext, path: string, csrf: string, body: unknown): Promise<Response | undefined> {
 return fetchAuthed(context, { path, method: 'POST', csrf, body: JSON.stringify(body) }).catch(() => undefined)
}

export type ProviderActionOutcome = { status: number; ok: boolean; uncertain: boolean; problem: Problem | null; code?: 'lines' }

export type AttestationDraft = { amount: string; currency: string; evidenceReference: string; reason: string; fileId: string; attested: boolean }
export type CollectionAttestationPreview =
 | { kind: 'ok'; collection: { amount: string; providerReference: string; providerAccount: string; providerEnvironment: string } }
 | { kind: 'invalid'; reason: 'collection' | 'fields' }
 | { kind: 'unavailable'; status: number }
 | { kind: 'changed'; status: number }
 | { kind: 'error'; status: number; loadFailed: boolean }

const COLLECTION_ID = /^[1-9]\d{0,18}$/
const FILE_ID = /^[23456789abcdefghjkmnpqrstuvwxyz]+$/

function attestationFieldsValid(draft: AttestationDraft): boolean {
 return Boolean(draft.amount.trim() && draft.currency.trim() && draft.evidenceReference.trim() && draft.reason.trim() && draft.attested && (draft.fileId === '' || FILE_ID.test(draft.fileId)))
}

export const previewCollectionAttestation = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
 .validator((input: { workspaceId: number; receivableId: string; csrf: string; collectionId: string; draft: AttestationDraft }) => input)
 .handler(async ({ data, context }): Promise<CollectionAttestationPreview> => {
  const denied = guardMutation(context, data.csrf)
  if (denied) return { kind: 'error', status: denied, loadFailed: false }
  if (!COLLECTION_ID.test(data.collectionId)) return { kind: 'invalid', reason: 'collection' }
  if (!attestationFieldsValid(data.draft)) return { kind: 'invalid', reason: 'fields' }
  const query = new URLSearchParams({ after: String(BigInt(data.collectionId) - 1n) })
  let response: Response | undefined
  try { response = await fetchAuthed(context, { path: `${providerPath(data.workspaceId, data.receivableId)}?${query}`, method: 'GET' }) } catch { return { kind: 'error', status: 502, loadFailed: true } }
  if (response.status === 401) clearSessionCookies()
  if (!response.ok) return { kind: 'unavailable', status: response.status }
  let dataPage: ProviderCollections
  try { dataPage = await response.json() as ProviderCollections } catch { return { kind: 'error', status: 502, loadFailed: true } }
  const collection = dataPage.collections.find(c => c.id === data.collectionId && c.receivableId === data.receivableId)
  if (!dataPage.canAttest || !collection || collection.provider !== 'stripe' || !collection.reconciliationRequired || collection.currency !== data.draft.currency) return { kind: 'changed', status: 409 }
  return { kind: 'ok', collection: { amount: collection.amount, providerReference: collection.providerReference, providerAccount: collection.providerAccount, providerEnvironment: collection.providerEnvironment } }
 })

export const submitCollectionAttestation = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
 .validator((input: { workspaceId: number; receivableId: string; csrf: string; collectionId: string; operationKey: string; draft: AttestationDraft }) => input)
 .handler(async ({ data, context }): Promise<ProviderActionOutcome> => {
  const denied = guardMutation(context, data.csrf)
  if (denied) return { status: denied, ok: false, uncertain: false, problem: null }
  if (!COLLECTION_ID.test(data.collectionId)) return { status: 422, ok: false, uncertain: false, problem: null }
  if (!attestationFieldsValid(data.draft)) return { status: 422, ok: false, uncertain: false, problem: null }
  const body = { amount: data.draft.amount, currency: data.draft.currency, evidenceReference: data.draft.evidenceReference, reason: data.draft.reason, fileId: data.draft.fileId, operationKey: data.operationKey, attested: true }
  const response = await postProvider(context, `${providerPath(data.workspaceId)}/${encodeURIComponent(data.collectionId)}/attestation`, data.csrf, body)
  return responseOutcome(response)
 })

export type IdentifyCollectionDraft = { amount: string; currency: string; collectedOn: string; provider: string; providerReference: string; providerAccount: string; providerEnvironment: string; providerObjectType: string; reason: string }

export const identifyProviderCollection = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
 .validator((input: { workspaceId: number; receivableId: string; csrf: string; operationKey: string; draft: IdentifyCollectionDraft }) => input)
 .handler(async ({ data, context }): Promise<ProviderActionOutcome> => {
  const denied = guardMutation(context, data.csrf)
  if (denied) return { status: denied, ok: false, uncertain: false, problem: null }
  const body = { ...data.draft, operationKey: data.operationKey }
  const response = await postProvider(context, providerPath(data.workspaceId, data.receivableId), data.csrf, body)
  return responseOutcome(response)
 })

export type ProviderSettlementDraft = {
 accountId: string
 settledOn: string
 reason: string
 amount: string
 currency: string
 reference: string
 feeAmount: string
 feeCategory: string
 feeClassification: string
 feeReference: string
 adjustmentAmount: string
 adjustmentCategory: string
 adjustmentReference: string
 lines: string
}

export type ProviderSettlementPreview =
 | { kind: 'ok'; rows: ProviderCollection[]; totals: { gross: string; fee: string; adjustment: string; net: string; currency: string }; account: { name: string; balance: string }; expectedRevision: string }
 | { kind: 'error'; status: number; code: 'load-collections' | 'load-collections-network' | 'collections-changed' | 'lines' | 'preview-load' | 'preview-failed' | 'account-load' | 'account-unavailable' | 'account-mismatch' | 'denied' }

function combinedSettlementLines(draft: ProviderSettlementDraft): string {
 const lines = [draft.lines]
 if (draft.feeAmount || draft.feeCategory || draft.feeClassification || draft.feeReference) lines.push(`fee | ${draft.feeAmount} | ${draft.feeCategory} | ${draft.feeClassification} | ${draft.feeReference}`)
 if (draft.adjustmentAmount || draft.adjustmentCategory || draft.adjustmentReference) lines.push(`adjustment | ${draft.adjustmentAmount} | ${draft.adjustmentCategory} | | ${draft.adjustmentReference}`)
 return lines.filter(Boolean).join('\n')
}

function parseSettlementLines(draft: ProviderSettlementDraft): { invalid: boolean; payload: { kind: string; amount: string; category: string; categoryId: string; classification: string; reference: string }[] } {
 const parts = combinedSettlementLines(draft).split(/\r?\n/).filter(line => line.trim()).map(line => line.split('|').map(part => part.trim()))
 const invalid = parts.some(row => row.length !== 5 || !row[0] || !row[1] || !row[2] || !row[4] || (row[0] === 'fee' && !row[3]))
 const payload = parts.map(([kind, amount, category, classification, reference]) => ({ kind, amount, category: kind === 'adjustment' ? category : '', categoryId: kind === 'fee' ? category : '', classification, reference }))
 return { invalid, payload }
}

export const previewProviderSettlement = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
 .validator((input: { workspaceId: number; csrf: string; collectionIds: string[]; draft: ProviderSettlementDraft }) => input)
 .handler(async ({ data, context }): Promise<ProviderSettlementPreview> => {
  const denied = guardMutation(context, data.csrf)
  if (denied) return { kind: 'error', status: denied, code: 'denied' }
  const ids = data.collectionIds
  const query = new URLSearchParams()
  for (const id of ids) query.append('id', id)
  const response = await fetchAuthed(context, { path: `${providerPath(data.workspaceId)}?${query}`, method: 'GET' }).catch(() => undefined)
  if (!response) return { kind: 'error', status: 502, code: 'load-collections-network' }
  if (response.status === 401) clearSessionCookies()
  if (!response.ok) return { kind: 'error', status: response.status, code: 'load-collections' }
  let page: ProviderCollections
  try { page = await response.json() as ProviderCollections } catch { return { kind: 'error', status: 502, code: 'load-collections-network' } }
  const rows = page.collections.filter(c => ids.includes(c.id))
  if (!page.canSettle || !ids.length || rows.length !== ids.length || rows.some(c => c.settlementId !== null || c.reconciliationRequired || c.inTransitMinor === '0' || c.currency !== data.draft.currency)) return { kind: 'error', status: 409, code: 'collections-changed' }
  const parsed = parseSettlementLines(data.draft)
  if (parsed.invalid) return { kind: 'error', status: 422, code: 'lines' }
  const preview = await fetchAuthed(context, {
   path: `/_internal/ui/v1/workspaces/${data.workspaceId}/finance/provider-settlements/preview`,
   method: 'POST', csrf: data.csrf,
   body: JSON.stringify({ collectionIds: ids, amount: data.draft.amount, currency: data.draft.currency, lines: parsed.payload }),
  }).catch(() => undefined)
  if (!preview) return { kind: 'error', status: 502, code: 'preview-load' }
  if (preview.status === 401) clearSessionCookies()
  if (!preview.ok) return { kind: 'error', status: preview.status, code: 'preview-failed' }
  let totals: { gross: string; fee: string; adjustment: string; net: string; currency: string }
  try { totals = await preview.json() as typeof totals } catch { return { kind: 'error', status: 502, code: 'preview-failed' } }
  const accountResponse = await fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${data.workspaceId}/finance/accounts/${encodeURIComponent(data.draft.accountId)}`, method: 'GET' }).catch(() => undefined)
  if (!accountResponse) return { kind: 'error', status: 502, code: 'account-load' }
  if (accountResponse.status === 401) clearSessionCookies()
  if (!accountResponse.ok) return { kind: 'error', status: accountResponse.status, code: 'account-unavailable' }
  let accountData: { account: { name: string; currency: string; balance: string; movementVersion: string; archived: boolean } }
  try { accountData = await accountResponse.json() as typeof accountData } catch { return { kind: 'error', status: 502, code: 'account-load' } }
  if (accountData.account.archived || accountData.account.currency !== data.draft.currency) return { kind: 'error', status: 409, code: 'account-mismatch' }
  return { kind: 'ok', rows, totals, account: { name: accountData.account.name, balance: accountData.account.balance }, expectedRevision: accountData.account.movementVersion }
 })

export const submitProviderSettlement = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
 .validator((input: { workspaceId: number; csrf: string; collectionIds: string[]; draft: ProviderSettlementDraft; expectedRevision: string; operationKey: string }) => input)
 .handler(async ({ data, context }): Promise<ProviderActionOutcome> => {
  const denied = guardMutation(context, data.csrf)
  if (denied) return { status: denied, ok: false, uncertain: false, problem: null }
  const parsed = parseSettlementLines(data.draft)
  if (parsed.invalid) return { status: 422, ok: false, uncertain: false, problem: null, code: 'lines' }
  const payload = {
   accountId: data.draft.accountId,
   settledOn: data.draft.settledOn,
   lines: parsed.payload,
   amount: data.draft.amount,
   currency: data.draft.currency,
   reference: data.draft.reference,
   reason: data.draft.reason,
   collectionIds: data.collectionIds,
   expectedRevision: data.expectedRevision,
   operationKey: data.operationKey,
  }
  const response = await postProvider(context, `/_internal/ui/v1/workspaces/${data.workspaceId}/finance/provider-settlements`, data.csrf, payload)
  return responseOutcome(response)
 })

export type ProviderCollectionsPageResult =
 | { kind: 'ok'; data: ProviderCollections }
 | { kind: 'signed-out' }
 | { kind: 'error'; status: number }

export const loadProviderCollectionsPage = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
 .validator((input: { workspaceId: number; after: string }) => input)
 .handler(async ({ data, context }): Promise<ProviderCollectionsPageResult> => {
  if (!context.session) return { kind: 'signed-out' }
  const response = await fetchAuthed(context, { path: `${providerPath(data.workspaceId)}?${new URLSearchParams({ after: data.after })}`, method: 'GET' }).catch(() => undefined)
  if (!response) return { kind: 'error', status: 502 }
  if (response.status === 401) { clearSessionCookies(); return { kind: 'signed-out' } }
  if (!response.ok) return { kind: 'error', status: response.status }
  try { return { kind: 'ok', data: await response.json() as ProviderCollections } } catch { return { kind: 'error', status: 502 } }
 })
