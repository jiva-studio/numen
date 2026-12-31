import { IntlMessageFormat } from 'intl-messageformat'
import { ref } from 'vue'
import { doc, hasDocument, nav } from '../api/dom'

type Texts<Key extends string> = Readonly<Record<Key, string>>

const language = ref('en')

// Stryker disable next-line StringLiteral,BooleanLiteral,ObjectLiteral: Vite requires literal glob arguments
const FILES = import.meta.glob('../../../locales/*.json', { eager: true, import: 'default' })

const hasTexts = (name: unknown): name is string => `../../../locales/${String(name)}.json` in FILES

export function setLanguage(next: string): void {
  language.value = next
  if (hasDocument()) doc.documentElement.lang = next
}

/** Shows the chosen language, else the language of the system, else English: the first that has texts. */
export function applyLanguageChoice(choice: unknown): void {
  setLanguage([choice, nav.language.split('-')[0]].find(hasTexts) ?? 'en')
}

export function getLanguage(): string {
  return language.value
}

/** The locale of a date: English puts the day before the month. */
export function getDateLocale(): string {
  return language.value === 'en' ? 'en-GB' : language.value
}

/** `files` are named by language, or by path as `import.meta.glob` names the files of a locales folder. */
export function createTranslator<Key extends string>(files: {
  readonly en: Texts<Key>
  readonly [language: string]: NoInfer<Texts<Key>>
}) {
  const languages = new Map(
    Object.entries(files).map(([name, texts]) => [name.replaceAll(/^.*\/|\.json$/g, ''), texts]),
  )
  const messages = new Map<string, IntlMessageFormat>()
  return (key: Key, params?: Record<string, string | number>): string => {
    const texts = languages.get(language.value)
    const locale = texts ? language.value : 'en'
    const id = `${locale}/${key}`
    const message = messages.get(id) ?? new IntlMessageFormat((texts ?? files.en)[key], locale)
    messages.set(id, message)
    return String(message.format(params))
  }
}
