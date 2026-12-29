/**
 * The texts of the plugins and of their manifests in the language of the window, from the locale files the core sends.
 */
import { computed, shallowRef } from 'vue'

type Texts = Readonly<Record<string, string>>

type CreateTranslator = (files: {
  readonly en: Texts
  readonly [language: string]: Texts
}) => (key: string, params: Texts) => string

/** The files and capabilities as text: a read that answers the same ones changes no text, so no command is registered again. */
const files = shallowRef('[]')

const makeTranslator = shallowRef<CreateTranslator>(() => (key) => key)

const plugins = computed(
  () => JSON.parse(files.value) as readonly (readonly [string, Texts, readonly string[]])[],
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
  plugins: readonly {
    readonly id: string
    readonly locales: Texts
    readonly capabilities?: readonly string[]
  }[],
  createTranslator: CreateTranslator,
): void {
  makeTranslator.value = createTranslator
  files.value = JSON.stringify(
    plugins.map(({ id, locales, capabilities = [] }) => [id, locales, capabilities]),
  )
}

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

/**
 * The sentence of a key in the current language, of the plugin that declares the capability; undefined for a text that is
 * a key of no such plugin.
 */
export function getProviderText(
  capability: string,
  text: string,
  params: Readonly<Record<string, string>>,
): string | undefined {
  return plugins.value
    .filter(([, , capabilities]) => capabilities.includes(capability))
    .map(([id]) => translators.value.get(id))
    .find((one) => one && Object.hasOwn(one.en, text))
    ?.translate(text, params)
}
