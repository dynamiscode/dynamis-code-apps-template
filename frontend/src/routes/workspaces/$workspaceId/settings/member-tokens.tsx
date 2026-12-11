import { NativeSelect } from '../../../../components/ui/native-select'
import { Alert } from '../../../../components/ui/alert'
import { Badge } from '../../../../components/ui/badge'
import { Button } from '../../../../components/ui/button'
import { Input } from '../../../../components/ui/input'
import { useAppForm } from '../../../../lib/app-form'
import { useRef, useState } from 'react'
import { createFileRoute, getRouteApi, Link } from '@tanstack/react-router'
import { useSuspenseQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import {
  createWorkspaceMemberToken,
  workspaceMemberTokensOptions,
  revokeWorkspaceMemberToken,
  updateWorkspaceMemberToken,
  type WorkspaceMemberTokenActionOutcome,
} from '../../../../server/workspace-member-tokens'
import { handleWorkspaceTokenForm } from '../../../../server/workspace-token-form'
import { z } from 'zod'

type Locale = 'en' | 'es'

const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Member API tokens',
    subtitle: 'Access & integrations',
    tokensLink: 'API tokens',
    signedOut: 'You are signed out.',
    home: 'Go home',
    denied: 'Member tokens are not available.',
    deniedBody: 'You do not have permission to manage member tokens in this workspace.',
    saved: 'Changes saved.',
    processed: 'Request processed. This does not confirm whether a change was made.',
    secretWarning: 'Copy this token now. It will not be shown again.',
    blindWarning:
      'Changes are processed without revealing whether the member or token exists. New secrets are not shown without member read access.',
    view: 'View tokens',
    list: 'Member tokens',
    empty: 'No tokens for this member. Create one below.',
    createError:
      'Could not create the token. Check the member, name and future expiry. Each scope must be held by both you and the member, and listed only once.',
    updateError:
      'Could not update the token. Check the member and active token ID. Each scope must be held by both you and the member, and listed only once.',
    revokeError: 'Could not revoke the token. Check the member and active token ID, then try again.',
    revoked: 'Revoked',
    createTitle: 'Create member token',
    name: 'Token name',
    scopes: 'Scopes (space separated)',
    expiry: 'Expires on (optional)',
    create: 'Create token',
    updateTitle: 'Update token scopes',
    tokenId: 'Token ID',
    update: 'Update scopes',
    revokeTitle: 'Revoke member token',
    revoke: 'Revoke token',
    member: 'Member',
    selectMember: 'Select a member',
    memberId: 'Member ID',
    notFound: 'The requested member was not found.',
  },
  es: {
    title: 'Tokens API de miembros',
    subtitle: 'Acceso e integraciones',
    tokensLink: 'Tokens de API',
    signedOut: 'Has cerrado sesión.',
    home: 'Ir al inicio',
    denied: 'Los tokens de miembros no están disponibles.',
    deniedBody:
      'No tienes permiso para administrar tokens de miembros en este espacio de trabajo.',
    saved: 'Cambios guardados.',
    processed: 'Solicitud procesada. Esto no confirma si se realizó algún cambio.',
    secretWarning: 'Copia este token ahora. No se volverá a mostrar.',
    blindWarning:
      'Los cambios se procesan sin revelar si existe el miembro o el token. Los secretos nuevos no se muestran sin acceso de lectura a miembros.',
    view: 'Ver tokens',
    list: 'Tokens del miembro',
    empty: 'Este miembro no tiene tokens. Crea uno abajo.',
    createError:
      'No se pudo crear el token. Revisa el miembro, el nombre y la fecha de caducidad futura. Cada permiso debe pertenecer tanto a ti como al miembro y aparecer una sola vez.',
    updateError:
      'No se pudo actualizar el token. Revisa el miembro y el ID del token activo. Cada permiso debe pertenecer tanto a ti como al miembro y aparecer una sola vez.',
    revokeError:
      'No se pudo revocar el token. Revisa el miembro y el ID del token activo y vuelve a intentarlo.',
    revoked: 'Revocado',
    createTitle: 'Crear token de miembro',
    name: 'Nombre del token',
    scopes: 'Permisos (separados por espacios)',
    expiry: 'Fecha de caducidad (opcional)',
    create: 'Crear token',
    updateTitle: 'Actualizar permisos del token',
    tokenId: 'ID del token',
    update: 'Actualizar permisos',
    revokeTitle: 'Revocar token de miembro',
    revoke: 'Revocar token',
    member: 'Miembro',
    selectMember: 'Selecciona un miembro',
    memberId: 'ID del miembro',
    notFound: 'No se encontró al miembro solicitado.',
  },
}

// catch+prefault: missing/invalid -> undefined (key always present, as manual validator).
const memberTokensSearchSchema = z.object({
  member_id: z.coerce.number().int().positive().optional().catch(undefined).prefault(undefined),
})

type MemberTokensSearch = z.infer<typeof memberTokensSearchSchema>

type MemberTokenAction = 'create' | 'update' | 'revoke'

const rootApi = getRouteApi('__root__')

// ROUTER-16 pattern (audit/currencies): outlet-local skeleton; the root
// AppShell chrome stays mounted while this route's loader/suspense settles.
function RoutePending() {
  return (
    <div aria-busy="true" className="mx-auto max-w-xl p-6">
      <div className="h-8 w-48 animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <div className="mt-4 h-24 w-full animate-pulse rounded-md bg-muted" aria-hidden="true" />
      <span className="sr-only">Loading…</span>
    </div>
  )
}

export const Route = createFileRoute('/workspaces/$workspaceId/settings/member-tokens')({
  server: { handlers: { POST: ({ request, params }) => handleWorkspaceTokenForm(request, Number(params.workspaceId), 'member-tokens') } },
  validateSearch: memberTokensSearchSchema,
  loaderDeps: ({ search }: { search: MemberTokensSearch }) => search,
  loader: async ({ params, deps, context }: { params: { workspaceId: string }; deps: MemberTokensSearch; context: { queryClient: QueryClient } }) => {
    // QUERY-17: member tokens is critical page data, so await (no .catch
    // noop); identity is workspaceId + validated member_id (loaderDeps).
    return context.queryClient.query(workspaceMemberTokensOptions({ workspaceId: Number(params.workspaceId), memberId: deps.member_id }))
  },
  pendingComponent: RoutePending,
  component: MemberTokensPage,
})

function MemberTokensPage() {
  // QUERY-10 (audit pattern): this loader has no invalid-id guard (it
  // prefetches Number(params.workspaceId) unconditionally), so there is no
  // never-prefetched case to branch; every id renders via
  // MemberTokensContent, whose options (workspaceId + validated
  // member_id identity in the key) the loader already prefetched through
  // queryClient.query (awaited, mandatory above), so the suspense read
  // resolves synchronously on SSR and on client navigation alike.
  // signed-out/denied arrive as resolved values, not throws, so their
  // branches below render unchanged; only a failed load throws, to the
  // same boundary as the loader await.
  return <MemberTokensContent />
}

function MemberTokensContent() {
  const params = Route.useParams()
  const search = Route.useSearch()
  const { data } = useSuspenseQuery(
    workspaceMemberTokensOptions({ workspaceId: Number(params.workspaceId), memberId: search.member_id }),
  )
  const queryClient = useQueryClient()
  const [secret, setSecret] = useState<string | null>(null)
  const [savedKind, setSavedKind] = useState<'saved' | 'processed' | null>(null)
  const [actionError, setActionError] = useState<{ action: MemberTokenAction; text: string } | null>(
    null,
  )
  const errorRef = useRef<HTMLDivElement>(null)
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user?.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]

  const ctx = data.status === 'ok' ? data.memberTokens : null
  const csrfToken = data.status === 'ok' ? (data.csrf ?? '') : ''
  const workspaceId = ctx?.workspaceId ?? 0
  const base = `/workspaces/${workspaceId}`
  const pagePath = `${base}/settings/member-tokens`

  const actionErrorText = (action: MemberTokenAction) =>
    action === 'create' ? labels.createError : action === 'update' ? labels.updateError : labels.revokeError

  const problemText = (problem: { code?: string; detail?: string } | null, action: MemberTokenAction) => {
    switch (problem?.code) {
      case 'member-token-create-failed':
        return labels.createError
      case 'member-token-update-failed':
        return labels.updateError
      case 'member-token-revoke-failed':
        return labels.revokeError
      case 'member-token-not-found':
        return labels.notFound
      case 'member-tokens-denied':
        return labels.deniedBody
      case 'member-token-invalid':
        return actionErrorText(action)
      default:
        return problem?.detail ?? actionErrorText(action)
    }
  }

  const showError = (action: MemberTokenAction, text: string) => {
    setSavedKind(null)
    setActionError({ action, text })
    requestAnimationFrame(() => errorRef.current?.focus())
  }

  async function runAction(action: MemberTokenAction, call: () => Promise<WorkspaceMemberTokenActionOutcome>) {
    try {
      const result = await call()
      if (result.status === 401) {
        window.location.href = `/login?return_to=${encodeURIComponent(pagePath)}`
        return
      }
      if (result.problem) {
        showError(action, problemText(result.problem, action))
        return
      }
      setActionError(null)
      if (result.result?.secret) setSecret(result.result.secret)
      setSavedKind(ctx?.blind ? 'processed' : 'saved')
      await queryClient.invalidateQueries({ queryKey: ['workspace-member-tokens', { workspaceId: Number(params.workspaceId), memberId: search.member_id }] })
    } catch {
      showError(action, actionErrorText(action))
    }
  }

  const createForm = useAppForm({
    defaultValues: { memberId: String(ctx?.selectedMemberId || ''), name: '', scopes: '', expiresAt: '' },
    onSubmit: async ({ value }) => {
      setSecret(null)
      await runAction('create', () =>
        createWorkspaceMemberToken({
          data: {
            workspaceId,
            body: { memberId: Number(value.memberId), name: value.name, scopes: value.scopes, expiresAt: value.expiresAt },
            csrf: csrfToken,
          },
        }),
      )
    },
  })
  const updateForm = useAppForm({
    defaultValues: { memberId: String(ctx?.selectedMemberId || ''), tokenId: '', scopes: '' },
    onSubmit: async ({ value }) => {
      setSecret(null)
      await runAction('update', () =>
        updateWorkspaceMemberToken({
          data: {
            workspaceId,
            body: { memberId: Number(value.memberId), tokenId: Number(value.tokenId), scopes: value.scopes },
            csrf: csrfToken,
          },
        }),
      )
    },
  })
  const revokeForm = useAppForm({
    defaultValues: { memberId: String(ctx?.selectedMemberId || ''), tokenId: '' },
    onSubmit: async ({ value }) => {
      setSecret(null)
      await runAction('revoke', () =>
        revokeWorkspaceMemberToken({
          data: {
            workspaceId,
            body: { memberId: Number(value.memberId), tokenId: Number(value.tokenId) },
            csrf: csrfToken,
          },
        }),
      )
    },
  })

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className="text-2xl font-bold">{labels.signedOut}</h1>
        <p className="mt-2">
          <Link className="cursor-pointer underline" to="/">
            {labels.home}
          </Link>
        </p>
      </main>
    )
  }
  if (data.status === 'denied' || data.status !== 'ok') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }
  if (!ctx) return null

  const targetField = (id: string) =>
    ctx.blind ? (
      <div className="mt-4">
        <label htmlFor={id} className="block font-medium">
          {labels.memberId}
        </label>
        <Input
          id={id}
          name="member_id"
          type="number"
          min={1}
          required
          className="mt-1 min-h-11 w-full max-w-md"
        />
      </div>
    ) : (
      <div className="mt-4">
        <label htmlFor={id} className="block font-medium">
          {labels.member}
        </label>
        <NativeSelect
          id={id}
          name="member_id"
          required
          defaultValue={String(ctx.selectedMemberId || '')}
          className="mt-1 min-h-11 w-full max-w-md"
        >
          <option value="">{labels.selectMember}</option>
          {ctx.members.map((member) => (
            <option key={member.id} value={member.id}>
              {member.email}
            </option>
          ))}
        </NativeSelect>
      </div>
    )

  const errorAlert = (action: MemberTokenAction) =>
    actionError?.action === action ? (
      <Alert variant="destructive" ref={errorRef} tabIndex={-1} role="alert" className="mt-4 outline-none">
        <span>{actionError.text}</span>
      </Alert>
    ) : null

  return (
    <div className="flex flex-col gap-8">
      <header>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
        <p className="mt-1 text-sm opacity-80">{labels.subtitle}</p>
      </header>

      <p>
        <Link className="cursor-pointer underline" to="/workspaces/$workspaceId/settings/tokens" params={{ workspaceId: String(workspaceId) }}>
          {labels.tokensLink}
        </Link>
      </p>

      {savedKind ? (
        <Alert variant="success" role="status" >
          <span>{savedKind === 'saved' ? labels.saved : labels.processed}</span>
        </Alert>
      ) : null}
      {secret ? (
        <Alert variant="warning" role="alert" className="flex-col items-start">
          <p>{labels.secretWarning}</p>
          <code className="break-all">{secret}</code>
        </Alert>
      ) : null}
      {ctx.blind ? <p className="text-sm opacity-80">{labels.blindWarning}</p> : null}

      {!ctx.blind ? (
        <>
          <form method="get" action={pagePath}>
            {targetField('view-member')}
            <Button type="submit" variant="outline" className="mt-4 min-h-11 w-full sm:w-auto">
              {labels.view}
            </Button>
          </form>
          {ctx.selectedMemberId ? (
            <section aria-labelledby="member-token-list-title">
              <h2 id="member-token-list-title" className="text-lg font-semibold">
                {labels.list}
              </h2>
              {ctx.tokens.length === 0 ? (
                <p className="mt-2 text-sm opacity-80">{labels.empty}</p>
              ) : (
                <ul className="mt-2 flex flex-col gap-2">
                  {ctx.tokens.map((token) => (
                    <li key={token.id} className="flex flex-wrap items-center gap-2">
                      <strong>{token.name}</strong>
                      <code>{token.id}</code>
                      {token.scopes.map((scope) => (
                        <Badge key={scope}>
                          <code>{scope}</code>
                        </Badge>
                      ))}
                      {token.revokedAt ? <Badge variant="destructive" >{labels.revoked}</Badge> : null}
                    </li>
                  ))}
                </ul>
              )}
            </section>
          ) : null}
        </>
      ) : null}

      <section aria-labelledby="member-token-create-title" className="flex flex-col rounded-2xl bg-background shadow-xl">
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h2 id="member-token-create-title" className="text-lg font-semibold">
            {labels.createTitle}
          </h2>
          {errorAlert('create')}
          <form method="post" action={pagePath} onSubmit={(event) => { event.preventDefault(); void createForm.handleSubmit() }}>
            <input type="hidden" name="csrf" value={csrfToken} />
            <input type="hidden" name="action" value="create" />
            <div className="mt-4">
              <createForm.AppField name="memberId">
                {(field) => ctx.blind ? (
                  <field.TextField id="create-member" name="member_id" type="number" min={1} required label={labels.memberId} labelClassName="block font-medium" className="mt-1 min-h-11 w-full max-w-md" />
                ) : (
                  <field.NativeSelectField id="create-member" name="member_id" required label={labels.member} labelClassName="block font-medium" className="mt-1 min-h-11 w-full max-w-md">
                    <option value="">{labels.selectMember}</option>
                    {ctx.members.map((member) => (
                      <option key={member.id} value={member.id}>{member.email}</option>
                    ))}
                  </field.NativeSelectField>
                )}
              </createForm.AppField>
            </div>
            <div className="mt-4">
              <createForm.AppField name="name">
                {(field) => <field.TextField id="member-token-name" name="name" type="text" required maxLength={100} label={labels.name} labelClassName="block font-medium" className="mt-1 min-h-11 w-full max-w-md" />}
              </createForm.AppField>
            </div>
            <div className="mt-4">
              <createForm.AppField name="scopes">
                {(field) => <field.TextField id="member-token-scopes-create" name="scopes" type="text" required label={labels.scopes} labelClassName="block font-medium" className="mt-1 min-h-11 w-full max-w-md" />}
              </createForm.AppField>
            </div>
            <div className="mt-4">
              <createForm.AppField name="expiresAt">
                {(field) => <field.TextField id="member-token-expiry" name="expires_at" type="date" label={labels.expiry} labelClassName="block font-medium" className="mt-1 min-h-11 w-full max-w-md" />}
              </createForm.AppField>
            </div>
            <createForm.SubmitButton className="mt-4 min-h-11 w-full sm:w-auto">
              {labels.create}
            </createForm.SubmitButton>
          </form>
        </div>
      </section>

      <section aria-labelledby="member-token-update-title" className="flex flex-col rounded-2xl bg-background shadow-xl">
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h2 id="member-token-update-title" className="text-lg font-semibold">
            {labels.updateTitle}
          </h2>
          {errorAlert('update')}
          <form method="post" action={pagePath} onSubmit={(event) => { event.preventDefault(); void updateForm.handleSubmit() }}>
            <input type="hidden" name="csrf" value={csrfToken} />
            <input type="hidden" name="action" value="update" />
            <div className="mt-4">
              <updateForm.AppField name="memberId">
                {(field) => ctx.blind ? (
                  <field.TextField id="update-member" name="member_id" type="number" min={1} required label={labels.memberId} labelClassName="block font-medium" className="mt-1 min-h-11 w-full max-w-md" />
                ) : (
                  <field.NativeSelectField id="update-member" name="member_id" required label={labels.member} labelClassName="block font-medium" className="mt-1 min-h-11 w-full max-w-md">
                    <option value="">{labels.selectMember}</option>
                    {ctx.members.map((member) => (
                      <option key={member.id} value={member.id}>{member.email}</option>
                    ))}
                  </field.NativeSelectField>
                )}
              </updateForm.AppField>
            </div>
            <div className="mt-4">
              <updateForm.AppField name="tokenId">
                {(field) => <field.TextField id="member-token-update-id" name="token_id" type="number" required label={labels.tokenId} labelClassName="block font-medium" className="mt-1 min-h-11 w-full max-w-md" />}
              </updateForm.AppField>
            </div>
            <div className="mt-4">
              <updateForm.AppField name="scopes">
                {(field) => <field.TextField id="member-token-scopes-update" name="scopes" type="text" required label={labels.scopes} labelClassName="block font-medium" className="mt-1 min-h-11 w-full max-w-md" />}
              </updateForm.AppField>
            </div>
            <updateForm.SubmitButton className="mt-4 min-h-11 w-full sm:w-auto">
              {labels.update}
            </updateForm.SubmitButton>
          </form>
        </div>
      </section>

      <section aria-labelledby="member-token-revoke-title" className="flex flex-col rounded-2xl bg-background shadow-xl">
        <div className="flex flex-col gap-2 p-6 sm:p-8">
          <h2 id="member-token-revoke-title" className="text-lg font-semibold">
            {labels.revokeTitle}
          </h2>
          {errorAlert('revoke')}
          <form method="post" action={pagePath} onSubmit={(event) => { event.preventDefault(); void revokeForm.handleSubmit() }}>
            <input type="hidden" name="csrf" value={csrfToken} />
            <input type="hidden" name="action" value="revoke" />
            <div className="mt-4">
              <revokeForm.AppField name="memberId">
                {(field) => ctx.blind ? (
                  <field.TextField id="revoke-member" name="member_id" type="number" min={1} required label={labels.memberId} labelClassName="block font-medium" className="mt-1 min-h-11 w-full max-w-md" />
                ) : (
                  <field.NativeSelectField id="revoke-member" name="member_id" required label={labels.member} labelClassName="block font-medium" className="mt-1 min-h-11 w-full max-w-md">
                    <option value="">{labels.selectMember}</option>
                    {ctx.members.map((member) => (
                      <option key={member.id} value={member.id}>{member.email}</option>
                    ))}
                  </field.NativeSelectField>
                )}
              </revokeForm.AppField>
            </div>
            <div className="mt-4">
              <revokeForm.AppField name="tokenId">
                {(field) => <field.TextField id="member-token-revoke-id" name="token_id" type="number" required label={labels.tokenId} labelClassName="block font-medium" className="mt-1 min-h-11 w-full max-w-md" />}
              </revokeForm.AppField>
            </div>
            <revokeForm.SubmitButton variant="destructive" className="mt-4 min-h-11 w-full sm:w-auto">
              {labels.revoke}
            </revokeForm.SubmitButton>
          </form>
        </div>
      </section>
    </div>
  )
}
