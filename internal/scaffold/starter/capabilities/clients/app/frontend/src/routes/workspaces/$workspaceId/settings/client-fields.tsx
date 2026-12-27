import { defineSettingsPage } from '../../../../settings/types'
import { cardClass } from '../../../../components/ui/card'
import { alertVariants } from '../../../../components/ui/alert'
import { badgeVariants } from '../../../../components/ui/badge'
import { Select as ShadcnSelect } from '../../../../components/ui/select'
import { Input as ShadcnInput } from '../../../../components/ui/input'
import { buttonVariants } from '../../../../components/ui/button'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, getRouteApi, redirect, useRouter } from '@tanstack/react-router'
import { archiveClientField, createClientField, createClientFieldOption, deleteClientField, deleteClientFieldOption, loadClientFields, restoreClientField } from '../../../../server/client-fields'
import { AlertDialog } from '../../../../components/ui/alert-dialog'
import type { ClientSettingsFieldItem } from '../../../../server/private-ui-types'

type Locale = 'en' | 'es'

// Legacy client-field strings, kept word for word in both locales.
const LABELS: Record<Locale, Record<string, string>> = {
  en: {
    title: 'Custom fields', setup: 'Workspace setup', back: 'Back to clients',
    help: 'Custom fields add your own information to every client. Archived fields leave forms and keep their values.',
    signedOut: 'Sign in to manage custom fields.',
    denied: 'Workspace not available', deniedBody: 'This workspace is not available with your current permissions.',
    readOnly: 'You can view custom fields. Owners and admins can change them.',
    newField: 'New custom field', label: 'Field label', type: 'Type', addField: 'Add field', creating: 'Adding field…',
    typeText: 'Text', typeNumber: 'Number', typeDate: 'Date', typeYesNo: 'Yes/no', typeSingleChoice: 'Single choice',
    archive: 'Archive', restore: 'Restore', deleteField: 'Delete permanently',
    deleteConfirm: 'Permanently delete this field? Its value is removed from every client and its choices are deleted. This cannot be undone.',
    confirm: 'Confirm', cancel: 'Cancel', archived: 'Archived', active: 'Active',
    options: 'Options', optionNone: 'No options yet.', optionLabel: 'Option label', addOption: 'Add option',
    deleteOption: 'Delete option',
    optionDeleteConfirm: 'Delete this option? Clients that chose it lose that value. This cannot be undone.',
    saved: 'Custom field saved.',
    errorFieldLabel: 'Enter a field label of up to 100 characters.',
    errorFieldLimit: 'The custom field limit is reached. Archived fields count toward it.',
    errorNotArchived: 'Archive the custom field before deleting it.',
    errorFieldArchived: 'This custom field is archived.',
    errorOptionLabel: 'Enter an option label of up to 100 characters.',
    errorOptionLimit: 'A single-choice field can have at most 100 options. Delete one to add another.',
    failure: 'The custom field could not be saved. Review the current list and try again.',
    checkFields: 'Check the highlighted fields, then try again.',
    none: 'No custom fields yet.',
  },
  es: {
    title: 'Campos personalizados', setup: 'Configuración del espacio de trabajo', back: 'Volver a clientes',
    help: 'Los campos personalizados agregan tu propia información a cada cliente. Los campos archivados salen de los formularios y conservan sus valores.',
    signedOut: 'Inicia sesión para administrar los campos personalizados.',
    denied: 'Espacio de trabajo no disponible', deniedBody: 'Este espacio de trabajo no está disponible con tus permisos actuales.',
    readOnly: 'Puedes ver los campos personalizados. Los propietarios y administradores pueden cambiarlos.',
    newField: 'Nuevo campo personalizado', label: 'Etiqueta del campo', type: 'Tipo', addField: 'Agregar campo', creating: 'Agregando campo…',
    typeText: 'Texto', typeNumber: 'Número', typeDate: 'Fecha', typeYesNo: 'Sí/no', typeSingleChoice: 'Opción única',
    archive: 'Archivar', restore: 'Restaurar', deleteField: 'Eliminar permanentemente',
    deleteConfirm: '¿Eliminar este campo de forma permanente? Su valor se quita de todos los clientes y sus opciones se eliminan. No se puede deshacer.',
    confirm: 'Confirmar', cancel: 'Cancelar', archived: 'Archivado', active: 'Activo',
    options: 'Opciones', optionNone: 'Aún no hay opciones.', optionLabel: 'Nombre de la opción', addOption: 'Añadir opción',
    deleteOption: 'Eliminar opción',
    optionDeleteConfirm: '¿Eliminar esta opción? Los clientes que la eligieron perderán ese valor. No se puede deshacer.',
    saved: 'Campo personalizado guardado.',
    errorFieldLabel: 'Escribe una etiqueta de hasta 100 caracteres.',
    errorFieldLimit: 'Se alcanzó el límite de campos personalizados. Los campos archivados cuentan para el límite.',
    errorNotArchived: 'Archiva el campo personalizado antes de eliminarlo.',
    errorFieldArchived: 'Este campo personalizado está archivado.',
    errorOptionLabel: 'Escriba un nombre de opción de hasta 100 caracteres.',
    errorOptionLimit: 'Un campo de opción única admite como máximo 100 opciones. Elimine una para añadir otra.',
    failure: 'El campo personalizado no se pudo guardar. Revisa la lista actual e inténtalo de nuevo.',
    checkFields: 'Comprueba los campos marcados e inténtalo de nuevo.',
    none: 'Aún no hay campos personalizados.',
  },
}

const TYPE_LABELS: Record<string, string> = {
  text: 'typeText', number: 'typeNumber', date: 'typeDate', yes_no: 'typeYesNo', single_choice: 'typeSingleChoice',
}

const rootApi = getRouteApi('__root__')

export const settings = defineSettingsPage({ id: 'clientFields', scope: 'clients', path: '/workspaces/$workspaceId/settings/client-fields', label: { en: 'Client fields', es: 'Campos de cliente' }, order: 40, icon: 'clientFields', gate: { feature: 'clients', anyPermissions: ['client_fields:read', 'client_fields:create'] } })
export const Route = createFileRoute('/workspaces/$workspaceId/settings/client-fields')({
  // Keep server-only dependencies out of the client bundle.
  head: () => ({ meta: [{ title: 'Custom fields' }] }),
  loader: ({ params }) => {
    const workspaceId = Number(params.workspaceId)
    const returnTo = `/workspaces/${encodeURIComponent(params.workspaceId)}/settings/client-fields`
    if (!Number.isInteger(workspaceId) || workspaceId <= 0) return Promise.resolve({ status: 'denied' as const })
    return loadClientFields({ data: { workspaceId } }).then((result) => {
      if (result.status === 'signed-out') {
        throw redirect({ href: `/login?return_to=${encodeURIComponent(returnTo)}` })
      }
      return result
    })
  },
  component: ClientFieldsPage,
})

function ClientFieldsPage() {
  const data = Route.useLoaderData()
  const params = Route.useParams()
  const rootData = rootApi.useLoaderData()
  const locale: Locale = rootData?.shell?.user.locale === 'es' ? 'es' : 'en'
  const labels = LABELS[locale]
  const router = useRouter()
  const errorRef = useRef<HTMLDivElement>(null)

  const [newLabel, setNewLabel] = useState('')
  const [newType, setNewType] = useState('text')
  const [optionDrafts, setOptionDrafts] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [errorTarget, setErrorTarget] = useState('')
  const [saved, setSaved] = useState(false)
  // Pending destructive confirm (SDK-067): one AlertDialog for both
  // delete sites.
  const [pendingDelete, setPendingDelete] = useState<
    | { kind: 'field'; field: ClientSettingsFieldItem }
    | { kind: 'option'; field: ClientSettingsFieldItem; option: ClientSettingsFieldItem['options'][number] }
    | null
  >(null)

  useEffect(() => { if (error) errorRef.current?.focus() }, [error])

  const context = data.status === 'ok' ? data.context : null

  if (data.status === 'denied') {
    return (
      <main role="alert">
        <h1 className="text-2xl font-bold">{labels.denied}</h1>
        <p className="mt-2">{labels.deniedBody}</p>
      </main>
    )
  }

  const workspaceId = context ? context.workspaceId : Number(params.workspaceId)
  const csrf = data.status === 'ok' ? (data.csrf ?? '') : ''
  const clientsHref = `/workspaces/${encodeURIComponent(params.workspaceId)}/clients`

  function showProblem(code: string | undefined, status: number, target: string) {
    setErrorTarget('')
    if (code === 'field-invalid') {
      setError(labels.errorFieldLabel); setErrorTarget(target); return
    }
    if (code === 'option-invalid') {
      setError(labels.errorOptionLabel); setErrorTarget(target); return
    }
    if (code === 'field-limit') { setError(labels.errorFieldLimit); return }
    if (code === 'option-limit') { setError(labels.errorOptionLimit); return }
    if (code === 'field-not-archived') { setError(labels.errorNotArchived); return }
    if (code === 'field-archived') { setError(labels.errorFieldArchived); return }
    if (code === 'field-not-found') {
      setError(labels.failure); void router.invalidate(); return
    }
    if (status === 401) { void router.invalidate(); return }
    setError(labels.failure)
  }

  function clearNotice() {
    setError(null); setErrorTarget(''); setSaved(false)
  }

  async function run(busyKey: string, action: () => Promise<{ status: number; result: unknown; problem: { code?: string } | null }>) {
    clearNotice()
    setBusy(busyKey)
    try {
      const outcome = await action()
      if ((outcome.status === 200 || outcome.status === 201) && outcome.result) {
        setSaved(true)
        if (busyKey === 'new') setNewLabel('')
        await router.invalidate()
      } else if (outcome.problem) {
        showProblem(outcome.problem.code, outcome.status, busyKey)
      } else {
        setError(labels.failure)
      }
    } catch {
      setError(labels.failure)
    } finally {
      setBusy(null)
    }
  }

  async function onCreate(event: FormEvent) {
    event.preventDefault()
    await run('new', () => createClientField({ data: { workspaceId, label: newLabel, type: newType, csrf } }))
  }

  async function confirmPendingDelete() {
    if (!pendingDelete) return
    if (pendingDelete.kind === 'field') {
      const { field } = pendingDelete
      await run(field.id, () => deleteClientField({ data: { workspaceId, fieldId: field.id, csrf } }))
    } else {
      const { field, option } = pendingDelete
      await run(field.id, () => deleteClientFieldOption({ data: { workspaceId, fieldId: field.id, optionId: option.id, csrf } }))
    }
  }

  async function onAddOption(event: FormEvent, field: ClientSettingsFieldItem) {
    event.preventDefault()
    await run(field.id, () =>
      createClientFieldOption({ data: { workspaceId, fieldId: field.id, label: optionDrafts[field.id] ?? '', csrf } }),
    )
  }

  const failedNew = error !== null && errorTarget === 'new'
  const fieldProps = (target: string) => ({
    'aria-invalid': error !== null && errorTarget === target ? true : undefined,
    'aria-describedby': error !== null && errorTarget === target ? 'client-fields-error' : undefined,
  })
  const readOnly = context?.canRead && !context.canCreate && !context.canArchive && !context.canRestore && !context.canDelete
  const typeLabel = (type: string) => labels[TYPE_LABELS[type] ?? 'typeText'] ?? type

  return (
    <div className="flex flex-col gap-4">
      <a className="underline underline-offset-4 w-fit" href={clientsHref}>{labels.back}</a>
      <header>
        <p className="text-sm opacity-80">{labels.setup}</p>
        <h1 className="text-2xl font-bold">{labels.title}</h1>
      </header>
      <section className={`${cardClass} settings-panel min-w-0 p-5`} aria-labelledby="client-fields-heading">
        <h2 id="client-fields-heading" className="text-xl font-bold">{labels.title}</h2>
        <p className="mt-2">{labels.help}</p>

        {saved ? (
          <div role="status" className={alertVariants({ variant: 'success', className: 'mt-4' })}>
            <span>{labels.saved}</span>
          </div>
        ) : null}

        {error ? (
          <div ref={errorRef} id="client-fields-error" tabIndex={-1} role="alert" className={alertVariants({ variant: 'destructive', className: 'mt-4 outline-none' })}>
            <span>{error}</span>
          </div>
        ) : null}

        {readOnly ? <p className="mt-4 text-sm opacity-80">{labels.readOnly}</p> : null}

        {context?.canCreate ? (
          <form className="mt-4 flex max-w-xl flex-col gap-3" noValidate onSubmit={(event) => void onCreate(event)}>
            <div>
              <label htmlFor="client-field-new-label" className="block font-medium">{labels.newField}: {labels.label}</label>
              <ShadcnInput
                id="client-field-new-label" name="label" type="text" maxLength={100} required autoComplete="off"
                autoFocus={failedNew}
                value={newLabel}
                onChange={(event) => setNewLabel(event.target.value)}
                {...fieldProps('new')}
                className="mt-1 min-h-11 w-full"
              />
            </div>
            <div>
              <label htmlFor="client-field-new-type" className="block font-medium">{labels.type}</label>
              <ShadcnSelect id="client-field-new-type" name="type" value={newType} onValueChange={(next) => setNewType((typeof next === 'string' ? next : ''))} className="mt-1 min-h-11 w-full" items={[...Object.keys(TYPE_LABELS).map((type) => (
                  ({ value: String(type), label: typeLabel(type) })
                ))]} />
            </div>
            <div>
              <button type="submit" className={buttonVariants({ variant: 'default', className: 'min-h-11' })} disabled={busy !== null}>
                {busy === 'new' ? labels.creating : labels.addField}
              </button>
            </div>
          </form>
        ) : null}

        {context?.canRead ? (
          context.fields.length === 0 ? (
            <p className="mt-4 text-sm opacity-80">{labels.none}</p>
          ) : (
            <ul className="settings-records mt-4 grid list-none gap-4 p-0">
              {context.fields.map((field) => {
                const failed = error !== null && errorTarget === field.id
                const isChoice = field.type === 'single_choice'
                return (
                  <li key={field.id} className={`${cardClass} settings-record bg-muted px-4 py-3`}>
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-medium">{field.label}</span>
                      <span className="text-sm opacity-80">{typeLabel(field.type)}</span>
                      <span className={badgeVariants({ variant: 'secondary' })}>{field.archived ? labels.archived : labels.active}</span>
                    </div>

                    {isChoice ? (
                      <div className="mt-3">
                        <h3 className="font-medium">{labels.options}</h3>
                        {field.options.length === 0 ? (
                          <p className="mt-1 text-sm opacity-80">{labels.optionNone}</p>
                        ) : (
                          <ul className="mt-2 grid list-none gap-2 p-0">
                            {field.options.map((option) => {
                              return (
                                <li key={option.id} className="flex flex-wrap items-center gap-2">
                                  <span>{option.label}</span>
                                  {context.canDelete ? (
                                    <button type="button" className={buttonVariants({ variant: 'outline', className: 'min-h-11 border-destructive text-destructive hover:text-destructive' })} disabled={busy !== null} onClick={() => setPendingDelete({ kind: 'option', field, option })}>{labels.deleteOption}: {option.label}</button>
                                  ) : null}
                                </li>
                              )
                            })}
                          </ul>
                        )}
                        {context.canCreate && !field.archived ? (
                          <form className="mt-3 flex max-w-xl flex-wrap items-end gap-2" noValidate onSubmit={(event) => void onAddOption(event, field)}>
                            <div className="min-w-0 flex-1">
                              <label htmlFor={`client-field-option-${field.id}`} className="block font-medium">{labels.optionLabel}</label>
                              <ShadcnInput
                                id={`client-field-option-${field.id}`} name="label" type="text" maxLength={100} required autoComplete="off"
                                autoFocus={failed}
                                value={optionDrafts[field.id] ?? ''}
                                onChange={(event) => setOptionDrafts((current) => ({ ...current, [field.id]: event.target.value }))}
                                {...fieldProps(field.id)}
                                className="mt-1 min-h-11 w-full"
                              />
                            </div>
                            <button type="submit" className={buttonVariants({ variant: 'outline', className: 'min-h-11' })} disabled={busy !== null}>
                              {labels.addOption}
                            </button>
                          </form>
                        ) : null}
                      </div>
                    ) : null}

                    <div className="mt-3 flex flex-wrap gap-2">
                      {((!field.archived && context.canArchive) || (field.archived && context.canRestore)) ? (
                        <button
                          type="button"
                          className={buttonVariants({ variant: 'outline', className: 'min-h-11' })}
                          disabled={busy !== null}
                          onClick={() => {
                            void run(field.id, () => field.archived
                              ? restoreClientField({ data: { workspaceId, fieldId: field.id, csrf } })
                              : archiveClientField({ data: { workspaceId, fieldId: field.id, csrf } }))
                          }}
                        >
                          {field.archived ? labels.restore : labels.archive}
                        </button>
                      ) : null}
                      {context.canDelete ? (
                        <button type="button" className={buttonVariants({ variant: 'outline', className: 'min-h-11 border-destructive text-destructive hover:text-destructive' })} disabled={busy !== null} onClick={() => setPendingDelete({ kind: 'field', field })}>{labels.deleteField}: {field.label}</button>
                      ) : null}
                    </div>
                  </li>
                )
              })}
            </ul>
          )
        ) : null}
      </section>
      <AlertDialog
        open={pendingDelete !== null}
        title={
          pendingDelete?.kind === 'option'
            ? `${labels.deleteOption}: ${pendingDelete.option.label}`
            : pendingDelete
              ? `${labels.deleteField}: ${pendingDelete.field.label}`
              : labels.deleteField
        }
        description={pendingDelete?.kind === 'option' ? labels.optionDeleteConfirm : labels.deleteConfirm}
        confirmLabel={labels.confirm}
        cancelLabel={labels.cancel}
        confirmVariant="destructive"
        onConfirm={confirmPendingDelete}
        onOpenChange={(open) => { if (!open) setPendingDelete(null) }}
      />
    </div>
  )
}
