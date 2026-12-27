import { createServerFn } from '@tanstack/react-start'
import { z } from 'zod'
import { fetchAuthed, mutateAuthed } from './private-ui'
import { sessionMiddleware } from './middleware'
import { clearSessionCookies } from './session'

const paymentPreview = z.object({ currency: z.string().min(1), effectiveOn: z.string().min(1), amount: z.string().min(1), accountBefore: z.string().min(1), accountBeforeMinor: z.string().regex(/^-?\d+$/), accountRevision: z.string().min(1), accountAfter: z.string().min(1), cardBefore: z.string().min(1), cardAfter: z.string().min(1), revision: z.number().int() })
const statementPreview = z.object({ currency: z.string().min(1), statementOn: z.string().min(1), calculatedBalance: z.string().min(1), issuerBalance: z.string().min(1), difference: z.string().min(1), mismatch: z.boolean(), availableCredit: z.string(), annualRate: z.string(), minimumPayment: z.string(), dueOn: z.string(), reference: z.string(), adjustmentType: z.string(), categoryId: z.string(), classification: z.string(), reason: z.string(), revision: z.number().int() })

export type CardStatementKind = 'cardPayment' | 'cardStatement'

export type CardStatementDraft = {
  accountId?: string
  amount?: string
  effectiveOn?: string
  reference?: string
  reason?: string
  statementOn?: string
  issuerBalance?: string
  availableCredit?: string
  annualRate?: string
  minimumPayment?: string
  dueOn?: string
  adjustmentType?: string
  categoryId?: string
  classification?: string
  operationKey: string
}

export type CardStatementFormOutcome =
  | { status: 'ok'; accounts?: { id: string; name: string; currency: string }[]; categories?: { id: string; name: string; archived: boolean }[]; warning?: string }
  | { status: 'error'; statusCode: number; message: string }

export type CardStatementReviewRow = { label: string; value: string }

export type CardStatementReview = {
  currency: string
  rows: CardStatementReviewRow[]
  note: string
  needsAdjustment: boolean
  difference?: string
  adjustmentAlert?: string
  preconditions: { revision: number; expectedAccountBalanceMinor?: string; expectedAccountRevision?: string }
}

export type CardStatementReviewOutcome =
  | { status: 'review'; review: CardStatementReview }
  | { status: 'error'; statusCode: number; message: string }

export type CardStatementSaveOutcome =
  | { status: 'saved' }
  | { status: 'error'; statusCode: number; message: string }
  | { status: 'unknown'; statusCode: number; message: string }

const base = (workspace: number) => `/_internal/ui/v1/workspaces/${workspace}/finance/cards`

function translator(locale: string) {
  const es = locale === 'es'
  return (en: string, spanish: string) => es ? spanish : en
}

function kindError(t: (en: string, spanish: string) => string, payment: boolean, status: number) {
  return status === 409
    ? payment
      ? t('The payment could not be recorded or reviewed. The card or account may have changed, the amount may exceed the card debt or bank funds, or the date or account may be unavailable. Check your retained draft and review current values again.', 'No se pudo registrar ni revisar el pago. La tarjeta o la cuenta pueden haber cambiado, el importe puede superar la deuda o los fondos, o la fecha o la cuenta pueden no estar disponibles. Revisa el borrador conservado y los valores actuales.')
      : t('The card, account or statement changed. Review current values and your retained draft.', 'La tarjeta, la cuenta o el extracto cambió. Revisa los valores actuales y el borrador conservado.')
    : status === 403 || status === 404
      ? t('This action or account is unavailable. Your draft is retained.', 'Esta acción o cuenta no está disponible. Se conserva el borrador.')
      : status === 401
        ? t('Your session ended. Keep your draft and sign in again.', 'Tu sesión terminó. Conserva el borrador e inicia sesión de nuevo.')
        : payment
          ? t('Check the amount, dates and required details. Your draft is retained.', 'Revisa el importe, las fechas y los datos obligatorios. Se conserva el borrador.')
          : t('Enter valid balances, available credit, dates and reference. A mismatch requires a compatible adjustment and reason; interest and fees also require a category and classification. Matching balances require none of these. Your draft is retained.', 'Introduce saldos, crédito disponible, fechas y referencia válidos. Una diferencia requiere un ajuste compatible y un motivo; intereses y comisiones también requieren categoría y clasificación. Los saldos iguales no requieren estos datos. Se conserva el borrador.')
}

export const loadCardStatementForm = createServerFn({ method: 'GET' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; cardId: string; kind: CardStatementKind; locale: string }) => input)
  .handler(async ({ data, context }): Promise<CardStatementFormOutcome> => {
    const t = translator(data.locale)
    const payment = data.kind === 'cardPayment'
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1) {
      return { status: 'error', statusCode: 403, message: t('Request denied.', 'Solicitud denegada.') }
    }
    try {
      const response = await fetchAuthed(context, { path: `${base(data.workspaceId)}/${encodeURIComponent(data.cardId)}`, method: 'GET' })
      if (!response.ok) return { status: 'error', statusCode: response.status, message: kindError(t, payment, response.status) }
      const current = z.object({ canPay: z.boolean(), canConfirmStatement: z.boolean() }).safeParse(await response.json())
      if (!current.success || !(payment ? current.data.canPay : current.data.canConfirmStatement)) {
        return { status: 'error', statusCode: 403, message: kindError(t, payment, 403) }
      }
    } catch {
      return { status: 'error', statusCode: 502, message: t('Card details are unavailable.', 'Los datos de la tarjeta no están disponibles.') }
    }
    if (payment) {
      try {
        const accounts: { id: string; name: string; currency: string }[] = []
        let pageNumber = 1
        let hasNext = true
        while (hasNext && pageNumber <= 10000) {
          const response = await fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${data.workspaceId}/finance/accounts?page=${pageNumber}`, method: 'GET' })
          if (!response.ok) throw new Error('Accounts unavailable')
          const list = z.object({ accounts: z.array(z.object({ id: z.string(), name: z.string(), currency: z.string(), archived: z.boolean() })), canRead: z.boolean(), hasNext: z.boolean() }).parse(await response.json())
          if (!list.canRead) throw new Error('Accounts unavailable')
          for (const account of list.accounts) if (!account.archived) accounts.push({ id: account.id, name: account.name, currency: account.currency })
          hasNext = list.hasNext
          pageNumber++
        }
        return { status: 'ok', accounts }
      } catch {
        return { status: 'ok', accounts: [], warning: t('Accounts are unavailable. Your draft is retained.', 'Las cuentas no están disponibles. Se conserva el borrador.') }
      }
    }
    try {
      const response = await fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/transactions/categories`, method: 'GET' })
      if (!response.ok) throw new Error('Categories unavailable')
      const parsed = z.object({ categories: z.array(z.object({ id: z.string(), name: z.string(), archived: z.boolean() })) }).parse(await response.json())
      return { status: 'ok', categories: parsed.categories }
    } catch {
      return { status: 'ok', categories: [], warning: t('Expense categories are unavailable. Your draft is retained.', 'Las categorías de gastos no están disponibles. Se conserva el borrador.') }
    }
  })

export const previewCardStatement = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; cardId: string; csrf: string; locale: string; kind: CardStatementKind; draft: CardStatementDraft }) => input)
  .handler(async ({ data, context }): Promise<CardStatementReviewOutcome> => {
    const t = translator(data.locale)
    const payment = data.kind === 'cardPayment'
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1 || !data.csrf || data.csrf !== context.csrfCookie) {
      return { status: 'error', statusCode: 403, message: t('Request denied.', 'Solicitud denegada.') }
    }
    const draft = data.draft
    const api = `${base(data.workspaceId)}/${encodeURIComponent(data.cardId)}/${payment ? 'payments' : 'statements'}`
    const fail = (status: number, message: string): CardStatementReviewOutcome => ({ status: 'error', statusCode: status, message })
    const error = (status: number) => kindError(t, payment, status)
    const body = (revision: number) => payment
      ? { accountId: draft.accountId ?? '', amount: draft.amount ?? '', effectiveOn: draft.effectiveOn ?? '', reference: draft.reference ?? '', reason: draft.reason ?? '', operationKey: draft.operationKey, revision, expectedAccountBalanceMinor: '', expectedAccountRevision: '' }
      : { statementOn: draft.statementOn ?? '', issuerBalance: draft.issuerBalance ?? '', availableCredit: draft.availableCredit ?? '', annualRate: draft.annualRate ?? '', minimumPayment: draft.minimumPayment ?? '', dueOn: draft.dueOn ?? '', reference: draft.reference ?? '', adjustmentType: draft.adjustmentType ?? '', categoryId: draft.categoryId ?? '', classification: draft.classification ?? '', reason: draft.reason ?? '', operationKey: draft.operationKey, revision }
    try {
      const currentResponse = await fetchAuthed(context, { path: `${base(data.workspaceId)}/${encodeURIComponent(data.cardId)}`, method: 'GET' })
      if (!currentResponse.ok) return fail(currentResponse.status, error(currentResponse.status))
      const current = z.object({ card: z.object({ revision: z.number().int() }), canPay: z.boolean(), canConfirmStatement: z.boolean() }).safeParse(await currentResponse.json())
      if (!current.success) return fail(502, t('Card details are unavailable. Your draft is retained.', 'Los datos de la tarjeta no están disponibles. Se conserva el borrador.'))
      if (!(payment ? current.data.canPay : current.data.canConfirmStatement)) return fail(403, error(403))
      const previewResponse = await mutateAuthed<unknown>(
        context,
        { path: `${api}/preview`, csrf: data.csrf, body: body(current.data.card.revision) },
        { onUnauthorized: () => clearSessionCookies() },
      )
      if (previewResponse.status < 200 || previewResponse.status >= 300) return fail(previewResponse.status, error(previewResponse.status))
      const parsed = payment ? paymentPreview.safeParse(previewResponse.result) : statementPreview.safeParse(previewResponse.result)
      if (!parsed.success) return fail(502, t('Preview is unavailable. Your draft is retained.', 'La vista previa no está disponible. Se conserva el borrador.'))
      if (payment && 'accountBefore' in parsed.data) {
        const accountResponse = await fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${data.workspaceId}/finance/accounts/${encodeURIComponent(draft.accountId ?? '')}`, method: 'GET' })
        if (!accountResponse.ok) return fail(accountResponse.status, error(accountResponse.status))
        const account = z.object({ account: z.object({ name: z.string().min(1), currency: z.string().min(1) }) }).safeParse(await accountResponse.json())
        if (!account.success || account.data.account.currency !== parsed.data.currency) return fail(502, t('Account details are unavailable. Your draft is retained.', 'Los datos de la cuenta no están disponibles. Se conserva el borrador.'))
        return {
          status: 'review',
          review: {
            currency: parsed.data.currency,
            rows: [
              { label: t('Bank account', 'Cuenta bancaria'), value: account.data.account.name },
              { label: t('Payment amount', 'Importe del pago'), value: parsed.data.amount },
              { label: t('Payment date', 'Fecha del pago'), value: parsed.data.effectiveOn },
              { label: t('Account balance before', 'Saldo anterior de la cuenta'), value: parsed.data.accountBefore },
              { label: t('Account balance after', 'Saldo posterior de la cuenta'), value: parsed.data.accountAfter },
              { label: t('Card liability before', 'Deuda anterior de la tarjeta'), value: parsed.data.cardBefore },
              { label: t('Card liability after', 'Deuda posterior de la tarjeta'), value: parsed.data.cardAfter },
              { label: t('Reference', 'Referencia'), value: draft.reference || t('None', 'Ninguno') },
              { label: t('Reason', 'Motivo'), value: draft.reason || t('None', 'Ninguno') },
            ],
            note: t('This records a payment in the ledger. It does not send money to the issuer.', 'Esto registra un pago en el libro. No envía dinero al emisor.'),
            needsAdjustment: false,
            preconditions: { revision: parsed.data.revision, expectedAccountBalanceMinor: parsed.data.accountBeforeMinor, expectedAccountRevision: parsed.data.accountRevision },
          },
        }
      }
      if ('calculatedBalance' in parsed.data) {
        const p = parsed.data
        const needsAdjustment = p.mismatch && (!p.adjustmentType || !p.reason.trim() || (['interest', 'fee'].includes(p.adjustmentType) && (!p.categoryId || !p.classification)))
        let categoryName = ''
        if (p.categoryId) {
          const response = await fetchAuthed(context, { path: `/_internal/ui/v1/workspaces/${data.workspaceId}/settings/transactions/categories`, method: 'GET' })
          if (!response.ok) return fail(response.status, error(response.status))
          const categories = z.object({ categories: z.array(z.object({ id: z.string(), name: z.string(), archived: z.boolean() })) }).safeParse(await response.json())
          const category = categories.success ? categories.data.categories.find(item => item.id === p.categoryId && !item.archived) : undefined
          if (!category) return fail(409, t('The expense category is unavailable. Your draft is retained.', 'La categoría de gasto no está disponible. Se conserva el borrador.'))
          categoryName = category.name
        }
        const adjustmentLabel = p.adjustmentType === 'interest' ? t('Interest', 'Interés') : p.adjustmentType === 'fee' ? t('Fee', 'Comisión') : p.adjustmentType === 'charge_correction' ? t('Charge correction', 'Corrección de cargo') : ''
        return {
          status: 'review',
          review: {
            currency: parsed.data.currency,
            difference: p.difference,
            rows: [
              { label: t('Statement date', 'Fecha del extracto'), value: p.statementOn },
              { label: t('Calculated balance', 'Saldo calculado'), value: p.calculatedBalance },
              { label: t('Issuer balance', 'Saldo del emisor'), value: p.issuerBalance },
              { label: t('Difference', 'Diferencia'), value: p.difference },
              { label: t('Available credit', 'Crédito disponible'), value: p.availableCredit || t('None', 'Ninguno') },
              { label: t('Annual rate (informational)', 'Tasa anual (informativa)'), value: p.annualRate || t('None', 'Ninguno') },
              { label: t('Issuer minimum payment (informational)', 'Pago mínimo del emisor (informativo)'), value: p.minimumPayment || t('None', 'Ninguno') },
              { label: t('Minimum payment due date', 'Fecha de vencimiento del pago mínimo'), value: p.dueOn || t('None', 'Ninguno') },
              { label: t('Support reference', 'Referencia de respaldo'), value: p.reference || t('None', 'Ninguno') },
              ...(p.adjustmentType && !needsAdjustment ? [
                { label: t('Adjustment type', 'Tipo de ajuste'), value: adjustmentLabel || t('None', 'Ninguno') },
                { label: t('Expense category', 'Categoría de gasto'), value: categoryName || t('None', 'Ninguno') },
                { label: t('Expense classification', 'Clasificación del gasto'), value: p.classification === 'fixed' ? t('Fixed', 'Fijo') : p.classification === 'variable' ? t('Variable', 'Variable') : t('None', 'Ninguno') },
                { label: t('Mismatch reason', 'Motivo de la diferencia'), value: p.reason || t('None', 'Ninguno') },
                { label: t('Remaining difference after adjustment', 'Diferencia tras el ajuste'), value: '0' },
              ] : []),
            ],
            note: t('The annual rate and minimum payment are informational. The minimum is not the full principal. Comparing a statement does not reverse a payment.', 'La tasa anual y el pago mínimo son informativos. El mínimo no es el capital total. Comparar un extracto no revierte un pago.'),
            needsAdjustment,
            adjustmentAlert: needsAdjustment ? t('Explain the difference before confirming. No adjustment has been recorded.', 'Explica la diferencia antes de confirmar. Aún no se ha registrado ningún ajuste.') : undefined,
            preconditions: { revision: parsed.data.revision },
          },
        }
      }
      return fail(502, t('Preview is unavailable. Your draft is retained.', 'La vista previa no está disponible. Se conserva el borrador.'))
    } catch {
      return fail(502, t('Preview is unavailable. Your draft is retained.', 'La vista previa no está disponible. Se conserva el borrador.'))
    }
  })

export const saveCardStatement = createServerFn({ method: 'POST' }).middleware([sessionMiddleware])
  .validator((input: { workspaceId: number; cardId: string; csrf: string; locale: string; kind: CardStatementKind; draft: CardStatementDraft; preconditions: CardStatementReview['preconditions'] }) => input)
  .handler(async ({ data, context }): Promise<CardStatementSaveOutcome> => {
    const t = translator(data.locale)
    const payment = data.kind === 'cardPayment'
    if (!Number.isSafeInteger(data.workspaceId) || data.workspaceId < 1 || !data.csrf || data.csrf !== context.csrfCookie) {
      return { status: 'error', statusCode: 403, message: t('Request denied.', 'Solicitud denegada.') }
    }
    const draft = data.draft
    const api = `${base(data.workspaceId)}/${encodeURIComponent(data.cardId)}/${payment ? 'payments' : 'statements'}`
    const body = payment
      ? { accountId: draft.accountId ?? '', amount: draft.amount ?? '', effectiveOn: draft.effectiveOn ?? '', reference: draft.reference ?? '', reason: draft.reason ?? '', operationKey: draft.operationKey, revision: Number(data.preconditions.revision), expectedAccountBalanceMinor: data.preconditions.expectedAccountBalanceMinor ?? '', expectedAccountRevision: data.preconditions.expectedAccountRevision ?? '' }
      : { statementOn: draft.statementOn ?? '', issuerBalance: draft.issuerBalance ?? '', availableCredit: draft.availableCredit ?? '', annualRate: draft.annualRate ?? '', minimumPayment: draft.minimumPayment ?? '', dueOn: draft.dueOn ?? '', reference: draft.reference ?? '', adjustmentType: draft.adjustmentType ?? '', categoryId: draft.categoryId ?? '', classification: draft.classification ?? '', reason: draft.reason ?? '', operationKey: draft.operationKey, revision: Number(data.preconditions.revision) }
    const unknown = (): CardStatementSaveOutcome => ({ status: 'unknown', statusCode: 502, message: t('The result is unknown. Retry the same request to avoid a duplicate.', 'Se desconoce el resultado. Reintenta la misma solicitud para evitar duplicados.') })
    try {
      const outcome = await mutateAuthed<unknown>(context, { path: api, csrf: data.csrf, body }, { onUnauthorized: () => clearSessionCookies() })
      if (outcome.status >= 500) return unknown()
      if (outcome.status >= 200 && outcome.status < 300) return { status: 'saved' }
      return { status: 'error', statusCode: outcome.status, message: kindError(t, payment, outcome.status) }
    } catch {
      return unknown()
    }
  })
