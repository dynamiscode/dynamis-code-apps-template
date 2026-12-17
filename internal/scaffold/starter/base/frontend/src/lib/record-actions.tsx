import type { ReactNode } from 'react'
import {
  Archive,
  ArrowUpRight,
  Ban,
  Copy,
  Download,
  Eye,
  History,
  Pencil,
  RefreshCw,
  RotateCcw,
  Send,
  Trash2,
  type LucideIcon,
} from 'lucide-react'
import type { operations } from '../server/private-ui-schema'

// Generated private UI OpenAPI operation IDs. Action metadata names the
// contract operation a row action reaches without hand-writing wire strings.
export type PrivateUIOperationId = keyof operations

export type RecordActionKind =
  | 'open'
  | 'details'
  | 'download'
  | 'versions'
  | 'copy'
  | 'archive'
  | 'restore'
  | 'rename'
  | 'delete'
  | 'resend'
  | 'revoke'
  | 'rotate'

export type RecordActionRisk = 'read' | 'write'

type RecordActionDefinition = {
  icon: LucideIcon
  risk: RecordActionRisk
  destructive?: boolean
}

const RECORD_ACTIONS: Record<RecordActionKind, RecordActionDefinition> = {
  open: { icon: ArrowUpRight, risk: 'read' },
  details: { icon: Eye, risk: 'read' },
  download: { icon: Download, risk: 'read' },
  versions: { icon: History, risk: 'read' },
  copy: { icon: Copy, risk: 'read' },
  archive: { icon: Archive, risk: 'write' },
  restore: { icon: RotateCcw, risk: 'write' },
  rename: { icon: Pencil, risk: 'write' },
  delete: { icon: Trash2, risk: 'write', destructive: true },
  resend: { icon: Send, risk: 'write' },
  revoke: { icon: Ban, risk: 'write', destructive: true },
  rotate: { icon: RefreshCw, risk: 'write' },
}

export type RecordActionOptions = {
  label: string
  href?: string
  onSelect?: () => void
  disabled?: boolean
}

export type RecordActionItem = {
  value: RecordActionKind
  label: string
  icon: ReactNode
  href?: string
  onSelect?: () => void
  disabled?: boolean
  destructive?: boolean
  risk: RecordActionRisk
  operationId?: PrivateUIOperationId
}

export function recordAction(
  kind: RecordActionKind,
  options: RecordActionOptions,
  operationId?: PrivateUIOperationId,
): RecordActionItem {
  const metadata = RECORD_ACTIONS[kind]
  const Icon = metadata.icon
  return {
    value: kind,
    label: options.label,
    icon: <Icon size={16} strokeWidth={2} aria-hidden="true" />,
    href: options.href,
    onSelect: options.onSelect,
    disabled: options.disabled,
    destructive: metadata.destructive,
    risk: metadata.risk,
    operationId,
  }
}

export type RecordEntity =
  | 'client'
  | 'engagement'
  | 'file'
  | 'transaction'
  | 'catalog'
  | 'conversation'

// Row action to generated private UI OpenAPI operation. `satisfies` keeps
// every mapped id valid against the generated schema.
export const RECORD_ENTITY_OPERATIONS = {
  client: { open: 'getClientDetail', archive: 'archiveClient', restore: 'unarchiveClient' },
  engagement: { open: 'getEngagementDetail' },
  file: {
    open: 'getFileDetailContext',
    download: 'downloadFile',
    versions: 'getFileVersionsContext',
    copy: 'getFileCopyContext',
  },
  transaction: { details: 'getWorkspaceTransactions' },
  catalog: {
    archive: 'archiveWorkspaceCatalogEntry',
    restore: 'archiveWorkspaceCatalogEntry',
    delete: 'deleteWorkspaceCatalogEntry',
  },
  conversation: {
    open: 'getAssistantConversation',
    rename: 'renameAssistantConversation',
    delete: 'deleteAssistantConversation',
  },
} as const satisfies Record<RecordEntity, Partial<Record<RecordActionKind, PrivateUIOperationId>>>

export function entityAction(
  entity: RecordEntity,
  kind: RecordActionKind,
  options: RecordActionOptions,
): RecordActionItem {
  const operationsForEntity = RECORD_ENTITY_OPERATIONS[entity] as Partial<
    Record<RecordActionKind, PrivateUIOperationId>
  >
  return recordAction(kind, options, operationsForEntity[kind])
}
