import { useRef, useState, type KeyboardEvent } from 'react'
import { z } from 'zod'
import { Link, createFileRoute, notFound, redirect, useNavigate } from '@tanstack/react-router'
import { FocusAlert } from '../lib/focus-alert'
import { busyFormOptions, useAppForm } from '../lib/app-form'
import { Input } from '../components/ui/input'
import type { ShellWorkspace } from '../server/private-ui-types'
import { createWorkspace } from '../server/workspace-selection'
import { createLabels, type Locale } from '../lib/locale'
import { throwSignedOut } from '../lib/auth-redirects'
import { CardShell } from '../lib/state-page'


const LABELS = createLabels({
    chooseWorkspace: 'Choose a workspace',
    chooseHint: 'Select a workspace to continue. Use the arrow keys to move between workspaces.',
    noWorkspace: 'No workspace yet',
    noWorkspaceBody: 'You do not belong to a workspace yet. Ask an administrator for an invitation, or create one below if you are permitted.',
    noWorkspaceNoCreate: 'You do not belong to a workspace yet. Ask an administrator for an invitation.',
    recoverDeleted: 'Recover a deleted workspace',
    workspaceName: 'Workspace name',
    createWorkspace: 'Create workspace',
    creating: 'Creating…',
    createFailed: 'Unable to create the workspace. Please try again.',
    role: 'Role',
}, {
    chooseWorkspace: 'Elige un espacio de trabajo',
    chooseHint: 'Selecciona un espacio de trabajo para continuar. Usa las flechas para moverte entre espacios.',
    noWorkspace: 'Aún no hay un espacio de trabajo',
    noWorkspaceBody: 'Aún no perteneces a un espacio de trabajo. Pide una invitación a un administrador o crea uno abajo si tienes permiso.',
    noWorkspaceNoCreate: 'Aún no perteneces a un espacio de trabajo. Pide una invitación a un administrador.',
    recoverDeleted: 'Recuperar un espacio de trabajo eliminado',
    workspaceName: 'Nombre del espacio de trabajo',
    createWorkspace: 'Crear espacio de trabajo',
    creating: 'Creando…',
    createFailed: 'No se pudo crear el espacio de trabajo. Inténtalo de nuevo.',
    role: 'Rol',
  })

function workspaceParam(search: Record<string, unknown>): string | undefined {
  const raw = search.workspaceId
  return typeof raw === 'string' && raw !== '' ? raw : typeof raw === 'number' ? String(raw) : undefined
}

function findMember(workspaces: ShellWorkspace[], raw: string | undefined): ShellWorkspace | undefined {
  if (!raw) return undefined
  return workspaces.find((workspace) => String(workspace.id) === raw)
}

export const Route = createFileRoute('/')({
  validateSearch: z.object({
    workspaceId: z.string().optional().catch(undefined).prefault(undefined),
    // Legacy Go picker flag: '1' shows the workspace list instead of
    // auto-redirecting a sole-workspace user (ownership back link).
    workspaces: z
      .union([z.literal('1'), z.literal(1)])
      .transform(() => '1' as const)
      .optional()
      .catch(undefined)
      .prefault(undefined),
  }),
  loaderDeps: ({ search }) => ({ workspaceId: search.workspaceId, workspaces: search.workspaces }),
  // Kept: workspaceId here is a search param (validateSearch), not a path param — params.parse does not apply.
  loader: async ({ deps, context }) => {
    const parsed = deps.workspaceId !== undefined ? Number(deps.workspaceId) : undefined
    const requested = parsed !== undefined && Number.isInteger(parsed) && parsed > 0 ? parsed : undefined
    const { shell, csrf } = context
    if (!shell) throwSignedOut({ returnTo: '/' })
    const selected = findMember(shell.workspaces, deps.workspaceId)
    if (selected) throw redirect({ href: `/workspaces/${selected.id}` })
    if (requested) throw notFound()
    if (!shell.multiWorkspaceEnabled && shell.workspaces.length === 1 && deps.workspaces !== '1') throw redirect({ href: `/workspaces/${shell.workspaces[0]!.id}` })
    return { shell, csrf }
  },
  head: () => ({ meta: [{ title: 'Select workspace' }] }),
  component: WorkspaceSelection,
})

function WorkspaceSelection() {
  const navigate = useNavigate()
  const { shell, csrf } = Route.useLoaderData()
  const { workspaces: workspacesParam } = Route.useSearch()
  const locale: Locale = shell.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const [error, setError] = useState<string | null>(null)
  const errorRef = useRef<HTMLDivElement>(null)
  const optionRefs = useRef<(HTMLAnchorElement | null)[]>([])

  const [submitBusy, setSubmitBusy] = useState<string | null>(null)
  const form = useAppForm(busyFormOptions({
    busyKey: 'submit', setBusy: setSubmitBusy,
    defaultValues: { name: '' },
    onSubmit: async (value) => {
      if (!csrf) return
      setError(null)
      try {
        const result = await createWorkspace({ data: { name: value.name.trim(), locale, csrf } })
        if (result.status === 'ok') {
          await navigate({ to: '/workspaces/$workspaceId', params: { workspaceId: String(result.workspaceId) } })
          return
        }
        setError(result.detail || labels.createFailed!)
        requestAnimationFrame(() => errorRef.current?.focus())
      } catch {
        setError(labels.createFailed!)
        requestAnimationFrame(() => errorRef.current?.focus())
      }
    },
  }))
  const submitting = submitBusy !== null

  const focusOption = (index: number) => {
    const count = shell.workspaces.length
    const wrapped = ((index % count) + count) % count
    optionRefs.current[wrapped]?.focus()
  }

  const onListKeyDown = (event: KeyboardEvent<HTMLUListElement>) => {
    const current = optionRefs.current.findIndex((el) => el === document.activeElement)
    if (current < 0) return
    if (event.key === 'ArrowDown') {
      event.preventDefault()
      focusOption(current + 1)
    } else if (event.key === 'ArrowUp') {
      event.preventDefault()
      focusOption(current - 1)
    } else if (event.key === 'Home') {
      event.preventDefault()
      focusOption(0)
    } else if (event.key === 'End') {
      event.preventDefault()
      focusOption(shell.workspaces.length - 1)
    } else if (event.key === ' ') {
      event.preventDefault()
      optionRefs.current[current]?.click()
    }
  }

  const canCreate = shell.canCreateWorkspace && csrf !== null
  const createForm = canCreate ? (
    <>
      {error ? (
        <FocusAlert ref={errorRef} role="alert" variant="destructive" className="mt-4">
          <span>{error}</span>
        </FocusAlert>
      ) : null}
      <form className="mt-4" onSubmit={(event) => { event.preventDefault(); void form.handleSubmit() }} aria-busy={submitting} data-webmcp-tool="workspace-create-v1">
        <form.AppForm>
          <form.AppField name="name">
            {(field) => (
              <label className="flex w-full flex-col" htmlFor="workspace-name">
                <span className="pb-1 font-semibold">{labels.workspaceName}</span>
                <Input
                  id="workspace-name" name="name" type="text" required maxLength={120}
                  value={field.state.value}
                  onChange={(event) => field.handleChange(event.target.value)}
                  onBlur={field.handleBlur}
                  className="min-h-11 w-full"
                />
              </label>
            )}
          </form.AppField>
          <form.SubmitButton className="mt-6 min-h-11 w-full" pendingChildren={labels.creating}>{labels.createWorkspace}</form.SubmitButton>
        </form.AppForm>
      </form>
    </>
  ) : null

  if (shell.workspaces.length > 1 || (shell.workspaces.length === 1 && (shell.multiWorkspaceEnabled || workspacesParam === '1'))) {
    return (
      <CardShell headingId="workspace-picker-heading" title={labels.chooseWorkspace} sectionClassName="rounded-lg border border-input bg-background shadow-card" innerClassName="p-6 sm:p-8">
            <p id="workspace-picker-hint" className="mt-1 text-sm text-muted-foreground">{labels.chooseHint}</p>
            <ul
              role="listbox"
              aria-labelledby="workspace-picker-heading"
              aria-describedby="workspace-picker-hint"
              className="mt-4 w-full rounded-lg bg-muted p-2"
              onKeyDown={onListKeyDown}
            >
              {shell.workspaces.map((workspace, index) => (
                <li key={String(workspace.id)} role="option" aria-selected="false">
                  <Link
                    ref={(el) => {
                      optionRefs.current[index] = el
                    }}
                    to="/workspaces/$workspaceId"
                    params={{ workspaceId: String(workspace.id) }}
                    autoFocus={index === 0}
                    className="flex min-h-11 items-center rounded-md px-3 py-2 hover:bg-muted"
                  >
                    <span className="min-w-0">
                      <strong className="block truncate">{workspace.name}</strong>
                      <span className="text-sm text-muted-foreground">
                        {labels.role}: {workspace.role}
                      </span>
                    </span>
                  </Link>
                </li>
              ))}
            </ul>
            {createForm}
      </CardShell>
    )
  }

  return (
    <CardShell headingId="workspace-empty-heading" title={labels.noWorkspace} sectionClassName="rounded-lg border border-input bg-background shadow-card" innerClassName="p-6 sm:p-8">
          <nav aria-label={locale === 'es' ? 'Acceso de cliente' : 'Customer access'} className="my-4 flex flex-col items-start border-b border-border pb-3">
            <h2 className="font-semibold">{locale === 'es' ? 'Acceso de cliente' : 'Customer access'}</h2>
            <a className="inline-flex min-h-11 items-center underline underline-offset-4" href="/my-bookings">{locale === 'es' ? 'Mis reservas' : 'My bookings'}</a>
            <a className="inline-flex min-h-11 items-center underline underline-offset-4" href="/customer-grants">{locale === 'es' ? 'Introducir código de invitación' : 'Enter invitation code'}</a>
          </nav>
          <h2 className="font-semibold">{locale === 'es' ? 'Espacios de trabajo del personal' : 'Staff workspaces'}</h2>
          <p className="mt-1">{canCreate ? labels.noWorkspaceBody : labels.noWorkspaceNoCreate}</p>
          <p className="mt-1">
            <Link className="underline underline-offset-4" to="/workspaces/recoverable">{labels.recoverDeleted}</Link>
          </p>

          {createForm}
    </CardShell>
  )
}
