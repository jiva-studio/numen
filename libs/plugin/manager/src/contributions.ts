/** The sections of the Contributes tab of a plugin page, read from what the plugin declares. */
import type {
  PluginContribution,
  PluginContributionItem,
  PluginContributionKind,
  PluginInfo,
} from './pluginInfo'
import { describePermission, describeSlot } from './words'

/** A section of the Contributes tab: a section of the manifest, or the settings the plugin declares. */
export type ContributionSectionKind = PluginContributionKind | 'settings'

/**
 * One row of a section: its text, a line under it, an id or a target written as code at its right,
 * and the shortcut of a command, such as `mod+shift+a`. An empty field is not drawn.
 */
export interface ContributionRow {
  readonly text: string
  readonly note: string
  readonly code: string
  readonly keys: string
}

/** A section with its rows, in the order they are declared. */
export interface ContributionSection {
  readonly kind: ContributionSectionKind
  readonly rows: readonly ContributionRow[]
}

const listSlotRows = (items: readonly PluginContributionItem[]): ContributionRow[] => {
  const bySlot = new Map<string, string[]>()
  for (const item of items) bySlot.set(item.text, [...(bySlot.get(item.text) ?? []), item.detail])
  return [...bySlot.entries()].map(([slot, titles]) => ({
    text: describeSlot(slot),
    note: titles.filter((one) => one !== '').join(', '),
    code: '',
    keys: '',
  }))
}

const listItemRows = (section: PluginContribution): ContributionRow[] => {
  if (section.kind === 'slots') return listSlotRows(section.items)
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

const listManifestSections = (info: PluginInfo): ContributionSection[] =>
  (info.contributions ?? []).map((section) => ({
    kind: section.kind,
    rows: listItemRows(section),
  }))

const listSettingRows = (info: PluginInfo): ContributionRow[] =>
  info.settings.map((one) => ({
    text: one.title || one.key,
    note: one.description,
    code: '',
    keys: '',
  }))

/**
 * The sections the Contributes tab shows of a plugin, in the order of the Contributions tab of the
 * site: what the plugin may reach, then its settings, then the rest of its manifest in the order the
 * core gives. A section without rows is left out.
 */
export const listContributionSections = (
  info: PluginInfo | undefined,
): readonly ContributionSection[] => {
  if (!info) return []
  const manifest = listManifestSections(info)
  const isFirst = (one: ContributionSection) => one.kind === 'permissions'
  const sections: readonly ContributionSection[] = [
    ...manifest.filter(isFirst),
    { kind: 'settings', rows: listSettingRows(info) },
    ...manifest.filter((one) => !isFirst(one)),
  ]
  return sections.filter((one) => one.rows.length > 0)
}
