/** One language a person can choose; the title is a key of the texts of the core. */
interface LanguageOption {
  readonly value: string
  readonly title: string
}

/** The language the settings name, and the ones their declaration offers. */
export interface LanguageSetting {
  readonly chosen: string
  readonly options: readonly LanguageOption[]
}
