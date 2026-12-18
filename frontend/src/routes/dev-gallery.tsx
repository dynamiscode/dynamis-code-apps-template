// DEV/QA ONLY — internal component gallery (P20, plan §11). Renders every
// ui primitive × state × theme (saved Light/Dark/System preference)
// on one screen as the design system's living spec. Not linked
// from production navigation; reachable only by typing /dev-gallery.
import { useState, type ReactNode } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { Plus, Search, TrendingUp, X } from 'lucide-react'
import {
  Dialog as SdkDialog,
  DialogBackdrop as SdkDialogBackdrop,
  DialogClose as SdkDialogClose,
  DialogContent as SdkDialogContent,
  DialogTitle as SdkDialogTitle,
  DialogViewport,
} from '@ui-sdk/react/dialog'
import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from '../components/ui/accordion'
import { Alert } from '../components/ui/alert'
import { AlertDialog } from '../components/ui/alert-dialog'
import { Autocomplete } from '../components/ui/autocomplete'
import { Avatar, AvatarFallback, AvatarImage } from '../components/ui/avatar'
import { Badge } from '../components/ui/badge'
import { Button, buttonVariants } from '../components/ui/button'
import { Calendar } from '../components/ui/calendar'
import { Checkbox } from '../components/ui/checkbox'
import { Collapsible } from '../components/ui/collapsible'
import { Combobox } from '../components/ui/combobox'
import { DateInput } from '../components/ui/date-input'
import { DatePicker } from '../components/ui/date-picker'
import { Dialog } from '../components/ui/dialog'
import { Drawer } from '../components/ui/drawer'
import { FileInput } from '../components/ui/file-input'
import { HoverCard } from '../components/ui/hover-card'
import { Input, InputClear, InputGroup } from '../components/ui/input'
import { Label } from '../components/ui/label'
import { Menu } from '../components/ui/menu'
import { NumberInput } from '../components/ui/number-input'
import { Panel } from '../components/ui/panel'
import { PasswordInput } from '../components/ui/password-input'
import { Progress } from '../components/ui/progress'
import { Radio, RadioGroup } from '../components/ui/radio'
import { ScrollArea } from '../components/ui/scroll-area'
import { SegmentedControl, SegmentedControlItem } from '../components/ui/segmented-control'
import { Select } from '../components/ui/select'
import { Separator } from '../components/ui/separator'
import { Switch } from '../components/ui/switch'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '../components/ui/tabs'
import { Textarea } from '../components/ui/textarea'
import { TimeInput } from '../components/ui/time-input'
import { Timeline, TimelineConnector, TimelineDescription, TimelineItem, TimelineMarker, TimelineTime, TimelineTitle } from '../components/ui/timeline'
import { toaster } from '../components/ui/toast'
import { Toggle } from '../components/ui/toggle'
import { Tooltip } from '../components/ui/tooltip'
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
  dialogLongBody: 'Long sample paragraph for scroll comparison. The whole dialog or just its content scrolls; Esc, outside press and the close button all dismiss it.',
  openDialogLong: 'Open dialog (long)',
  dialogViewport: 'Dialog viewport (SDK-108 spike)',
  openDialogViewport: 'Open dialog viewport (long)',
  close: 'Close',
  alertDialog: 'Alert dialog',
  openAlertDialog: 'Open alert dialog',
  alertDialogBody: 'Outside press never closes this dialog. Escape or Cancel dismisses it; Confirm runs the action.',
  confirm: 'Confirm',
  cancel: 'Cancel',
  confirmed: 'Confirmed in gallery.',
  plan: 'Plan',
  basic: 'Basic',
  pro: 'Pro',
  notifications: 'Notifications',
  bold: 'Bold',
  filters: 'Filter panel',
  disclosures: 'Collapsible, separator and scroll area',
  collapsibleBody: 'Collapsible panel body.',
  disabledTrigger: 'Disabled collapsible',
  drawer: 'Drawer',
  openDrawer: 'Open drawer',
  openDrawerLeft: 'Open left drawer',
  drawerBody: 'Sample drawer body. Esc, backdrop click, swipe and the close button all dismiss it.',
  tabs: 'Tabs',
  tabOverview: 'Overview',
  tabReports: 'Reports',
  tabOverviewBody: 'Overview panel body.',
  tabReportsBody: 'Reports panel body.',
  apply: 'Apply',
  charts: 'Charts',
  brand: 'Brand',
  name: 'Name',
  namePlaceholder: 'Type a name',
  search: 'Search',
  clearSearch: 'Clear search',
  invalidName: 'Enter a valid name.',
  status: 'Status',
  active: 'Active',
  notes: 'Notes',
  notesPlaceholder: 'Write notes',
  invalidNotes: 'Notes are too long.',
  accept: 'Accept terms',
  disabledOption: 'Disabled option',
  dueDate: 'Due date',
  meetingTime: 'Meeting time',
  chooseDate: 'Choose date',
  previousMonth: 'Previous month',
  nextMonth: 'Next month',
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
  password: 'Password',
  amount: 'Amount',
  increase: 'Increase amount',
  decrease: 'Decrease amount',
  chooseFile: 'Choose file',
  removeFile: 'Remove',
  avatar: 'Avatar',
  menu: 'Menu',
  actions: 'Actions',
  edit: 'Edit',
  deleteItem: 'Delete',
  assignee: 'Assignee',
  city: 'City',
  accordion: 'Accordion',
  hoverCardLink: 'Ada Lovelace',
  hoverCardBody: 'Preview: mathematician and first computer programmer.',
  timeline: 'Timeline',
  eventCreated: 'Created',
  eventUpdated: 'Updated',
  segmented: 'Segmented control',
  listView: 'List',
  gridView: 'Grid',
  progress: 'Progress',
  tooltipHint: 'Helpful hint',
  showToast: 'Show toast',
  toastSaved: 'Saved.',
  undo: 'Undo',
  moreComponents: 'More components',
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
  dialogLongBody: 'Párrafo largo de ejemplo para comparar el desplazamiento. Se desplaza todo el diálogo o solo su contenido; Escape, un clic fuera y el botón de cierre lo cierran.',
  openDialogLong: 'Abrir diálogo (largo)',
  dialogViewport: 'Viewport de diálogo (spike SDK-108)',
  openDialogViewport: 'Abrir viewport de diálogo (largo)',
  close: 'Cerrar',
  alertDialog: 'Diálogo de alerta',
  openAlertDialog: 'Abrir diálogo de alerta',
  alertDialogBody: 'Un clic fuera nunca cierra este diálogo. Escape o Cancelar lo cierran; Confirmar ejecuta la acción.',
  confirm: 'Confirmar',
  cancel: 'Cancelar',
  confirmed: 'Confirmado en la galería.',
  plan: 'Plan',
  basic: 'Básico',
  pro: 'Pro',
  notifications: 'Notificaciones',
  bold: 'Negrita',
  filters: 'Panel de filtros',
  drawer: 'Panel lateral',
  openDrawer: 'Abrir panel',
  openDrawerLeft: 'Abrir panel izquierdo',
  drawerBody: 'Cuerpo de ejemplo del panel. Esc, clic en el fondo, deslizamiento y el botón de cierre lo cierran.',
  apply: 'Aplicar',
  charts: 'Gráficos',
  brand: 'Marca',
  name: 'Nombre',
  namePlaceholder: 'Escribe un nombre',
  search: 'Buscar',
  clearSearch: 'Borrar búsqueda',
  invalidName: 'Ingresa un nombre válido.',
  status: 'Estado',
  active: 'Activo',
  notes: 'Notas',
  notesPlaceholder: 'Escribe notas',
  invalidNotes: 'Las notas son demasiado largas.',
  accept: 'Aceptar los términos',
  disabledOption: 'Opción deshabilitada',
  dueDate: 'Fecha de vencimiento',
  meetingTime: 'Hora de la reunión',
  chooseDate: 'Elegir fecha',
  previousMonth: 'Mes anterior',
  nextMonth: 'Mes siguiente',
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
  password: 'Contraseña',
  amount: 'Monto',
  increase: 'Aumentar monto',
  decrease: 'Disminuir monto',
  chooseFile: 'Elegir archivo',
  removeFile: 'Quitar',
  avatar: 'Avatar',
  menu: 'Menú',
  actions: 'Acciones',
  edit: 'Editar',
  deleteItem: 'Eliminar',
  assignee: 'Responsable',
  city: 'Ciudad',
  accordion: 'Acordeón',
  hoverCardLink: 'Ada Lovelace',
  hoverCardBody: 'Vista previa: matemática y primera programadora.',
  timeline: 'Línea de tiempo',
  eventCreated: 'Creado',
  eventUpdated: 'Actualizado',
  segmented: 'Control segmentado',
  listView: 'Lista',
  gridView: 'Cuadrícula',
  progress: 'Progreso',
  tooltipHint: 'Ayuda útil',
  showToast: 'Mostrar notificación',
  toastSaved: 'Guardado.',
  undo: 'Deshacer',
  moreComponents: 'Más componentes',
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
  const [dialogLongOpen, setDialogLongOpen] = useState(false)
  const [dialogViewportOpen, setDialogViewportOpen] = useState(false)
  const [alertOpen, setAlertOpen] = useState(false)
  const [alertVariant, setAlertVariant] = useState<'default' | 'destructive'>('default')
  const [alertConfirmed, setAlertConfirmed] = useState(false)
  const [drawerLeftOpen, setDrawerLeftOpen] = useState(false)
  const selectItems = [
    { value: 'active', label: labels.active },
    { value: 'off', label: labels.disabledOption, disabled: true },
    { type: 'separator' as const },
    { type: 'group' as const, label: labels.status, items: [{ value: 'archived', label: labels.disabledOption }] },
  ]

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
          <Field label={labels.search}>
            <InputGroup>
              <Input type="search" defaultValue="Ada" aria-label={labels.search} />
              <InputClear aria-label={labels.clearSearch} />
            </InputGroup>
          </Field>
          <Field label={labels.status}>
            <Select defaultValue="active" items={[{ value: 'active', label: labels.active }, { value: "off", label: labels.disabledOption, disabled: true }]} />
          </Field>
          <Field label={labels.status} hint={labels.invalidName}>
            <Select error defaultValue="active" items={[{ value: 'active', label: labels.active }]} />
          </Field>
          <Field label={labels.status}>
            <Select disabled defaultValue="active" items={[{ value: 'active', label: labels.active }]} />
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
              <Checkbox data-verify="checkbox-unchecked" name="gallery-accept" value="yes" /> {labels.accept}
            </label>
            <label className="flex items-center gap-2 text-sm">
              <Checkbox data-verify="checkbox-checked" defaultChecked name="gallery-accept" value="yes" /> {labels.accept}
            </label>
            <label className="flex items-center gap-2 text-sm">
              <Checkbox
                data-verify="checkbox-indeterminate"
                defaultChecked="indeterminate"
              /> {labels.accept} (indeterminate)
            </label>
            <label className="flex items-center gap-2 text-sm">
              <Checkbox data-verify="checkbox-disabled" disabled /> {labels.disabledOption}
            </label>
            <label className="flex items-center gap-2 text-sm">
              <Checkbox defaultChecked disabled /> {labels.disabledOption}
            </label>
          </div>
          <div data-verify="select-demo">
            <Field label={labels.status}>
              <Select items={selectItems} defaultValue="active" aria-label={labels.status} />
            </Field>
          </div>
          <div data-verify="select-error">
            <Field label={labels.status} hint={labels.invalidName}>
              <Select items={selectItems} defaultValue="active" error aria-label={labels.status} />
            </Field>
          </div>
          <div data-verify="select-disabled">
            <Field label={labels.status}>
              <Select items={selectItems} defaultValue="active" disabled aria-label={labels.status} />
            </Field>
          </div>
          <div data-verify="date-input-demo">
            <Field label={labels.dueDate}>
              <DateInput name="gallery-date" defaultValue="2026-10-16" aria-label={labels.dueDate} />
            </Field>
          </div>
          <div data-verify="date-input-error">
            <Field label={labels.dueDate} hint={labels.invalidName}>
              <DateInput name="gallery-date" defaultValue="2026-10-16" error aria-label={labels.dueDate} />
            </Field>
          </div>
          <Field label={labels.dueDate}>
            <DateInput name="gallery-date" defaultValue="2026-10-16" disabled aria-label={labels.dueDate} />
          </Field>
          <div data-verify="time-input-demo">
            <Field label={labels.meetingTime}>
              <TimeInput name="gallery-time" defaultValue="09:30" aria-label={labels.meetingTime} />
            </Field>
          </div>
          <div data-verify="date-picker-demo">
            <Field label={labels.dueDate}>
              <DatePicker
                name="gallery-due"
                defaultValue="2026-10-16"
                aria-label={labels.dueDate}
                triggerLabel={labels.chooseDate}
                previousLabel={labels.previousMonth}
                nextLabel={labels.nextMonth}
              />
            </Field>
          </div>
          <div data-verify="calendar-demo">
            <Field label={labels.dueDate}>
              <Calendar
                defaultValue="2026-10-16"
                aria-label={labels.dueDate}
                previousLabel={labels.previousMonth}
                nextLabel={labels.nextMonth}
              />
            </Field>
          </div>
          <div data-verify="calendar-disabled">
            <Field label={labels.dueDate}>
              <Calendar defaultValue="2026-10-16" disabled aria-label={labels.dueDate} />
            </Field>
          </div>
          <div data-verify="calendar-range">
            <Field label={labels.dueDate}>
              <Calendar
                mode="range"
                months={2}
                defaultValue={['2026-10-12', '2026-10-16']}
                aria-label={labels.dueDate}
                previousLabel={labels.previousMonth}
                nextLabel={labels.nextMonth}
              />
            </Field>
          </div>
          <div className="flex flex-col gap-3">
            <span className="text-sm font-medium">{labels.plan}</span>
            <RadioGroup data-verify="radio-group" name="gallery-plan" defaultValue="basic" className="flex flex-col gap-2">
              <label className="flex items-center gap-2 text-sm">
                <Radio data-verify="radio-basic" value="basic" /> {labels.basic}
              </label>
              <label className="flex items-center gap-2 text-sm">
                <Radio data-verify="radio-pro" value="pro" /> {labels.pro}
              </label>
              <label className="flex items-center gap-2 text-sm">
                <Radio data-verify="radio-disabled" value="off" disabled /> {labels.disabledOption}
              </label>
            </RadioGroup>
            <RadioGroup data-verify="radio-group-disabled" name="gallery-plan-off" defaultValue="basic" disabled className="flex flex-col gap-2">
              <label className="flex items-center gap-2 text-sm">
                <Radio value="basic" /> {labels.basic}
              </label>
            </RadioGroup>
          </div>
          <div className="flex flex-col gap-3">
            <label className="flex items-center gap-2 text-sm">
              <Switch data-verify="switch-off" name="gallery-notifications" value="yes" aria-label={labels.notifications} /> {labels.notifications}
            </label>
            <label className="flex items-center gap-2 text-sm">
              <Switch data-verify="switch-on" name="gallery-notifications" value="yes" defaultChecked aria-label={labels.notifications} /> {labels.notifications}
            </label>
            <label className="flex items-center gap-2 text-sm">
              <Switch data-verify="switch-disabled" disabled aria-label={labels.notifications} /> {labels.disabledOption}
            </label>
            <label className="flex items-center gap-2 text-sm">
              <Switch defaultChecked disabled aria-label={labels.notifications} /> {labels.disabledOption}
            </label>
          </div>
          <div className="flex flex-wrap gap-3">
            <Toggle data-verify="toggle-unpressed" aria-label={labels.bold}>{labels.bold}</Toggle>
            <Toggle data-verify="toggle-pressed" defaultPressed aria-label={labels.bold}>{labels.bold}</Toggle>
            <Toggle data-verify="toggle-disabled" disabled aria-label={labels.bold}>{labels.bold}</Toggle>
          </div>
          <div data-verify="label-demo" className="flex flex-col gap-1.5">
            <Label htmlFor="gallery-label-input" className="text-sm font-medium">{labels.name}</Label>
            <Input id="gallery-label-input" placeholder={labels.namePlaceholder} />
          </div>
          <div data-verify="password-input-demo">
            <Field label={labels.password}>
              <PasswordInput name="gallery-password" defaultValue="secret" toggleLabel={labels.password} aria-label={labels.password} />
            </Field>
          </div>
          <div data-verify="password-input-error">
            <Field label={labels.password} hint={labels.invalidName}>
              <PasswordInput name="gallery-password" defaultValue="secret" error toggleLabel={labels.password} aria-label={labels.password} />
            </Field>
          </div>
          <Field label={labels.password}>
            <PasswordInput name="gallery-password" defaultValue="secret" disabled toggleLabel={labels.password} aria-label={labels.password} />
          </Field>
          <div data-verify="number-input-demo">
            <Field label={labels.amount}>
              <NumberInput name="gallery-amount" defaultValue={42} incrementLabel={labels.increase} decrementLabel={labels.decrease} aria-label={labels.amount} />
            </Field>
          </div>
          <div data-verify="number-input-error">
            <Field label={labels.amount} hint={labels.invalidName}>
              <NumberInput name="gallery-amount" defaultValue={42} error incrementLabel={labels.increase} decrementLabel={labels.decrease} aria-label={labels.amount} />
            </Field>
          </div>
          <Field label={labels.amount}>
            <NumberInput name="gallery-amount" defaultValue={42} disabled incrementLabel={labels.increase} decrementLabel={labels.decrease} aria-label={labels.amount} />
          </Field>
          <div data-verify="file-input-demo">
            <Field label={labels.chooseFile}>
              <FileInput name="gallery-file" trigger={labels.chooseFile} removeLabel={(fileName) => `${labels.removeFile}: ${fileName}`} aria-label={labels.chooseFile} />
            </Field>
          </div>
          <div data-verify="file-input-disabled">
            <Field label={labels.chooseFile}>
              <FileInput name="gallery-file" trigger={labels.chooseFile} removeLabel={(fileName) => `${labels.removeFile}: ${fileName}`} disabled aria-label={labels.chooseFile} />
            </Field>
          </div>
          <div data-verify="combobox-demo">
            <Field label={labels.assignee}>
              <Combobox
                name="gallery-assignee"
                items={[
                  { value: 'ada', label: 'Ada Lovelace' },
                  { value: 'grace', label: 'Grace Hopper' },
                  { value: 'off', label: labels.disabledOption, disabled: true },
                ]}
                defaultValue="ada"
                placeholder={labels.search}
                triggerLabel={labels.assignee}
                aria-label={labels.assignee}
              />
            </Field>
          </div>
          <div data-verify="combobox-error">
            <Field label={labels.assignee} hint={labels.invalidName}>
              <Combobox
                name="gallery-assignee"
                items={[{ value: 'ada', label: 'Ada Lovelace' }]}
                defaultValue="ada"
                error
                triggerLabel={labels.assignee}
                aria-label={labels.assignee}
              />
            </Field>
          </div>
          <Field label={labels.assignee}>
            <Combobox
              name="gallery-assignee"
              items={[{ value: 'ada', label: 'Ada Lovelace' }]}
              defaultValue="ada"
              disabled
              triggerLabel={labels.assignee}
              aria-label={labels.assignee}
            />
          </Field>
          <div data-verify="autocomplete-demo">
            <Field label={labels.city}>
              <Autocomplete
                name="gallery-city"
                items={['Bogotá', 'Madrid', 'Austin']}
                placeholder={labels.search}
                clearLabel={labels.clearSearch}
                aria-label={labels.city}
              />
            </Field>
          </div>
          <div data-verify="autocomplete-error">
            <Field label={labels.city} hint={labels.invalidName}>
              <Autocomplete
                name="gallery-city"
                items={['Bogotá', 'Madrid']}
                error
                aria-label={labels.city}
              />
            </Field>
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
              data-verify={`open-dialog-${size}`}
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
        {/*
          SDK-108 spike (evaluation only, not production adoption): current
          wrapper with long content scrolls inside its panel; the SDK
          DialogViewport variant lets the whole dialog scroll in the top
          layer instead. Both use the same SDK Dialog root, so focus trap,
          Esc and outside-press dismissal should behave identically.
        */}
        <div className="flex flex-wrap gap-3">
          <Button
            type="button"
            variant="outline"
            data-verify="open-dialog-long"
            onClick={() => setDialogLongOpen(true)}
          >
            {labels.openDialogLong}
          </Button>
        </div>
        <Dialog
          open={dialogLongOpen}
          onClose={() => setDialogLongOpen(false)}
          size="md"
          title={labels.dialog}
          closeLabel={labels.close}
        >
          <div className="flex flex-col gap-4" data-verify="dialog-long-body">
            {Array.from({ length: 14 }, (_, i) => (
              <p key={i} className="text-sm">{labels.dialogLongBody} {i + 1}</p>
            ))}
          </div>
          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" data-verify="close-dialog-long" onClick={() => setDialogLongOpen(false)}>{labels.close}</Button>
            <Button type="button" data-verify="apply-dialog-long" onClick={() => setDialogLongOpen(false)}>{labels.apply}</Button>
          </div>
        </Dialog>
        <div className="flex flex-wrap gap-3">
          <Button
            type="button"
            variant="outline"
            data-verify="open-dialog-viewport"
            onClick={() => setDialogViewportOpen(true)}
          >
            {labels.openDialogViewport}
          </Button>
        </div>
        <SdkDialog
          open={dialogViewportOpen}
          onOpenChange={(next) => { if (!next) setDialogViewportOpen(false) }}
        >
          <SdkDialogBackdrop className="fixed inset-0 z-40" />
          <DialogViewport data-verify="dialog-viewport" className="fixed inset-0 z-50 overflow-y-auto">
            <SdkDialogContent
              data-verify="dialog-viewport-content"
              initialFocus="content"
              className="relative mx-auto my-8 w-(--width-dialog-inset) max-w-lg rounded-lg border border-border bg-surface-raised text-foreground shadow-pop max-sm:my-0 max-sm:w-full max-sm:rounded-b-none max-sm:rounded-t-lg"
            >
              <span aria-hidden="true" className="mx-auto mt-2 hidden h-1 w-9 rounded-full bg-muted-foreground/40 max-sm:block" />
              <div className="flex flex-col gap-4 p-6">
                <div className="flex items-start justify-between gap-2">
                  <SdkDialogTitle className="text-base font-semibold">{labels.dialogViewport}</SdkDialogTitle>
                  <SdkDialogClose
                    type="button"
                    aria-label={labels.close}
                    data-verify="close-dialog-viewport"
                    className={buttonVariants({ variant: 'ghost', size: 'icon' })}
                  >
                    <X size={16} aria-hidden="true" />
                  </SdkDialogClose>
                </div>
                <div className="flex flex-col gap-4" data-verify="dialog-viewport-body">
                  {Array.from({ length: 14 }, (_, i) => (
                    <p key={i} className="text-sm">{labels.dialogLongBody} {i + 1}</p>
                  ))}
                </div>
                <div className="flex justify-end gap-2">
                  <SdkDialogClose type="button" data-verify="cancel-dialog-viewport" className={buttonVariants({ variant: 'outline' })}>{labels.close}</SdkDialogClose>
                  <SdkDialogClose type="button" data-verify="apply-dialog-viewport" className={buttonVariants()}>{labels.apply}</SdkDialogClose>
                </div>
              </div>
            </SdkDialogContent>
          </DialogViewport>
        </SdkDialog>
      </Section>

      <Section title={labels.alertDialog}>
        <div className="flex flex-wrap items-center gap-3">
          <Button
            type="button"
            variant="outline"
            data-verify="open-alert-dialog"
            onClick={() => { setAlertVariant('default'); setAlertOpen(true) }}
          >
            {labels.openAlertDialog}
          </Button>
          <Button
            type="button"
            variant="outline"
            data-verify="open-alert-dialog-destructive"
            onClick={() => { setAlertVariant('destructive'); setAlertOpen(true) }}
          >
            {labels.openAlertDialog} ({labels.destructiveBadge})
          </Button>
          {alertConfirmed ? <span data-verify="alert-dialog-confirmed" role="status" className="text-sm">{labels.confirmed}</span> : null}
        </div>
        <AlertDialog
          open={alertOpen}
          title={labels.alertDialog}
          description={labels.alertDialogBody}
          confirmLabel={labels.confirm}
          cancelLabel={labels.cancel}
          confirmVariant={alertVariant}
          onConfirm={() => { setAlertConfirmed(true) }}
          onOpenChange={setAlertOpen}
        />
      </Section>

      <Section title={labels.filters}>
        <div data-verify="filter-panel">
        <FilterPanel count={2} labels={{ filters: labels.filters }}>
          <div className="flex flex-col gap-3 p-4">
            <Field label={labels.status}>
              <Select defaultValue="active" items={[{ value: 'active', label: labels.active }]} />
            </Field>
            <label className="flex items-center gap-2 text-sm">
              <Checkbox defaultChecked /> {labels.accept}
            </label>
            <Button type="button">{labels.apply}</Button>
          </div>
        </FilterPanel>
        </div>
      </Section>

      <Section title={labels.disclosures}>
        <div data-verify="collapsible-demo" className="max-w-md">
          <Collapsible trigger={labels.disclosures}>
            <p className="px-3 pb-3 text-sm">{labels.collapsibleBody}</p>
          </Collapsible>
          <Collapsible defaultOpen trigger={labels.disclosures}>
            <p className="px-3 pb-3 text-sm">{labels.collapsibleBody}</p>
          </Collapsible>
          <Collapsible disabled trigger={labels.disabledTrigger}>
            <p className="px-3 pb-3 text-sm">{labels.collapsibleBody}</p>
          </Collapsible>
        </div>
        <div data-verify="separator-vertical" className="flex items-center gap-3 py-3">
          <span>Privacy</span>
          <Separator orientation="vertical" aria-label="Gallery separator" />
          <span>Terms</span>
        </div>
        <div data-verify="separator-horizontal">
          <Separator aria-label="Gallery separator" />
        </div>
        <div data-verify="scroll-area-demo">
          <ScrollArea className="mt-3 h-32 w-56 border border-border">
            <ul className="flex flex-col gap-1 p-2 text-sm">
              {Array.from({ length: 20 }, (_, index) => (
                <li key={index}>Row {index + 1}</li>
              ))}
            </ul>
          </ScrollArea>
        </div>
      </Section>

      <Section title={labels.tabs}>
        <div data-verify="tabs-demo" className="max-w-md">
          <Tabs defaultValue="overview">
            <TabsList aria-label={labels.tabs}>
              <TabsTrigger value="overview">{labels.tabOverview}</TabsTrigger>
              <TabsTrigger value="reports" disabled>{labels.tabReports}</TabsTrigger>
            </TabsList>
            <TabsContent value="overview" className="py-3 text-sm">{labels.tabOverviewBody}</TabsContent>
            <TabsContent value="reports" className="py-3 text-sm">{labels.tabReportsBody}</TabsContent>
          </Tabs>
        </div>
      </Section>

      <Section title={labels.drawer}>
        <div data-verify="drawer-demo" className="flex flex-wrap items-center gap-3">
          <Drawer trigger={labels.openDrawer} title={labels.drawer} description={labels.drawerBody} closeLabel={labels.close}>
            <p className="text-sm">{labels.drawerBody}</p>
          </Drawer>
          <Button type="button" variant="outline" data-verify="open-drawer-left" onClick={() => setDrawerLeftOpen(true)}>
            {labels.openDrawerLeft}
          </Button>
          <Drawer side="start" open={drawerLeftOpen} onOpenChange={setDrawerLeftOpen} title={labels.openDrawerLeft} closeLabel={labels.close}>
            <p className="text-sm">{labels.drawerBody}</p>
          </Drawer>
        </div>
      </Section>

      <Section title={labels.moreComponents}>
        <div data-verify="accordion-demo" className="max-w-md">
          <Accordion defaultValue={['one']}>
            <AccordionItem value="one">
              <AccordionTrigger>{labels.accordion} 1</AccordionTrigger>
              <AccordionContent><p className="text-sm">{labels.collapsibleBody}</p></AccordionContent>
            </AccordionItem>
            <AccordionItem value="two">
              <AccordionTrigger>{labels.accordion} 2</AccordionTrigger>
              <AccordionContent><p className="text-sm">{labels.collapsibleBody}</p></AccordionContent>
            </AccordionItem>
          </Accordion>
        </div>
        <div data-verify="avatar-demo" className="flex flex-wrap items-end gap-3" aria-label={labels.avatar}>
          <Avatar size="sm"><AvatarFallback>AL</AvatarFallback></Avatar>
          <Avatar><AvatarFallback>AL</AvatarFallback></Avatar>
          <Avatar size="lg">
            <AvatarImage src="data:image/svg+xml,%3Csvg xmlns=%22http://www.w3.org/2000/svg%22%3E%3Ccircle cx=%2212%22 cy=%2212%22 r=%2212%22 fill=%22%23888888%22/%3E%3C/svg%3E" alt={labels.avatar} />
            <AvatarFallback>AL</AvatarFallback>
          </Avatar>
        </div>
        <div data-verify="menu-demo" className="flex flex-wrap items-center gap-3">
          <Menu
            trigger={labels.actions}
            triggerLabel={labels.menu}
            items={[
              { value: 'edit', label: labels.edit },
              { type: 'separator' },
              { type: 'checkbox', value: 'bold', label: labels.bold, defaultChecked: true },
              {
                type: 'radio-group',
                name: 'gallery-menu-plan',
                label: labels.plan,
                defaultValue: 'basic',
                items: [
                  { value: 'basic', label: labels.basic },
                  { value: 'pro', label: labels.pro },
                ],
              },
              { type: 'separator' },
              { value: 'delete', label: labels.deleteItem, destructive: true },
              { value: 'off', label: labels.disabledOption, disabled: true },
            ]}
          />
        </div>
        <div data-verify="tooltip-demo" className="flex flex-wrap items-center gap-3">
          <Tooltip label={labels.tooltipHint}>
            <Button type="button" variant="outline">{labels.bold}</Button>
          </Tooltip>
        </div>
        <div data-verify="hover-card-demo" className="text-sm">
          <HoverCard
            href="/dev-gallery"
            content={(
              <span className="flex items-center gap-2">
                <Avatar size="sm"><AvatarFallback>AL</AvatarFallback></Avatar>
                <span>{labels.hoverCardBody}</span>
              </span>
            )}
          >
            {labels.hoverCardLink}
          </HoverCard>
        </div>
        <div data-verify="timeline-demo" className="max-w-md">
          <Timeline aria-label={labels.timeline}>
            <TimelineItem>
              <TimelineMarker />
              <TimelineConnector />
              <TimelineTitle>{labels.eventCreated}</TimelineTitle>
              <TimelineTime dateTime="2026-10-16T09:30">09:30</TimelineTime>
              <TimelineDescription>{labels.collapsibleBody}</TimelineDescription>
            </TimelineItem>
            <TimelineItem>
              <TimelineMarker />
              <TimelineConnector />
              <TimelineTitle>{labels.eventUpdated}</TimelineTitle>
              <TimelineTime dateTime="2026-10-16T10:30">10:30</TimelineTime>
              <TimelineDescription>{labels.collapsibleBody}</TimelineDescription>
            </TimelineItem>
          </Timeline>
        </div>
        <div data-verify="segmented-demo" className="flex flex-wrap items-center gap-3">
          <SegmentedControl aria-label={labels.segmented} defaultValue="list">
            <SegmentedControlItem value="list">{labels.listView}</SegmentedControlItem>
            <SegmentedControlItem value="grid">{labels.gridView}</SegmentedControlItem>
            <SegmentedControlItem value="off" disabled>{labels.disabledOption}</SegmentedControlItem>
          </SegmentedControl>
        </div>
        <div data-verify="progress-demo" className="flex max-w-md flex-col gap-3">
          <Progress value={60} aria-label={labels.progress} />
          <Progress value={null} aria-label={labels.progress} />
        </div>
        <div data-verify="toast-demo">
          <Button
            type="button"
            variant="outline"
            onClick={() => toaster({ title: labels.toastSaved, action: { label: labels.undo, onAction: () => undefined }, cancel: { label: labels.close } })}
          >
            {labels.showToast}
          </Button>
        </div>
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
