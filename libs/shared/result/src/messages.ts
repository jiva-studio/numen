/** The texts of the messages in the language of the application. */
import en from '../locales/en.json'

export type MessageKey = keyof typeof en

type Texts = Readonly<Record<MessageKey, string>>

const TEXTS = import.meta.glob<Texts>('../locales/*.json', {
  eager: true,
  import: 'default',
})

let readLanguage = (): string => 'en'

/** Every message is given in the language `getLanguage` returns at that time, and in English when there are none in it. */
export function setMessageLanguage({ getLanguage }: { readonly getLanguage: () => string }): void {
  readLanguage = getLanguage
}

/** The text of the message in the language of the application. */
export const getMessage = (key: MessageKey): string =>
  (TEXTS[`../locales/${readLanguage()}.json`] ?? en)[key]
