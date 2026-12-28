import { IntlMessageFormat } from 'intl-messageformat'
import { ref } from 'vue'
import { nav } from '../api/dom'

type Texts<Key extends string> = Readonly<Record<Key, string>>

const language = ref('en')

export function setLanguage(next: string): void {
  language.value = next
}

/** Shows the chosen language, `en` or `ru`, and the language of the system for any other choice. */
export function applyLanguageChoice(choice: unknown): void {
  const chosen = choice === 'en' || choice === 'ru' ? choice : nav.language
  setLanguage(chosen.split('-')[0] === 'ru' ? 'ru' : 'en')
}

export function getLanguage(): string {
  return language.value
}

/** The locale of a date: English puts the day before the month. */
export function getDateLocale(): string {
  return language.value === 'en' ? 'en-GB' : language.value
}

export function createTranslator<Key extends string>(files: {
  readonly en: Texts<Key>
  readonly [language: string]: NoInfer<Texts<Key>>
}) {
  const messages = new Map<string, IntlMessageFormat>()
  return (key: Key, params?: Record<string, string | number>): string => {
    const texts = files[language.value]
    const locale = texts ? language.value : 'en'
    const id = `${locale}/${key}`
    const message = messages.get(id) ?? new IntlMessageFormat((texts ?? files.en)[key], locale)
    messages.set(id, message)
    return String(message.format(params))
  }
}
