import {
  ArrowRightLeft,
  Building2,
  Coins,
  Database,
  Download,
  History,
  Inbox,
  KeyRound,
  ListOrdered,
  Mail,
  MailPlus,
  Network,
  ReceiptText,
  ScanText,
  Settings,
  ShieldCheck,
  Sparkles,
  Trash2,
  TriangleAlert,
  UserRound,
  Users,
  Webhook,
  type LucideIcon,
} from 'lucide-react'

// Shared glyphs for manifest icon keys (scopes and pages).
export const SETTINGS_ICONS: Record<string, LucideIcon> = {
  workspace: Building2,
  clients: Users,
  transactions: ReceiptText,
  finance: ReceiptText,
  files: Download,
  ai: Sparkles,
  people: Users,
  communications: Mail,
  integrations: Network,
  data: Database,
  managed: Building2,
  danger: TriangleAlert,
  general: Settings,
  currencies: Coins,
  engagementStages: ListOrdered,
  clientFields: ScanText,
  intake: Inbox,
  replySources: ScanText,
  clientFollowups: Mail,
  transactionSettings: ReceiptText,
  stripe: ReceiptText,
  receivableReminders: ReceiptText,
  members: Users,
  invitations: MailPlus,
  roles: ShieldCheck,
  email: Mail,
  webhooks: Webhook,
  provisioning: Network,
  tokens: KeyRound,
  memberTokens: UserRound,
  export: Download,
  audit: History,
  managedWorkspaces: Building2,
  ownership: ArrowRightLeft,
  deletion: Trash2,
}

export function settingsIcon(iconKey: string | undefined): LucideIcon | undefined {
  return iconKey ? SETTINGS_ICONS[iconKey] : undefined
}

export function SettingsIcon({
  iconKey,
  size = 16,
  className,
}: {
  iconKey: string | undefined
  size?: 16 | 18 | 32
  className?: string
}) {
  const Icon = settingsIcon(iconKey)
  if (!Icon) return null
  return <Icon size={size} strokeWidth={2} aria-hidden="true" className={className ?? 'shrink-0'} />
}
