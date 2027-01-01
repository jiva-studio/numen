/** The settings a plugin declares in its manifest, with the values they hold now. */

/** A value a plugin setting holds. */
export type SettingValue = string | number | boolean | null | readonly unknown[] | object

/** One choice of a setting that holds one of its options. */
interface SettingOption {
  readonly value: string
  readonly title?: string
}

/** One setting as the manifest of its plugin declares it, with the value it holds now. The options of `optionsFrom` may be empty. */
export interface DeclaredSetting {
  readonly key: string
  readonly type: string
  readonly title: string
  readonly description?: string
  readonly default?: SettingValue
  readonly options?: readonly SettingOption[] | null
  readonly optionsFrom?: string
  readonly min?: number | null
  readonly max?: number | null
  readonly step?: number | null
  readonly value?: SettingValue
}

/** A plugin as the settings read it: its id, its manifest name and its declared settings with their values. */
export interface DeclaringPlugin {
  readonly id: string
  readonly name: string
  readonly capabilities?: readonly string[]
  readonly settings: readonly DeclaredSetting[]
}
