import { IntlMessageFormat } from 'intl-messageformat'
import { ref } from 'vue'

type Texts<Key extends string> = Readonly<Record<Key, string>>

const language = ref('en')

export function setLanguage(next: string): void {
  language.value = next
}

export function createTranslator<Key extends string>(files: {
  readonly en: Texts<Key>
  readonly [language: string]: Texts<Key>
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
