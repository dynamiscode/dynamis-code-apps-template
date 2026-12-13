// DEV/QA ONLY — internal component gallery (P20, plan §11). Renders every
// ui primitive × state × theme (saved Light/Dark/System preference)
// on one screen as the design system's living spec. Not linked
// from production navigation; reachable only by typing /dev-gallery.
import { useState, type ReactNode } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { Plus, Search, TrendingUp } from 'lucide-react'
import { Alert } from '../components/ui/alert'
import { Badge } from '../components/ui/badge'
import { Button } from '../components/ui/button'
import { Checkbox } from '../components/ui/checkbox'
import { Dialog } from '../components/ui/dialog'
import { Input } from '../components/ui/input'
import { NativeSelect } from '../components/ui/native-select'
import { Panel } from '../components/ui/panel'
import { Textarea } from '../components/ui/textarea'
import { BrandMark, BrandMarkIcon } from '../components/BrandMark'
import { BarSeries, Sparkline, StatCard, type ChartTone } from '../components/charts'
import { FilterPanel } from '../components/FilterPanel'
import { createLabels, useLabels } from '../lib/locale'

const LABELS = createLabels({
  title: 'Component gallery',
  intro: 'Dev/QA only. Every primitive, state and chart in one place. Switch theme with your saved Light/Dark/System preference.',
  buttons: 'Buttons',
  forms: 'Form controls',
  badges: 'Badges',
  panelsAlerts: 'Panels and alerts',
  dialog: 'Dialog',
  openDialog: 'Open dialog',
  dialogBody: 'Sample dialog body. Esc, backdrop click and the close button all dismiss it.',
  close: 'Close',
  filters: 'Filter panel',
  apply: 'Apply',
  charts: 'Charts',
  brand: 'Brand',
  name: 'Name',
  namePlaceholder: 'Type a name',
  invalidName: 'Enter a valid name.',
  status: 'Status',
  active: 'Active',
  notes: 'Notes',
  notesPlaceholder: 'Write notes',
  invalidNotes: 'Notes are too long.',
  accept: 'Accept terms',
  disabledOption: 'Disabled option',
  defaultBadge: 'Default',
  secondaryBadge: 'Secondary',
  outlineBadge: 'Outline',
  destructiveBadge: 'Destructive',
  successBadge: 'Success',
  warningBadge: 'Warning',
  infoBadge: 'Info',
  panelBody: 'Panel body text.',
  alertDefault: 'Default alert message.',
  alertDestructive: 'Destructive alert message.',
  alertSuccess: 'Success alert message.',
  alertWarning: 'Warning alert message.',
  revenue: 'Revenue',
  revenueDetail: 'Up 12% this month',
  noData: 'No data yet',
  trend: 'Trend',
  months: 'By month',
  jan: 'Jan',
  feb: 'Feb',
  mar: 'Mar',
  apr: 'Apr',
  variantLabel: 'Variant',
  sizeLabel: 'Size',
  disabled: 'Disabled',
  busy: 'Busy',
}, {
  title: 'Galería de componentes',
  intro: 'Solo desarrollo/QA. Todos los primitivos, estados y gráficos en un solo lugar. Cambia el tema con tu preferencia guardada Claro/Oscuro/Sistema.',
  buttons: 'Botones',
  forms: 'Controles de formulario',
  badges: 'Insignias',
  panelsAlerts: 'Paneles y alertas',
  dialog: 'Diálogo',
  openDialog: 'Abrir diálogo',
  dialogBody: 'Cuerpo de diálogo de ejemplo. Esc, clic en el fondo y el botón de cierre lo cierran.',
  close: 'Cerrar',
  filters: 'Panel de filtros',
  apply: 'Aplicar',
  charts: 'Gráficos',
  brand: 'Marca',
  name: 'Nombre',
  namePlaceholder: 'Escribe un nombre',
  invalidName: 'Ingresa un nombre válido.',
  status: 'Estado',
  active: 'Activo',
  notes: 'Notas',
  notesPlaceholder: 'Escribe notas',
  invalidNotes: 'Las notas son demasiado largas.',
  accept: 'Aceptar los términos',
  disabledOption: 'Opción deshabilitada',
  defaultBadge: 'Predeterminado',
  secondaryBadge: 'Secundario',
  outlineBadge: 'Contorno',
  destructiveBadge: 'Destructivo',
  successBadge: 'Éxito',
  warningBadge: 'Advertencia',
  infoBadge: 'Info',
  panelBody: 'Texto del panel.',
  alertDefault: 'Mensaje de alerta predeterminado.',
  alertDestructive: 'Mensaje de alerta destructivo.',
  alertSuccess: 'Mensaje de alerta de éxito.',
  alertWarning: 'Mensaje de alerta de advertencia.',
  revenue: 'Ingresos',
  revenueDetail: 'Subió 12% este mes',
  noData: 'Aún no hay datos',
  trend: 'Tendencia',
  months: 'Por mes',
  jan: 'Ene',
  feb: 'Feb',
  mar: 'Mar',
  apr: 'Abr',
  variantLabel: 'Variante',
  sizeLabel: 'Tamaño',
  disabled: 'Deshabilitado',
  busy: 'Ocupado',
})

const BUTTON_VARIANTS = ['default', 'destructive', 'outline', 'secondary', 'ghost', 'link'] as const
const BUTTON_SIZES = ['default', 'touch', 'sm', 'lg', 'icon'] as const
const BADGE_VARIANTS = ['default', 'secondary', 'outline', 'destructive', 'success', 'warning', 'info'] as const
const ALERT_VARIANTS = ['default', 'destructive', 'success', 'warning'] as const
const CHART_TONES: ChartTone[] = ['primary', 'success', 'warning', 'muted']

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-4">
      <h2 className="text-lg font-semibold">{title}</h2>
      {children}
    </section>
  )
}

function Field({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) {
  return (
    <label className="flex flex-col gap-1.5 text-sm font-medium">
      <span>{label}</span>
      {children}
      {hint ? <span role="alert" className="text-sm font-normal text-destructive">{hint}</span> : null}
    </label>
  )
}

function GalleryPage() {
  const labels = useLabels(LABELS)
  const [dialogOpen, setDialogOpen] = useState(false)
  const [dialogSize, setDialogSize] = useState<'sm' | 'md' | 'form'>('md')

  const badgeText: Record<(typeof BADGE_VARIANTS)[number], string> = {
    default: labels.defaultBadge,
    secondary: labels.secondaryBadge,
    outline: labels.outlineBadge,
    destructive: labels.destructiveBadge,
    success: labels.successBadge,
    warning: labels.warningBadge,
    info: labels.infoBadge,
  }
  const alertText: Record<(typeof ALERT_VARIANTS)[number], string> = {
    default: labels.alertDefault,
    destructive: labels.alertDestructive,
    success: labels.alertSuccess,
    warning: labels.alertWarning,
  }

  return (
    <main className="mx-auto flex w-full max-w-5xl flex-col gap-10 p-6">
      <div>
        <h1 className="text-2xl font-semibold tracking-tight">{labels.title}</h1>
        <p className="mt-1 text-sm text-muted-foreground">{labels.intro}</p>
      </div>

      <Section title={labels.buttons}>
        <div className="flex flex-col gap-4">
          {BUTTON_VARIANTS.map((variant) => (
            <div key={variant} className="flex flex-wrap items-center gap-3">
              <span className="w-24 text-sm text-muted-foreground">{variant}</span>
              {BUTTON_SIZES.map((size) => (
                <Button key={size} type="button" variant={variant} size={size} aria-label={size === 'icon' ? `${variant} icon` : undefined}>
                  {size === 'icon' ? <Plus size={16} aria-hidden="true" /> : size === 'touch' ? labels.variantLabel : size === 'sm' ? labels.sizeLabel : variant}
                </Button>
              ))}
              <Button type="button" variant={variant} disabled>{labels.disabled}</Button>
            </div>
          ))}
          <div className="flex flex-wrap items-center gap-3">
            <span className="w-24 text-sm text-muted-foreground">state</span>
            <Button type="button" aria-busy="true" disabled>{labels.busy}</Button>
            <Button type="button" variant="outline" disabled>{labels.disabled}</Button>
          </div>
        </div>
      </Section>

      <Section title={labels.forms}>
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label={labels.name}>
            <Input placeholder={labels.namePlaceholder} />
          </Field>
          <Field label={labels.name} hint={labels.invalidName}>
            <Input error defaultValue="Ada" />
          </Field>
          <Field label={labels.name}>
            <Input defaultValue="Ada Lovelace" disabled />
          </Field>
          <Field label={labels.name}>
            <Input defaultValue="Read only" readOnly />
          </Field>
          <Field label={labels.status}>
            <NativeSelect defaultValue="active">
              <option value="active">{labels.active}</option>
              <option value="off" disabled>{labels.disabledOption}</option>
            </NativeSelect>
          </Field>
          <Field label={labels.status} hint={labels.invalidName}>
            <NativeSelect error defaultValue="active">
              <option value="active">{labels.active}</option>
            </NativeSelect>
          </Field>
          <Field label={labels.status}>
            <NativeSelect disabled defaultValue="active">
              <option value="active">{labels.active}</option>
            </NativeSelect>
          </Field>
          <Field label={labels.notes}>
            <Textarea placeholder={labels.notesPlaceholder} />
          </Field>
          <Field label={labels.notes} hint={labels.invalidNotes}>
            <Textarea error defaultValue="Draft" />
          </Field>
          <Field label={labels.notes}>
            <Textarea disabled defaultValue="Locked" />
          </Field>
          <div className="flex flex-col gap-3">
            <label className="flex items-center gap-2 text-sm">
              <Checkbox /> {labels.accept}
            </label>
            <label className="flex items-center gap-2 text-sm">
              <Checkbox defaultChecked /> {labels.accept}
            </label>
            <label className="flex items-center gap-2 text-sm">
              <Checkbox
                ref={(el) => { if (el) el.indeterminate = true }}
              /> {labels.accept} (indeterminate)
            </label>
            <label className="flex items-center gap-2 text-sm">
              <Checkbox disabled /> {labels.disabledOption}
            </label>
            <label className="flex items-center gap-2 text-sm">
              <Checkbox defaultChecked disabled /> {labels.disabledOption}
            </label>
          </div>
        </div>
      </Section>

      <Section title={labels.badges}>
        <div className="flex flex-wrap gap-2">
          {BADGE_VARIANTS.map((variant) => (
            <Badge key={variant} variant={variant}>{badgeText[variant]}</Badge>
          ))}
        </div>
      </Section>

      <Section title={labels.panelsAlerts}>
        <div className="grid gap-4 sm:grid-cols-2">
          <Panel padding="p5"><p className="text-sm">{labels.panelBody} (p5)</p></Panel>
          <Panel padding="p6"><p className="text-sm">{labels.panelBody} (p6)</p></Panel>
        </div>
        <div className="flex flex-col gap-3">
          {ALERT_VARIANTS.map((variant) => (
            <Alert key={variant} variant={variant}>{alertText[variant]}</Alert>
          ))}
        </div>
      </Section>

      <Section title={labels.dialog}>
        <div className="flex flex-wrap gap-3">
          {(['sm', 'md', 'form'] as const).map((size) => (
            <Button
              key={size}
              type="button"
              variant="outline"
              onClick={() => { setDialogSize(size); setDialogOpen(true) }}
            >
              {labels.openDialog} ({size})
            </Button>
          ))}
        </div>
        <Dialog
          open={dialogOpen}
          onClose={() => setDialogOpen(false)}
          size={dialogSize}
          title={labels.dialog}
          closeLabel={labels.close}
        >
          <p className="text-sm">{labels.dialogBody}</p>
          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" onClick={() => setDialogOpen(false)}>{labels.close}</Button>
            <Button type="button" onClick={() => setDialogOpen(false)}>{labels.apply}</Button>
          </div>
        </Dialog>
      </Section>

      <Section title={labels.filters}>
        <FilterPanel count={2} labels={{ filters: labels.filters }}>
          <div className="flex flex-col gap-3 p-4">
            <Field label={labels.status}>
              <NativeSelect defaultValue="active">
                <option value="active">{labels.active}</option>
              </NativeSelect>
            </Field>
            <label className="flex items-center gap-2 text-sm">
              <Checkbox defaultChecked /> {labels.accept}
            </label>
            <Button type="button">{labels.apply}</Button>
          </div>
        </FilterPanel>
      </Section>

      <Section title={labels.charts}>
        <div className="grid gap-4 sm:grid-cols-3">
          <StatCard label={labels.revenue} value="$12,400" detail={labels.revenueDetail} icon={TrendingUp} tone="primary" sparkline={[2, 4, 3, 6, 5, 8]} sparklineLabel={labels.trend} />
          <StatCard label={labels.revenue} value={null} emptyLabel={labels.noData} icon={TrendingUp} tone="muted" />
          <StatCard label={labels.revenue} value="0" detail={labels.noData} tone="warning" sparkline={[0, 0, 0]} sparklineLabel={labels.trend} emptyLabel={labels.noData} />
        </div>
        <div className="flex flex-wrap items-end gap-6">
          {CHART_TONES.map((tone) => (
            <Sparkline key={tone} data={[1, 3, 2, 5, 4]} label={`${labels.trend} ${tone}`} tone={tone} />
          ))}
          <Sparkline data={[1]} label={labels.trend} emptyLabel={labels.noData} />
          <Sparkline data={[]} label={labels.trend} emptyLabel={labels.noData} />
        </div>
        <Panel padding="p5">
          <BarSeries
            data={[
              { label: labels.jan, value: 4, tone: 'primary' },
              { label: labels.feb, value: 7, tone: 'success' },
              { label: labels.mar, value: 3, tone: 'warning' },
              { label: labels.apr, value: 0, tone: 'muted' },
            ]}
            label={labels.months}
            emptyLabel={labels.noData}
          />
          <BarSeries data={[]} label={labels.months} emptyLabel={labels.noData} />
        </Panel>
      </Section>

      <Section title={labels.brand}>
        <div className="flex flex-wrap items-end gap-6">
          <BrandMarkIcon className="h-4 w-4" />
          <BrandMarkIcon className="h-6 w-6" />
          <BrandMarkIcon className="h-8 w-8" />
          <BrandMarkIcon className="h-12 w-12" />
          <BrandMark />
          <span className="inline-flex rounded-md bg-primary px-3 py-2 text-primary-foreground">
            <BrandMark />
          </span>
        </div>
        <p className="flex items-center gap-2 text-sm text-muted-foreground">
          <Search size={16} aria-hidden="true" /> lucide sample
        </p>
      </Section>
    </main>
  )
}

export const Route = createFileRoute('/dev-gallery')({
  component: GalleryPage,
})
