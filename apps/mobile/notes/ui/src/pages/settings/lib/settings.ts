/** What the settings screen of the phone shows: the problems and the sections with the settings they list. */
import type { SettingValue } from '@/entities/plugin-settings'

/** How a setting is changed: a switch in its row, or a sheet of options. */
export type SettingEditor = 'switch' | 'options'

/** One option a section offers: a value, alone or with the words the phone shows for it. */
export type ListedOption =
  | string
  | number
  | { readonly value: string | number | boolean; readonly title: string; readonly detail?: string }

/**
 * A setting a section shows, named `<plugin id>/<key>`. What it does not give comes from the manifest: the title,
 * the default, the options, and the editor its type implies.
 */
export interface ListedSetting {
  readonly setting: string
  readonly title?: string
  readonly detail?: string
  readonly default?: SettingValue
  readonly editor?: SettingEditor
  readonly options?: readonly ListedOption[]
  readonly unit?: string
  /** The name of the preview drawn above the options of the sheet, among those the screen is given. */
  readonly preview?: string
}

/** A card of a section: the listed settings under an optional title. */
export interface SectionGroup {
  readonly title?: string
  readonly settings: readonly ListedSetting[]
}

/** The blocks the app draws itself, by name. */
type SectionBlock = 'account' | 'subscription' | 'theme' | 'tabTransition' | 'sync' | 'search' | 'dictationLanguage'

/** One section of the settings: its own blocks, then the listed settings; a setting not listed is not shown. */
export interface Section {
  readonly id: string
  readonly title: string
  readonly detail: string
  readonly blocks?: readonly SectionBlock[]
  readonly groups?: readonly SectionGroup[]
}

/**
 * What does not work: its title, the section it is shown in, a quieter line on that section's page, and the page under
 * the section a tap on it opens, where its fix starts.
 */
export interface SettingsProblem {
  readonly id: string
  readonly title: string
  readonly tone: 'alarm' | 'caution'
  readonly section: string
  readonly detail: string
  readonly page?: string
}
