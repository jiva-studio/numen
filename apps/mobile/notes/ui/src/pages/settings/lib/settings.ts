/** What the settings screen of the phone shows: the problems, the sections and the settings the plugins declare. */

/** A value a plugin setting holds. */
export type SettingValue = string | number | boolean | null | readonly unknown[] | object

/** One choice of a setting that holds one of its options. */
export interface SettingOption {
  readonly value: string
  readonly title?: string
}

/** One setting as the manifest of its plugin declares it, with the value it holds now. */
export interface DeclaredSetting {
  readonly key: string
  readonly type: string
  readonly title: string
  readonly description?: string
  readonly default?: SettingValue
  readonly options?: readonly SettingOption[] | null
  readonly min?: number | null
  readonly max?: number | null
  readonly step?: number | null
  readonly value?: SettingValue
}

/** A plugin as the settings read it: its id, its manifest name and its declared settings with their values. */
export interface DeclaringPlugin {
  readonly id: string
  readonly name: string
  readonly settings: readonly DeclaredSetting[]
}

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
}

/** A card of a section: the listed settings under an optional title. */
export interface SectionGroup {
  readonly title?: string
  readonly settings: readonly ListedSetting[]
}

/** The blocks the app draws itself, by name. */
export type SectionBlock = 'account' | 'subscription' | 'tabTransition' | 'sync' | 'search' | 'dictationLanguage'

/** One section of the settings: its own blocks, then the listed settings; a setting not listed is not shown. */
export interface Section {
  readonly id: string
  readonly title: string
  readonly detail: string
  readonly blocks?: readonly SectionBlock[]
  readonly groups?: readonly SectionGroup[]
}

/** What does not work: its title, the section it is shown in, and a quieter line on that section's page. */
export interface SettingsProblem {
  readonly id: string
  readonly title: string
  readonly tone: 'alarm' | 'caution'
  readonly section: string
  readonly detail: string
  /** The page under the section a tap on the problem opens, where its fix starts. */
  readonly page?: string
}

/** A plan Numen Account sells, for one period: its id, its storage, and its price for the period. */
export interface SubscriptionPlan {
  readonly id: string
  readonly size: string
  readonly quotaBytes: number
  readonly isYearly: boolean
  readonly price: string
  readonly priceCents: number
}

/**
 * The subscription of the identity in Numen Account: its plan, the date it renews or ends, the space used, and its
 * state. A cancelled one stays active until its date; one whose payment failed keeps syncing until the date; an
 * expired one leaves the vaults in the cloud read only.
 */
export interface Subscription {
  readonly planId: string
  readonly date: string
  readonly storage: string
  readonly state: 'active' | 'cancelled' | 'paymentFailed' | 'expired'
  readonly canResume: boolean
  readonly canChangePlan: boolean
}
