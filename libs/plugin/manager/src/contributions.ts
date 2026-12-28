/** The sections of the Contributes tab of a plugin page, read from what the plugin declares. */
import { getLanguage } from '@numen/ui'
import type {
  PluginContribution,
  PluginContributionItem,
  PluginContributionKind,
  PluginInfo,
} from './pluginInfo'
import type { PluginReport } from './report'
import { describePermission } from './describePermission'
import { t } from './t'

/**
 * A section of the Contributes tab: a section of the manifest, the settings the plugin declares, or
 * the downloads and release artifacts the registry lists.
 */
type ContributionSectionKind =
  PluginContributionKind | 'settings' | 'downloads' | 'artifacts'

/**
 * One row of a section: its text, a line under it, an id or a target written as code at its right,
 * the shortcut of a command, such as `mod+shift+a`, and the address the text links to. An empty field
 * is not drawn.
 */
export interface ContributionRow {
  readonly text: string
  readonly note: string
  readonly code: string
  readonly keys: string
  readonly href?: string
}

/** A section with its rows, in the order they are declared. */
export interface ContributionSection {
  readonly kind: ContributionSectionKind
  readonly rows: readonly ContributionRow[]
}

// The places of a window its slots put their entries in, as the Contributions tab of the site names them.
const SLOT_PLACES = [
  'titleBar',
  'statusBar',
  'titleBar.commands',
  'titleBar.status',
  'statusBar.left',
  'statusBar.right',
  'tabStrip.context',
  'palette.searchResult',
  'palette.note',
] as const

const describeSlot = (slot: string): string => {
  const place = SLOT_PLACES.find((one) => one === slot)
  return place === undefined ? slot : t(`slot.${place}`)
}

const listSlotRows = (
  items: readonly PluginContributionItem[],
  slotPlaces: Readonly<Record<string, string>>,
): ContributionRow[] => {
  const places = new Map(Object.entries(slotPlaces))
  const bySlot = new Map<string, string[]>()
  for (const item of items) bySlot.set(item.text, [...(bySlot.get(item.text) ?? []), item.detail])
  return [...bySlot.entries()].map(([slot, titles]) => ({
    text: places.get(slot) || describeSlot(slot),
    note: titles.filter((one) => one !== '').join(', '),
    code: '',
    keys: '',
  }))
}

const listItemRows = (
  section: PluginContribution,
  slotPlaces: Readonly<Record<string, string>>,
): ContributionRow[] => {
  if (section.kind === 'slots') return listSlotRows(section.items, slotPlaces)
  return section.items.map((item) =>
    section.kind === 'permissions'
      ? { text: describePermission(item.text), note: '', code: item.text, keys: '' }
      : {
          text: item.text,
          note: '',
          code: item.detail === item.text ? '' : item.detail,
          keys: item.keys,
        },
  )
}

const listManifestSections = (
  info: PluginInfo,
  slotPlaces: Readonly<Record<string, string>>,
): ContributionSection[] =>
  (info.contributions ?? []).map((section) => ({
    kind: section.kind,
    rows: listItemRows(section, slotPlaces),
  }))

const listSettingRows = (info: PluginInfo): ContributionRow[] =>
  info.settings.map((one) => ({
    text: one.title || one.key,
    note: one.description,
    code: '',
    keys: '',
  }))

const PLATFORM_NAMES = new Map([
  ['macos', 'macOS'],
  ['darwin', 'macOS'],
  ['windows', 'Windows'],
  ['linux', 'Linux'],
])

const getPlatformName = (platform: string): string => {
  const [system = platform, arch] = platform.split('/')
  const name =
    system === 'any' ? t('downloads.anyPlatform') : (PLATFORM_NAMES.get(system) ?? system)
  return arch ? `${name} ${arch}` : name
}

const SIZE_UNITS = ['bytes', 'kilobytes', 'megabytes', 'gigabytes'] as const

const formatSize = (bytes: number): string => {
  let value = bytes
  let unit = 0
  while (value >= 1000 && unit < SIZE_UNITS.length - 1) {
    value /= 1000
    unit += 1
  }
  const digits = unit > 0 && value < 9.95 ? 1 : 0
  const size = new Intl.NumberFormat(getLanguage(), {
    minimumFractionDigits: digits,
    useGrouping: false,
  }).format(Number(value.toFixed(digits)))
  return t(`downloads.size.${SIZE_UNITS[unit] ?? 'bytes'}`, { size })
}

const listDownloadRows = (report: PluginReport): ContributionRow[] =>
  report.downloads.map((one) => ({
    text: `${one.id} ${one.version}`,
    note: one.platforms
      .map((file) =>
        [
          getPlatformName(file.platform),
          file.size === null ? t('downloads.sizeUnknown') : formatSize(file.size),
        ].join(' '),
      )
      .join(', '),
    code: '',
    keys: '',
  }))

const listArtifactRows = (report: PluginReport): ContributionRow[] =>
  report.artifacts.map((one) => ({
    text: one.name,
    note: formatSize(one.size),
    code: one.sha256,
    keys: '',
    href: one.url,
  }))

/**
 * The sections the Contributes tab shows of a plugin, in the order of the Contributions tab of the
 * site: what the plugin may reach, then its settings, then the rest of its manifest in the order the
 * core gives, then the downloads and the release artifacts of the registry report. A slot is named by its place in `slotPlaces`, else in the words of the window, else by
 * its id. A section without rows is left out.
 */
export const listContributionSections = (
  info: PluginInfo | undefined,
  slotPlaces: Readonly<Record<string, string>> = {},
  report: PluginReport | null = null,
): readonly ContributionSection[] => {
  const fromReport: readonly ContributionSection[] = report
    ? [
        { kind: 'downloads', rows: listDownloadRows(report) },
        { kind: 'artifacts', rows: listArtifactRows(report) },
      ]
    : []
  if (!info) return fromReport.filter((one) => one.rows.length > 0)
  const manifest = listManifestSections(info, slotPlaces)
  const isFirst = (one: ContributionSection) => one.kind === 'permissions'
  const sections: readonly ContributionSection[] = [
    ...manifest.filter(isFirst),
    { kind: 'settings', rows: listSettingRows(info) },
    ...manifest.filter((one) => !isFirst(one)),
    ...fromReport,
  ]
  return sections.filter((one) => one.rows.length > 0)
}
