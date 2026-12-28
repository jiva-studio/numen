/**
 * The texts of the plugins and of their manifests in the language of the window, from the locale files the core sends.
 */
import { computed, shallowRef } from 'vue'

type Texts = Readonly<Record<string, string>>

type CreateTranslator = (files: {
  readonly en: Texts
  readonly [language: string]: Texts
}) => (key: string, params: Texts) => string

interface WindowLanguage {
  readonly getLanguage: () => string
  readonly createTranslator: CreateTranslator
}

/** The files as text: a read that answers the same files changes no text, so no command is registered again. */
const files = shallowRef('[]')

const readLanguage = shallowRef<() => string>(() => 'en')

const makeTranslator = shallowRef<CreateTranslator>(() => (key) => key)

const plugins = computed(() => JSON.parse(files.value) as readonly (readonly [string, Texts])[])

const texts = computed(
  () =>
    new Map(
      plugins.value.map(([id, locales]) => [
        id,
        JSON.parse(locales[readLanguage.value()] ?? '{}') as Texts,
      ]),
    ),
)

const translators = computed(
  () =>
    new Map(
      plugins.value.map(([id, locales]) => {
        const en = JSON.parse(locales['en'] ?? '{}') as Texts
        const languages = Object.fromEntries(
          Object.entries(locales).map(([name, file]) => [
            name,
            { ...en, ...(JSON.parse(file) as Texts) },
          ]),
        )
        return [id, { en, translate: makeTranslator.value({ ...languages, en }) }]
      }),
    ),
)

export function setPluginLocales(
  plugins: readonly { readonly id: string; readonly locales: Texts }[],
  { getLanguage, createTranslator }: WindowLanguage,
): void {
  readLanguage.value = getLanguage
  makeTranslator.value = createTranslator
  files.value = JSON.stringify(plugins.map(({ id, locales }) => [id, locales]))
}

/** The text of the key in the current language, or the English one of the manifest. */
export const getManifestText = (pluginId: string, key: string, english: string): string =>
  texts.value.get(pluginId)?.[key] ?? english

/**
 * The sentence of a key in the current language: of the plugin's en.json, else of the core's, whose texts are set under
 * the empty id. A text that is not a key is returned as it is.
 */
export function getPluginText(
  pluginId: string,
  text: string,
  params: Readonly<Record<string, string>>,
): string {
  const owner = [pluginId, '']
    .map((id) => translators.value.get(id))
    .find((one) => one && Object.hasOwn(one.en, text))
  return owner ? owner.translate(text, params) : text
}
