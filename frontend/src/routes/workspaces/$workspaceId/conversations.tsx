import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createFileRoute, Link } from '@tanstack/react-router'
import { useServerFn } from '@tanstack/react-start'
import { useSuspenseQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { flexRender, type ColumnDef } from '@tanstack/react-table'
import { z } from 'zod'
import { Alert } from '../../../components/ui/alert'
import { Button, buttonVariants } from '../../../components/ui/button'
import { Dialog } from '../../../components/ui/dialog'
import { Input } from '../../../components/ui/input'
import { Checkbox } from '../../../components/ui/checkbox'
import { RecordActionsMenu, RecordSelectionBar } from '../../../components/RecordTableActions'
import { entityAction } from '../../../lib/record-actions'
import { Select } from '../../../components/ui/select'
import { PageHeader } from '../../../components/PageHeader'
import { FeatureSettingsLink } from '../../../settings/FeatureSettingsLink'
import { EmptyState } from '../../../lib/empty-state'
import { useAssistantLauncher } from '../../../lib/assistant-launcher'
import { ServerColumnSelector, useSyncedListColumns, visibleColumnPrefs } from '../../../components/ColumnSelector'
import { loadWorkspaceListColumns } from '../../../server/list-views'
import { throwSignedOut } from '../../../lib/auth-redirects'
import {
  formatDateTimeMedium,
  useLabels,
  useLocale,
  withCommonLabels,
} from '../../../lib/locale'
import { PaginationFooter } from '../../../lib/pagination-footer'
import { RoutePending, TableRouteError, InvalidIdScreen } from '../../../lib/route-boundaries'
import { parseRouteId } from '../../../lib/route-id'
import { buildHref, buildParams as buildSearchParams, type SearchParamsSerializer } from '../../../lib/search-params'
import { HiddenInputs } from '../../../lib/search-hidden-inputs'
import { DeniedScreen } from '../../../lib/status-screen'
import { useServerTable, type ServerTableFeatures } from '../../../lib/server-table'
import {
  headingPageClass,
  pageStackClass,
  tableClassName,
  tableDensityClass,
  tableRowCellLinkClass,
  tableSelectionActionsClass,
  textLinkClass,
  toolbarRowClass,
  useTableDensity,
} from '../../../lib/table-classes'
import { pageCount as pageCountFor, usePageRecovery } from '../../../lib/table-helpers'
import { cn } from '../../../lib/utils'
import { assistantDeletionDialogCopy, assistantRetentionCopy } from '../../../lib/assistant-retention'
import { focusRingClass } from '../../../components/ui/class-names'
import {
  assistantConversationsOptions,
  deleteAssistantConversation,
  renameAssistantConversation,
  type AssistantConversationsQuery,
} from '../../../server/assistant'
import type { AssistantConversationSummary } from '../../../server/private-ui-types'

const LABELS = withCommonLabels({
  eyebrow: 'Ask AI',
  title: 'Conversations',
  description: 'Private conversations you started in this workspace. Only you can see them.',
  signedOut: 'Sign in to view your conversations.',
  unavailable: 'Conversations are not available',
  unavailableBody: 'Conversations are not available for this workspace right now.',
  search: 'Search conversations',
  searchPlaceholder: 'Search conversation titles',
  clearSearch: 'Clear search',
  submitSearch: 'Search',
  noMatches: 'No conversations match your search.',
  emptyTitle: 'No conversations yet',
  emptyBody: 'Send a message to start your first conversation.',
  conversation: 'Conversation',
  lastActivity: 'Last activity',
  status: 'Status',
  actions: 'Actions',
  open: 'Open in assistant',
  openLabel: 'Open conversation in assistant: {title}',
  menuLabel: 'Conversation actions: {title}',
  selectRow: 'Select {name}',
  selectPage: 'Select all conversations on this page',
  rename: 'Rename',
  delete: 'Delete',
  retryDelete: 'Retry deletion',
  newConversation: 'New conversation',
  active: 'Active',
  idle: 'Idle',
  connecting: 'Connecting…',
  generating: 'Generating…',
  reconnecting: 'Reconnecting…',
  stopped: 'Stopped',
  failed: 'Failed',
  outcomeUnknown: 'Outcome unknown',
  completed: 'Complete',
  deleting: 'Deletion pending',
  renameTitle: 'Rename conversation',
  renameLabel: 'Conversation title',
  renameHelp: 'Use 1 to 80 characters.',
  renameInvalid: 'Enter a title between 1 and 80 characters.',
  renameFailed: 'Unable to rename the conversation. Your title was kept.',
  renameSave: 'Save title',
  renaming: 'Saving…',
  renamed: 'Conversation renamed.',
  deleteTitle: 'Delete conversation',
  deleteConfirm: 'Delete conversation',
  deleteRetry: 'Retry deletion',
  deletingBusy: 'Deleting…',
  deleteFailed: 'Unable to delete the conversation. It was kept and you can try again.',
  deletedNotice: 'Conversation deleted.',
  cancel: 'Cancel',
  close: 'Close',
  previous: 'Previous',
  next: 'Next',
  pageSize: 'Rows per page',
  pageOf: 'Page {page} of {pages}',
  apply: 'Apply',
  searchLabel: 'Search',
}, {
  eyebrow: 'Preguntar a IA',
  title: 'Conversaciones',
  description: 'Conversaciones privadas que iniciaste en este espacio de trabajo. Solo tú puedes verlas.',
  signedOut: 'Inicia sesión para ver tus conversaciones.',
  unavailable: 'Conversaciones no disponibles',
  unavailableBody: 'Las conversaciones no están disponibles para este espacio de trabajo en este momento.',
  search: 'Buscar conversaciones',
  searchPlaceholder: 'Buscar por título de conversación',
  clearSearch: 'Borrar búsqueda',
  submitSearch: 'Buscar',
  noMatches: 'Ninguna conversación coincide con tu búsqueda.',
  emptyTitle: 'Aún no hay conversaciones',
  emptyBody: 'Envía un mensaje para iniciar tu primera conversación.',
  conversation: 'Conversación',
  lastActivity: 'Última actividad',
  status: 'Estado',
  actions: 'Acciones',
  open: 'Abrir en el asistente',
  openLabel: 'Abrir conversación en el asistente: {title}',
  menuLabel: 'Acciones de la conversación: {title}',
  selectRow: 'Seleccionar {name}',
  selectPage: 'Seleccionar todas las conversaciones de esta página',
  rename: 'Renombrar',
  delete: 'Eliminar',
  retryDelete: 'Reintentar eliminación',
  newConversation: 'Nueva conversación',
  active: 'Activa',
  idle: 'Inactiva',
  connecting: 'Conectando…',
  generating: 'Generando…',
  reconnecting: 'Reconectando…',
  stopped: 'Detenida',
  failed: 'Fallida',
  outcomeUnknown: 'Resultado desconocido',
  completed: 'Completada',
  deleting: 'Eliminación pendiente',
  renameTitle: 'Renombrar conversación',
  renameLabel: 'Título de la conversación',
  renameHelp: 'Usa de 1 a 80 caracteres.',
  renameInvalid: 'Introduce un título de 1 a 80 caracteres.',
  renameFailed: 'No se pudo renombrar la conversación. Se conservó tu título.',
  renameSave: 'Guardar título',
  renaming: 'Guardando…',
  renamed: 'Conversación renombrada.',
  deleteTitle: 'Eliminar conversación',
  deleteConfirm: 'Eliminar conversación',
  deleteRetry: 'Reintentar eliminación',
  deletingBusy: 'Eliminando…',
  deleteFailed: 'No se pudo eliminar la conversación. Se conservó y puedes intentarlo de nuevo.',
  deletedNotice: 'Conversación eliminada.',
  cancel: 'Cancelar',
  close: 'Cerrar',
  previous: 'Anterior',
  next: 'Siguiente',
  pageSize: 'Filas por página',
  pageOf: 'Página {page} de {pages}',
  apply: 'Aplicar',
  searchLabel: 'Buscar',
})

const conversationsSearchSchema = z.object({
  q: z.string().max(200).optional().catch(undefined),
  page: z.coerce.number().int().positive().optional().catch(undefined).prefault(undefined),
  limit: z.coerce.number().int().positive().max(100).optional().catch(undefined).prefault(undefined),
})

type ConversationsSearch = z.infer<typeof conversationsSearchSchema>

function conversationsQueryFor(workspaceId: number, search: ConversationsSearch): AssistantConversationsQuery {
  return { workspaceId, q: search.q, page: search.page, limit: search.limit }
}

const serializeConversations: SearchParamsSerializer<ConversationsSearch> = (merged, params) => {
  if (merged.q) params.set('q', merged.q)
  if (merged.page && merged.page > 1) params.set('page', String(merged.page))
  if (merged.limit) params.set('limit', String(merged.limit))
}

function buildParams(search: ConversationsSearch, overrides: Partial<ConversationsSearch>): URLSearchParams {
  return buildSearchParams(search, overrides, serializeConversations)
}

function hrefFor(path: string, search: ConversationsSearch, overrides: Partial<ConversationsSearch>): string {
  return buildHref(path, search, overrides, serializeConversations)
}

export const Route = createFileRoute('/workspaces/$workspaceId/conversations')({
  validateSearch: conversationsSearchSchema,
  loaderDeps: ({ search }: { search: ConversationsSearch }) => search,
  loader: async ({ params, deps, context }: {
    params: { workspaceId: string }
    deps: ConversationsSearch
    context: { queryClient: QueryClient }
  }) => {
    const workspaceId = parseRouteId(params.workspaceId)
    if (workspaceId === null) return { status: 'denied' as const }
    const page = await context.queryClient.query(assistantConversationsOptions(conversationsQueryFor(workspaceId, deps)))
    if (page.status !== 'ok') return page
    const columnsResult = await loadWorkspaceListColumns({ data: { workspaceId, list: 'conversations' } })
    if (columnsResult.status === 'signed-out') {
      throwSignedOut({ returnTo: `/workspaces/${encodeURIComponent(params.workspaceId)}/conversations` })
    }
    if (columnsResult.status !== 'ok') throw new Error('Unable to load column preferences')
    return { ...page, columns: columnsResult.columns }
  },
  pendingComponent: RoutePending,
  errorComponent: TableRouteError,
  head: () => ({ meta: [{ title: 'Conversations' }] }),
  component: AssistantConversationsPage,
})

function AssistantConversationsPage() {
  const { workspaceId: workspaceIdParam } = Route.useParams()
  const workspaceId = Number(workspaceIdParam)
  const labels = useLabels(LABELS)
  if (!Number.isInteger(workspaceId) || workspaceId <= 0) {
    return <InvalidIdScreen title={labels.denied} body={labels.deniedBody} />
  }
  return <AssistantConversationsContent key={workspaceId} workspaceId={workspaceId} />
}

function statusKey(conversation: AssistantConversationSummary): keyof typeof LABELS['en'] {
  if (conversation.deletionState === 'deletion_pending') return 'deleting'
  switch (conversation.runStatus) {
    case 'connecting': return 'connecting'
    case 'generating': return 'generating'
    case 'reconnecting': return 'reconnecting'
    case 'stopped': return 'stopped'
    case 'failed': return 'failed'
    case 'outcome_unknown': return 'outcomeUnknown'
    case 'completed': return 'completed'
    default: return 'idle'
  }
}

function isActiveConversation(conversation: AssistantConversationSummary): boolean {
  return conversation.activeStatus === 'connecting'
    || conversation.activeStatus === 'generating'
    || conversation.activeStatus === 'reconnecting'
    || conversation.runStatus === 'connecting'
    || conversation.runStatus === 'generating'
    || conversation.runStatus === 'reconnecting'
}

function AssistantConversationsContent({ workspaceId }: { workspaceId: number }) {
  const search: ConversationsSearch = Route.useSearch()
  const loaderData = Route.useLoaderData()
  const [columns, setColumns] = useSyncedListColumns(
    workspaceId,
    'conversations',
    loaderData.status === 'ok' ? loaderData.columns : null,
  )
  const { data } = useSuspenseQuery(assistantConversationsOptions(conversationsQueryFor(workspaceId, search)))
  const queryClient = useQueryClient()
  const launcher = useAssistantLauncher()
  const locale = useLocale()
  const labels = LABELS[locale]
  const density = useTableDensity()
  const retention = assistantRetentionCopy(locale)
  const pagePath = `/workspaces/${workspaceId}/conversations`
  const [searchText, setSearchText] = useState(search.q ?? '')
  const [selectedIds, setSelectedIds] = useState<Record<string, boolean>>({})
  const [renameTarget, setRenameTarget] = useState<AssistantConversationSummary | null>(null)
  const [renameTitle, setRenameTitle] = useState('')
  const [renameError, setRenameError] = useState<string | null>(null)
  const [renameBusy, setRenameBusy] = useState(false)
  const [deleteTarget, setDeleteTarget] = useState<AssistantConversationSummary | null>(null)
  const [deleteError, setDeleteError] = useState<string | null>(null)
  const [deleteBusy, setDeleteBusy] = useState(false)
  const [notice, setNotice] = useState<string | null>(null)
  const [focusRequest, setFocusRequest] = useState<string | null>(null)
  const renameInputRef = useRef<HTMLInputElement>(null)
  const renameErrorRef = useRef<HTMLDivElement>(null)
  const deleteErrorRef = useRef<HTMLDivElement>(null)
  const statusRef = useRef<HTMLDivElement>(null)
  const limitFormRef = useRef<HTMLFormElement>(null)
  const renameConversationFn = useServerFn(renameAssistantConversation)
  const deleteConversationFn = useServerFn(deleteAssistantConversation)

  useEffect(() => {
    setSearchText(search.q ?? '')
  }, [search.q])

  usePageRecovery(search.page, data.status === 'ok' ? data.total : undefined, data.status === 'ok' ? data.limit : undefined)

  useEffect(() => {
    if (!renameTarget) return
    const frame = requestAnimationFrame(() => renameInputRef.current?.select())
    return () => cancelAnimationFrame(frame)
  }, [renameTarget])

  useEffect(() => {
    if (!renameTarget || renameTitle === renameTarget.title) return
    const guard = (event: BeforeUnloadEvent) => {
      event.preventDefault()
      event.returnValue = true
    }
    window.addEventListener('beforeunload', guard)
    return () => window.removeEventListener('beforeunload', guard)
  }, [renameTarget, renameTitle])

  useEffect(() => {
    if (renameError) renameErrorRef.current?.focus()
  }, [renameError])

  useEffect(() => {
    if (deleteError) deleteErrorRef.current?.focus()
  }, [deleteError])

  useEffect(() => {
    if (!focusRequest) return
    const targetId = focusRequest
    let attempts = 0
    let stable = 0
    const timer = window.setInterval(() => {
      attempts += 1
      if (document.querySelector('[role="dialog"], [role="alertdialog"]')) return
      // The SDK dialog restores focus after its exit animation; wait out that restore.
      if (attempts < 7) return
      const target = document.getElementById(targetId)
      if (target) {
        target.focus()
        stable = document.activeElement === target ? stable + 1 : 0
        if (stable >= 15) {
          window.clearInterval(timer)
          setFocusRequest(null)
          return
        }
      }
      if (attempts >= 50) {
        window.clearInterval(timer)
        setFocusRequest(null)
      }
    }, 40)
    return () => window.clearInterval(timer)
  }, [focusRequest, data])

  if (data.status === 'signed-out') {
    return (
      <main>
        <h1 className={headingPageClass}>{labels.signedOut}</h1>
        <p className="mt-2"><Link className={textLinkClass} to="/">{labels.home}</Link></p>
      </main>
    )
  }
  if (data.status === 'denied') {
    return <DeniedScreen title={labels.denied} body={labels.deniedBody} />
  }
  if (data.status !== 'ok') {
    return <DeniedScreen title={labels.unavailable} body={labels.unavailableBody} />
  }

  const conversations = data.conversations
  const total = data.total
  const page = search.page ?? data.page
  const limit = search.limit ?? data.limit
  const pageCount = pageCountFor(total, limit)
   const returnHref = hrefFor(pagePath, search, {})
   const selectedConversations = conversations.filter((conversation) => selectedIds[conversation.id])
  const csrf = data.csrf
  const deleteCopy = deleteTarget
    ? assistantDeletionDialogCopy(
        locale,
        deleteTarget.title || labels.newConversation,
        deleteTarget.deletionState === 'deletion_pending',
        isActiveConversation(deleteTarget),
      )
    : null

  async function refreshList() {
    await queryClient.invalidateQueries({ queryKey: ['assistant-conversations', { workspaceId }] })
  }

  function openRename(conversation: AssistantConversationSummary) {
    setFocusRequest(null)
    setRenameTarget(conversation)
    setRenameTitle(conversation.title)
    setRenameError(null)
    setNotice(null)
  }

  function closeRename() {
    if (renameBusy) return
    const targetId = renameTarget?.id
    setRenameTarget(null)
    setRenameError(null)
    if (targetId) setFocusRequest(`conversation-open-${targetId}`)
  }

  async function submitRename(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!renameTarget || renameBusy || !csrf) return
    const title = renameTitle.trim()
    if (title.length === 0 || [...title].length > 80) {
      setRenameError(labels.renameInvalid)
      return
    }
    setRenameBusy(true)
    setRenameError(null)
    try {
      const outcome = await renameConversationFn({
        data: { workspaceId, conversationId: renameTarget.id, csrf, title },
      })
      if (outcome.status === 401) {
        window.location.href = `/login?return_to=${encodeURIComponent(pagePath)}`
        return
      }
      if (outcome.status !== 200 || !outcome.conversation) {
        setRenameError(outcome.problem?.code === 'assistant-invalid' ? labels.renameInvalid : labels.renameFailed)
        return
      }
      const renamedId = renameTarget.id
      setRenameTarget(null)
      await refreshList()
      setNotice(labels.renamed)
      setFocusRequest(`conversation-open-${renamedId}`)
    } catch {
      setRenameError(labels.renameFailed)
    } finally {
      setRenameBusy(false)
    }
  }

  function openDelete(conversation: AssistantConversationSummary) {
    setDeleteTarget(conversation)
    setDeleteError(null)
    setNotice(null)
  }

  function closeDelete() {
    if (deleteBusy) return
    setDeleteTarget(null)
    setDeleteError(null)
    if (deleteTarget) {
      setFocusRequest(deleteTarget.deletionState === 'deletion_pending' ? 'conversation-search' : `conversation-open-${deleteTarget.id}`)
    }
  }

  async function confirmDelete() {
    if (!deleteTarget || deleteBusy || !csrf) return
    const target = deleteTarget
    setDeleteBusy(true)
    setDeleteError(null)
    try {
      const outcome = await deleteConversationFn({
        data: { workspaceId, conversationId: target.id, csrf },
      })
      if (outcome.status === 401) {
        window.location.href = `/login?return_to=${encodeURIComponent(pagePath)}`
        return
      }
      if (outcome.status !== 200 || !outcome.deletion) {
        setDeleteError(labels.deleteFailed)
        return
      }
      setDeleteTarget(null)
      await refreshList()
      	if (outcome.deletion.deletionState === 'deletion_pending') {
      		setNotice(retention.deletePendingNotice)
      		setFocusRequest('conversation-status')
      	} else {
        setNotice(labels.deletedNotice)
        const next = conversations.find((item) => item.id !== target.id && item.deletionState !== 'deletion_pending')
        setFocusRequest(next ? `conversation-open-${next.id}` : 'conversation-search')
      }
    } catch {
      setDeleteError(labels.deleteFailed)
    } finally {
      setDeleteBusy(false)
    }
  }

  const renameEditor = renameTarget && (
    <form
      className="flex flex-col gap-4"
      aria-label={labels.renameTitle}
      onKeyDown={event => {
        if (event.key === 'Escape' && !event.nativeEvent.isComposing) closeRename()
      }}
      noValidate
      onSubmit={event => { void submitRename(event) }}
    >
      <p className="break-words font-medium">{renameTarget.title || labels.newConversation}</p>
      <div>
        <label htmlFor="conversation-rename-title" className="block text-sm font-medium">{labels.renameLabel}</label>
        <Input
          ref={renameInputRef}
          id="conversation-rename-title"
          name="title"
          type="text"
          maxLength={80}
          value={renameTitle}
          disabled={renameBusy}
          onChange={(event) => setRenameTitle(event.target.value)}
          aria-invalid={renameError ? true : undefined}
          aria-describedby={renameError ? 'conversation-rename-help conversation-rename-error' : 'conversation-rename-help'}
          className="mt-1 min-h-11"
        />
        <p id="conversation-rename-help" className="mt-1 text-xs text-muted-foreground">{labels.renameHelp}</p>
        {renameError ? (
          <div ref={renameErrorRef} id="conversation-rename-error" tabIndex={-1} role="alert" className="mt-2 text-sm text-destructive outline-none">
            {renameError}
          </div>
        ) : null}
      </div>
      <div className="flex flex-wrap justify-end gap-2">
        <Button type="button" variant="outline" className="min-h-11" onClick={closeRename} disabled={renameBusy}>
          {labels.cancel}
        </Button>
        <Button type="submit" className="min-h-11" disabled={renameBusy || !csrf}>
          {renameBusy ? labels.renaming : labels.renameSave}
        </Button>
      </div>
    </form>
  )

   const tableColumns: ColumnDef<ServerTableFeatures, AssistantConversationSummary>[] = [
     {
       id: 'select',
       header: () => (
         <Checkbox
           aria-label={labels.selectPage}
           checked={selectedConversations.length === 0 ? false : selectedConversations.length === conversations.length ? true : 'indeterminate'}
           onChange={(event) => {
             const checked = event.target.checked
             setSelectedIds((current) => {
               const next = { ...current }
               for (const conversation of conversations) {
                 if (checked) next[conversation.id] = true
                 else delete next[conversation.id]
               }
               return next
             })
           }}
         />
       ),
       cell: ({ row }) => {
         const conversation = row.original
         const title = conversation.title || labels.newConversation
         return (
           <Checkbox
             data-record-select
             aria-label={labels.selectRow.replace('{name}', title)}
             checked={Boolean(selectedIds[conversation.id])}
             onChange={(event) => {
               const checked = event.target.checked
               setSelectedIds((current) => {
                 const next = { ...current }
                 if (checked) next[conversation.id] = true
                 else delete next[conversation.id]
                 return next
               })
             }}
           />
         )
       },
     },
     {
       id: 'title',
      header: labels.conversation,
      accessorFn: (conversation) => conversation.title,
      cell: ({ row }) => {
        const conversation = row.original
        const pendingDeletion = conversation.deletionState === 'deletion_pending'
        const title = pendingDeletion ? retention.pendingTitle : conversation.title || labels.newConversation
        const openParams = new URLSearchParams({ assistantConversation: conversation.id, assistantReturn: returnHref })
        return (
          <div className="min-w-0">
            <p id={`conversation-open-${conversation.id}`} tabIndex={-1} className="break-words font-medium">{pendingDeletion ? title : <a className={tableRowCellLinkClass} href={`/workspaces/${workspaceId}?${openParams.toString()}`}>{title}</a>}</p>
            <p className="mt-1 text-sm text-muted-foreground sm:hidden">
              {formatDateTimeMedium(locale, conversation.lastActivityAt)}
            </p>
            {pendingDeletion ? (
              <p className="mt-1 break-words text-sm text-muted-foreground">{retention.pendingHint}</p>
            ) : null}
          </div>
        )
      },
    },
    {
      id: 'lastActivity',
      header: labels.lastActivity,
      accessorFn: (conversation) => conversation.lastActivityAt,
      cell: ({ row }) => <span className="whitespace-nowrap">{formatDateTimeMedium(locale, row.original.lastActivityAt)}</span>,
    },
    {
      id: 'status',
      header: labels.status,
      accessorFn: (conversation) => statusKey(conversation),
      cell: ({ row }) => {
        const key = statusKey(row.original)
        const pending = row.original.deletionState === 'deletion_pending'
        return (
          <span className={cn(
            'inline-flex whitespace-nowrap rounded-full border border-border px-2 py-0.5 text-xs',
            pending ? 'bg-destructive/10 text-destructive' : 'bg-muted',
          )}>
            {labels[key]}
          </span>
        )
      },
    },
    {
      id: 'actions',
      header: () => <span className="sr-only">{labels.actions}</span>,
      cell: ({ row }) => {
        const conversation = row.original
        const pending = conversation.deletionState === 'deletion_pending'
        const title = pending ? retention.pendingTitle : conversation.title || labels.newConversation
        const accessibleTitle = pending ? `${title} (${conversation.id})` : title
         const openParams = new URLSearchParams({ assistantConversation: conversation.id, assistantReturn: returnHref })
        return (
          <div className="flex flex-wrap items-center justify-end gap-2 sm:flex-nowrap">
            <RecordActionsMenu
              label={accessibleTitle}
              items={[
                ...(pending ? [] : [entityAction('conversation', 'open', { label: labels.open, href: `/workspaces/${workspaceId}?${openParams.toString()}` })]),
                entityAction('conversation', 'rename', {
                  label: labels.rename,
                  disabled: pending || !!renameTarget,
                  onSelect: () => openRename(conversation),
                }),
                entityAction('conversation', 'delete', {
                  label: pending ? labels.retryDelete : labels.delete,
                  disabled: !!renameTarget,
                  onSelect: () => openDelete(conversation),
                }),
              ]}
            />
          </div>
        )
      },
    },
  ]

  const columnOptions = [
    { key: 'title', label: labels.conversation },
    { key: 'lastActivity', label: labels.lastActivity },
    { key: 'status', label: labels.status },
  ]
  const visibleColumns = visibleColumnPrefs(columnOptions, columns, ['title'])
  const columnOrder = ['select', ...visibleColumns.map((option) => option.key), 'actions']

  const table = useServerTable({
    columns: tableColumns,
    getRowId: (row) => row.id,
    data: conversations,
    rowCount: total,
    sorting: [],
    columnFilters: [],
    globalFilter: search.q,
    pagination: { pageIndex: Math.max(0, page - 1), pageSize: limit },
    onSortingChange: () => undefined,
    onColumnFiltersChange: () => undefined,
    onGlobalFilterChange: () => undefined,
    onPaginationChange: () => undefined,
  })

  return (
    <div data-record-list className={pageStackClass}>
      <PageHeader
        eyebrow={labels.eyebrow}
        title={labels.title}
        description={`${labels.description} ${retention.descriptionSuffix}`}
        actions={<FeatureSettingsLink workspaceId={String(workspaceId)} scope="ai" />}
      />

      <div className={cn(toolbarRowClass, 'flex flex-wrap items-end gap-3')}>
        <ServerColumnSelector
          workspaceId={workspaceId}
          listKey="conversations"
          csrf={csrf}
          columns={columns}
          options={columnOptions}
          fixedKeys={['title']}
          locale={locale}
          panelId="conversations-columns"
          onColumnsChange={setColumns}
        />
        <form method="get" action={pagePath} className="flex flex-wrap items-end gap-2">
          <div className="min-w-0">
            <label htmlFor="conversation-search" className="block text-sm font-medium">{labels.search}</label>
            <Input
              id="conversation-search"
              name="q"
              type="search"
              value={searchText}
              onChange={(event) => setSearchText(event.target.value)}
              placeholder={labels.searchPlaceholder}
              className="mt-1 min-h-11 w-full sm:w-72"
            />
          </div>
          <HiddenInputs fields={[['limit', search.limit]]} />
          <Button type="submit" variant="outline" className="min-h-11">{labels.submitSearch}</Button>
        </form>
        {search.q ? (
          <Link to={hrefFor(pagePath, search, { q: undefined, page: undefined })} className={cn(buttonVariants({ variant: 'ghost' }), 'min-h-11', focusRingClass)}>
            {labels.clearSearch}
          </Link>
        ) : null}
      </div>

      <div id="conversation-status" role="status" aria-live="polite" tabIndex={-1} ref={statusRef} className={cn('rounded-md text-sm outline-none', notice ? 'border border-border bg-surface p-3' : 'sr-only')}>
        {notice ?? ''}
      </div>

      {renameTarget && !conversations.some(item => item.id === renameTarget.id) ? renameEditor : null}
      {conversations.length === 0 ? (
        search.q || total > 0 ? (
          <EmptyState title={labels.noMatches} description={labels.search} role="status" />
        ) : (
          <EmptyState title={labels.emptyTitle} description={launcher.available ? labels.emptyBody : undefined} role="status">
            {launcher.available ? (
              <Button type="button" className="min-h-11" aria-controls="assistant-panel" onClick={(event) => launcher.openNew(event.currentTarget)}>
                {labels.eyebrow}
              </Button>
            ) : null}
          </EmptyState>
        )
       ) : (
         <>
           <RecordSelectionBar count={selectedConversations.length} onClear={() => setSelectedIds({})} />
          <div className="overflow-x-auto rounded-lg border border-border bg-surface">
            <table className={`${tableClassName} ${tableDensityClass(density)} ${tableSelectionActionsClass}`}>
              <caption className="sr-only">{labels.title}</caption>
              <thead>
                {table.getHeaderGroups().map((headerGroup) => (
                  <tr key={headerGroup.id}>
                    {columnOrder.flatMap((id) => {
                      const header = headerGroup.headers.find((candidate) => candidate.column.id === id)
                      if (!header) return []
                      return [
                        <th key={header.id} scope="col" className={cn('text-left', header.column.id === 'lastActivity' && 'hidden sm:table-cell', header.column.id === 'actions' && 'text-right')}>
                          {header.isPlaceholder ? null : flexRender(header.column.columnDef.header, header.getContext())}
                        </th>,
                      ]
                    })}
                  </tr>
                ))}
              </thead>
              <tbody>
                {table.getRowModel().rows.map((row) => (
                  <tr key={row.id}>
                    {renameTarget?.id === row.original.id ? (
                      <td colSpan={row.getAllCells().length}>{renameEditor}</td>
                    ) : columnOrder.flatMap((id) => {
                      const cell = row.getAllCells().find((candidate) => candidate.column.id === id)
                      if (!cell) return []
                      return cell.column.id === 'title' ? [
                        <th key={cell.id} scope="row" className="relative">
                          {flexRender(cell.column.columnDef.cell, cell.getContext())}
                        </th>,
                      ] : [
                        <td key={cell.id} className={cn(cell.column.id === 'lastActivity' && 'hidden sm:table-cell', cell.column.id === 'actions' && 'text-right')}>
                          {flexRender(cell.column.columnDef.cell, cell.getContext())}
                        </td>,
                      ]
                    })}
                  </tr>
                ))}
              </tbody>
            </table>
            <PaginationFooter
              page={page}
              pageCount={pageCount}
              hrefFor={(nextPage) => hrefFor(pagePath, search, { page: nextPage })}
              labels={labels}
              navLabel={labels.title}
              navClassName="flex flex-wrap items-center gap-3 border-t border-border px-4 py-3"
            >
              <form ref={limitFormRef} method="get" action={pagePath} className="ml-auto flex items-end gap-2">
                <div>
                  <label htmlFor="conversation-limit" className="block text-sm font-medium">{labels.pageSize}</label>
                  <Select
                    id="conversation-limit"
                    name="limit"
                    defaultValue={String(limit)}
                    className="mt-1 min-h-11 w-auto"
                    items={[10, 20, 50, 100].map((size) => ({ value: String(size), label: String(size) }))}
                    onValueChange={() => { window.setTimeout(() => limitFormRef.current?.requestSubmit(), 0) }}
                  />
                </div>
                <HiddenInputs fields={[['q', search.q]]} />
                <button type="submit" className={cn(buttonVariants({ variant: 'outline' }), 'min-h-11')}>{labels.apply}</button>
              </form>
            </PaginationFooter>
          </div>
        </>
      )}


      <Dialog
        open={deleteTarget !== null}
        onClose={closeDelete}
        title={labels.deleteTitle}
        closeLabel={labels.close}
        size="sm"
        preventClose={deleteBusy}
        aria-modal="true"
        role="alertdialog"
      >
        {deleteTarget && deleteCopy ? (
          <div className="flex flex-col gap-4">
            <p className="text-sm">{deleteCopy.body}</p>
            <p className="text-sm text-muted-foreground">{deleteCopy.behavior}</p>
            <p className="text-xs text-muted-foreground">{deleteCopy.storageNote}</p>
            {deleteError ? (
              <Alert ref={deleteErrorRef} tabIndex={-1} role="alert" variant="destructive" className="outline-none">
                <span>{deleteError}</span>
              </Alert>
            ) : null}
            <div className="flex flex-wrap justify-end gap-2">
              <Button type="button" variant="outline" className="min-h-11" onClick={closeDelete} disabled={deleteBusy}>
                {labels.cancel}
              </Button>
              <Button type="button" variant="destructive" className="min-h-11" onClick={() => { void confirmDelete() }} disabled={deleteBusy || !csrf}>
                {deleteBusy ? labels.deletingBusy : deleteTarget.deletionState === 'deletion_pending' ? labels.deleteRetry : labels.deleteConfirm}
              </Button>
            </div>
          </div>
        ) : null}
      </Dialog>
    </div>
  )
}
