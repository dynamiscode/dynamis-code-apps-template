import type { ReactNode } from 'react'
import { Link } from '@tanstack/react-router'
import {
  Briefcase,
  CalendarDays,
  CalendarRange,
  ChevronRight,
  Folder,
  ReceiptText,
  Upload,
  Users,
  Wallet,
  type LucideIcon,
} from 'lucide-react'
import type { HomeAction, HomeActivity } from '../../server/private-ui-types'
import type { WorkspaceHomeMoneyMonth, WorkspaceHomeNextBooking } from '../../server/workspace-home'
import { formatDate, formatMoney, formatNumber, resolveIntlLocale } from '../../lib/format'
import { BrandMarkIcon } from '../BrandMark'
import { StatCard } from '../charts'
import { Panel } from '../ui/panel'
import { cn } from '../../lib/utils'

// Dashboard sections for workspace home. Every number/label arrives from
// the loader (home payload or additive list/summary fetches); null stays
// null and renders StatCard's empty state, never a fabricated zero.

function StatsAndNextUpSkeleton() {
  return (
    <div aria-hidden="true" className="flex flex-col gap-8">
      <section>
        <div className="h-6 w-40 animate-pulse rounded-md bg-muted" />
        <div className="mt-3 grid grid-cols-2 gap-3 lg:grid-cols-4">
          {Array.from({ length: 4 }, (_, index) => (
            <div key={index} className="h-28 min-w-0 animate-pulse rounded-lg bg-muted" />
          ))}
        </div>
      </section>
      <section>
        <div className="h-6 w-32 animate-pulse rounded-md bg-muted" />
        <div className="mt-3 h-24 animate-pulse rounded-lg bg-muted" />
      </section>
    </div>
  )
}

export function HomeExtrasSkeleton({ label }: { label: string }) {
  return (
    <div role="status" aria-busy="true" className="flex flex-col gap-8">
      <span className="sr-only">{label}</span>
      <StatsAndNextUpSkeleton />
    </div>
  )
}

// Route pending rendered inside the AppShell: home-shaped placeholders for the
// hero, stats, next booking, activity, and action sections.
export function HomePending({ label }: { label: string }) {
  return (
    <div role="status" aria-busy="true" className="flex flex-col gap-8">
      <span className="sr-only">{label}</span>
      <div aria-hidden="true" className="flex flex-col gap-8">
        <div className="h-56 animate-pulse rounded-2xl bg-muted" />
        <StatsAndNextUpSkeleton />
        <div className="grid gap-4 sm:grid-cols-2">
          <div className="h-28 animate-pulse rounded-lg bg-muted" />
          <div className="h-28 animate-pulse rounded-lg bg-muted" />
        </div>
      </div>
    </div>
  )
}

export type HomeDashboardLabels = {
  greetingMorning: string
  greetingAfternoon: string
  greetingEvening: string
  glanceTitle: string
  clients: string
  openEngagements: string
  moneyThisMonth: string
  files: string
  notAvailable: string
  viewSchedule: string
  viewMoney: string
  nextUpTitle: string
  createFirstEngagement: string
  createEngagementCta: string
  nextUpEmptyDesc: string
  overdue: string
  dueToday: string
  moved: string
  activityTitle: string
  noActivity: string
  actionAddClient: string
  actionAddClientDesc: string
  actionRecordEntry: string
  actionRecordEntryDesc: string
  actionUploadFile: string
  actionUploadFileDesc: string
}

function greetingForHour(hour: number, labels: HomeDashboardLabels): string {
  if (hour < 12) return labels.greetingMorning
  if (hour < 20) return labels.greetingAfternoon
  return labels.greetingEvening
}

export function HomeHero({
  workspaceName,
  firstName,
  summary,
  base,
  locale,
  labels,
}: {
  workspaceName: string
  firstName: string
  summary: ReactNode
  base: string
  locale: string
  labels: HomeDashboardLabels
}) {
  const now = new Date()
  const fullDate = new Intl.DateTimeFormat(resolveIntlLocale(locale), {
    weekday: 'long',
    month: 'long',
    day: 'numeric',
    year: 'numeric',
  }).format(now)
  const schedulingHref: string = `${base}/scheduling`
  const transactionsHref: string = `${base}/transactions`
  const panelText = 'text-hero-text'
  return (
    <section
      className={cn(
        'relative overflow-hidden rounded-2xl bg-hero-bg p-6 sm:p-8',
        panelText,
      )}
    >
      <div
        aria-hidden
        className="absolute -right-20 -top-24 size-80 rounded-full bg-hero-glow"
      />
      <BrandMarkIcon
        className="pointer-events-none absolute -bottom-8 -right-4 size-56 text-primary/10"
      />
      <div className="relative flex flex-col gap-2">
        <p className="flex items-center gap-2 text-sm font-medium text-hero-accent">
          <CalendarDays size={16} aria-hidden />
          {fullDate}
        </p>
        <h1 className="text-3xl font-semibold tracking-tight sm:text-4xl">
          {greetingForHour(now.getHours(), labels)}, {firstName}
        </h1>
        <p className="max-w-xl text-base text-hero-text/80">
          {workspaceName}
          {summary}
        </p>
        <div className="mt-4 flex flex-wrap gap-3">
          <Link
            to={schedulingHref}
            className="inline-flex min-h-11 items-center gap-2 rounded-full bg-primary px-5 py-2 text-sm font-semibold text-primary-foreground hover:bg-primary/90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
          >
            <CalendarRange size={16} aria-hidden />
            {labels.viewSchedule}
          </Link>
          <Link
            to={transactionsHref}
            className="inline-flex min-h-11 items-center gap-2 rounded-full border border-hero-text/35 px-5 py-2 text-sm font-semibold hover:bg-white/10 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
          >
            <Wallet size={16} aria-hidden />
            {labels.viewMoney}
          </Link>
        </div>
      </div>
    </section>
  )
}

export function HomeStats({
  clientCount,
  openEngagementCount,
  moneyMonth,
  fileCount,
  locale,
  labels,
}: {
  clientCount: number | null
  openEngagementCount: number | null
  moneyMonth: WorkspaceHomeMoneyMonth | null
  fileCount: number | null
  locale: string
  labels: HomeDashboardLabels
}) {
  const count = (value: number | null) => (value === null ? null : formatNumber(value, locale))
  return (
    <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
      <StatCard
        className="min-w-0"
        label={labels.clients}
        value={count(clientCount)}
        icon={Users}
        tone="success"
        emptyLabel={labels.notAvailable}
      />
      <StatCard
        className="min-w-0"
        label={labels.openEngagements}
        value={count(openEngagementCount)}
        icon={Briefcase}
        tone="primary"
        emptyLabel={labels.notAvailable}
      />
      <StatCard
        className="min-w-0"
        label={labels.moneyThisMonth}
        value={
          moneyMonth
            ? formatMoney(moneyMonth.netMinor, moneyMonth.currency, locale, moneyMonth.decimals ?? undefined)
            : null
        }
        icon={Wallet}
        tone="warning"
        emptyLabel={labels.notAvailable}
      />
      <StatCard
        className="min-w-0"
        label={labels.files}
        value={count(fileCount)}
        icon={Folder}
        tone="primary"
        emptyLabel={labels.notAvailable}
      />
    </div>
  )
}

function dateTileParts(isoDate: string): { month: string; day: string } | null {
  const match = /^(\d{4})-(\d{2})-(\d{2})/.exec(isoDate)
  if (!match) return null
  const month = new Intl.DateTimeFormat('en', { month: 'short', timeZone: 'UTC' }).format(
    new Date(Date.UTC(Number(match[1]), Number(match[2]) - 1, Number(match[3]))),
  )
  return { month: month.toUpperCase(), day: match[3]! }
}

function DateTile({ isoDate }: { isoDate: string }) {
  const parts = dateTileParts(isoDate)
  if (!parts) return null
  return (
    <div
      aria-hidden
      className="flex size-16 shrink-0 flex-col items-center justify-center rounded-lg bg-primary/15 text-primary"
    >
      <span className="text-xs font-semibold tracking-wide">{parts.month}</span>
      <span className="text-xl font-bold leading-tight tabular-nums">{parts.day}</span>
    </div>
  )
}

export function NextUpCard({
  booking,
  dueAction,
  base,
  labels,
}: {
  booking: WorkspaceHomeNextBooking | null
  dueAction: HomeAction | null
  base: string
  labels: HomeDashboardLabels
}) {
  const href = booking ? `${base}/scheduling` : dueAction ? `${base}/engagements/${dueAction.engagementId}` : null
  const createHref: string = `${base}/engagements/new`
  const title = booking?.title ?? dueAction?.text ?? labels.createFirstEngagement
  const meta = booking
    ? [
        `${booking.startInput.slice(11, 16)}–${booking.endLabel}`,
        booking.resourceName,
        booking.engagementLabel ?? '',
      ]
        .filter(Boolean)
        .join(' · ')
    : dueAction
      ? `${dueAction.engagementName} · ${dueAction.clientName} · ${dueAction.overdue ? labels.overdue : labels.dueToday}`
      : labels.nextUpEmptyDesc
  const isoDate = booking?.startInput ?? dueAction?.dueDate ?? null

  const body = (
    <>
      {isoDate ? (
        <DateTile isoDate={isoDate} />
      ) : (
        <div
          aria-hidden
          className="flex size-16 shrink-0 items-center justify-center rounded-lg bg-primary/15 text-primary"
        >
          <Briefcase size={24} />
        </div>
      )}
      <div className="min-w-0 flex-1">
        <h3 className="break-words text-base font-semibold">{title}</h3>
        <p className="mt-0.5 break-words text-sm text-muted-foreground">{meta}</p>
        {!href ? (
          <p className="mt-2 text-sm font-medium text-primary">
            {labels.createEngagementCta} <span aria-hidden>→</span>
          </p>
        ) : null}
      </div>
      {href ? <ChevronRight size={20} aria-hidden className="shrink-0 text-muted-foreground" /> : null}
    </>
  )

  return (
    <section aria-labelledby="home-next-up">
      <h2 id="home-next-up" className="text-lg font-semibold tracking-tight">
        {labels.nextUpTitle}
      </h2>
      {href ? (
        <Link to={href} className="mt-3 block rounded-lg focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
          <Panel className="min-h-11 flex-row items-center gap-4 p-5 transition hover:bg-accent/60">{body}</Panel>
        </Link>
      ) : (
        <Panel className="mt-3 flex-row items-center gap-4 p-5">
          {body}
          <Link
            to={createHref}
            aria-label={labels.createEngagementCta}
            className="flex min-h-11 min-w-11 items-center justify-center rounded-md text-muted-foreground hover:bg-muted"
          >
            <ChevronRight size={20} aria-hidden />
          </Link>
        </Panel>
      )}
    </section>
  )
}

function initials(name: string): string {
  const words = name.trim().split(/\s+/).filter(Boolean)
  if (words.length === 0) return '?'
  return words
    .slice(0, 2)
    .map((word) => word[0]!.toUpperCase())
    .join('')
}

function activityText(event: HomeActivity, labels: HomeDashboardLabels): string {
  if (event.kind === 'engagement_move') {
    return `${event.engagementName} ${labels.moved} ${event.toStageName}`
  }
  return event.text
}

type StoryAction = { href: string; title: string; desc: string; Icon: LucideIcon; toneClass: string }

export function StoryRows({
  activity,
  activityAvailable,
  base,
  locale,
  showActions,
  labels,
}: {
  activity: HomeActivity[]
  activityAvailable: boolean
  base: string
  locale: string
  showActions: boolean
  labels: HomeDashboardLabels
}) {
  const actions: StoryAction[] = [
    {
      href: `${base}/clients/new`,
      title: labels.actionAddClient,
      desc: labels.actionAddClientDesc,
      Icon: Users,
      toneClass: 'bg-success/15 text-success-content',
    },
    {
      href: `${base}/transactions`,
      title: labels.actionRecordEntry,
      desc: labels.actionRecordEntryDesc,
      Icon: ReceiptText,
      toneClass: 'bg-warning/15 text-warning-content',
    },
    {
      href: `${base}/files`,
      title: labels.actionUploadFile,
      desc: labels.actionUploadFileDesc,
      Icon: Upload,
      toneClass: 'bg-primary/15 text-primary',
    },
  ]

  return (
    <section aria-labelledby="home-activity">
      <h2 id="home-activity" className="text-lg font-semibold tracking-tight">
        {labels.activityTitle}
      </h2>
      {!activityAvailable ? (
        <p className="mt-2 text-sm text-muted-foreground">{labels.notAvailable}</p>
      ) : activity.length === 0 && !showActions ? (
        <p className="mt-2 text-sm text-muted-foreground">{labels.noActivity}</p>
      ) : (
        <ul className="mt-3 flex flex-col">
          {activity.length > 0
            ? activity.slice(0, 3).map((event, index) => {
                const href = event.engagementId
                  ? `${base}/engagements/${event.engagementId}`
                  : event.clientId
                    ? `${base}/clients/${event.clientId}`
                    : base
                const move = event.kind === 'engagement_move'
                return (
                  <li key={`${event.kind}-${event.createdAt}-${index}`}>
                    <Link
                      to={href}
                      className="flex min-h-11 items-center gap-3 rounded-lg px-2 py-3 hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      <span
                        aria-hidden
                        className={cn(
                          'flex size-10 shrink-0 items-center justify-center rounded-full text-sm font-semibold',
                          move ? 'bg-primary/15 text-primary' : 'bg-success/15 text-success-content',
                        )}
                      >
                        {initials(move ? event.engagementName || event.clientName : event.clientName)}
                      </span>
                      <span className="min-w-0 flex-1">
                        <span className="block break-words text-sm font-medium">{activityText(event, labels)}</span>
                        <span className="block break-words text-sm text-muted-foreground">
                          {event.clientName} ·{' '}
                          <time dateTime={event.createdAt}>{formatDate(event.createdAt, locale)}</time>
                        </span>
                      </span>
                      <ChevronRight size={16} aria-hidden className="shrink-0 text-muted-foreground" />
                    </Link>
                  </li>
                )
              })
            : actions.map(({ href, title, desc, Icon, toneClass }) => (
                <li key={href}>
                  <Link
                    to={href}
                    className="flex min-h-11 items-center gap-3 rounded-lg px-2 py-3 hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                  >
                    <span
                      aria-hidden
                      className={cn(
                        'flex size-10 shrink-0 items-center justify-center rounded-full',
                        toneClass,
                      )}
                    >
                      <Icon size={18} />
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="block break-words text-sm font-medium">{title}</span>
                      <span className="block break-words text-sm text-muted-foreground">{desc}</span>
                    </span>
                    <ChevronRight size={16} aria-hidden className="shrink-0 text-muted-foreground" />
                  </Link>
                </li>
              ))}
        </ul>
      )}
    </section>
  )
}
