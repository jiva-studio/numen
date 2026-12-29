/** What the settings screen of the phone shows: the sections with the settings they list. */
import type { SettingValue } from '@/entities/plugin-settings'
import type { TextKey } from '@/shared/lib/t'

/** How a setting is changed: a switch in its row, a sheet of options, or a page of options with a field that finds one. */
export type SettingEditor = 'switch' | 'options' | 'page'

/** The unit of a number: seconds, characters or tokens. */
export type SettingUnit = 's' | 'characters' | 'tokens'

/** One option a section offers: a value, alone or with the words the phone shows for it. */
export type ListedOption =
  | string
  | number
  | {
      readonly value: string | number | boolean
      readonly title: TextKey
      readonly detail?: TextKey
    }

/**
 * A setting a section shows, named `<plugin id>/<key>`. What it does not give comes from the manifest: the title,
 * the default, the options, and the editor its type implies. A `preview` names the preview the sheet draws above the
 * options, among those the screen is given. The words of an option have the key `<optionTexts>.<value>`; an option
 * without them keeps the title it declares.
 */
export interface ListedSetting {
  readonly setting: string
  readonly title?: TextKey
  readonly detail?: TextKey
  readonly default?: SettingValue
  readonly editor?: SettingEditor
  readonly options?: readonly ListedOption[]
  readonly optionTexts?: 'dictation.providers' | 'dictation.languages'
  readonly unit?: SettingUnit
  readonly preview?: string
}

/** A card of a section: the listed settings under an optional title, over an optional note. */
export interface SectionGroup {
  readonly title?: TextKey
  readonly note?: TextKey
  readonly settings: readonly ListedSetting[]
}

/** The blocks the app draws itself, by name. */
type SectionBlock =
  'account' | 'subscription' | 'theme' | 'language' | 'tabTransition' | 'sync' | 'search'

/** One section of the settings: its own blocks, then the listed settings; a setting not listed is not shown. */
export interface Section {
  readonly id: string
  readonly title: TextKey
  readonly blocks?: readonly SectionBlock[]
  readonly groups?: readonly SectionGroup[]
}
