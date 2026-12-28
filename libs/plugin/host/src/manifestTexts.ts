/**
 * The texts of the plugins and of their manifests in the language of the window, from the locale files the core sends.
 */
import { computed, shallowRef } from 'vue'
import { createTranslator, getLanguage } from '@numen/ui'

type Texts = Readonly<Record<string, string>>

/** The files as text: a read that answers the same files changes no text, so no command is registered again. */
const files = shallowRef('[]')

const plugins = computed(() => JSON.parse(files.value) as readonly (readonly [string, Texts])[])

const texts = computed(
  () =>
    new Map(
      plugins.value.map(([id, locales]) => [
        id,
        JSON.parse(locales[getLanguage()] ?? '{}') as Texts,
      ]),
    ),
)

const translators = computed(
  () =>
    new Map(
      plugins.value.map(([id, locales]) => {
        const languages = Object.fromEntries(
          Object.entries(locales).map(([name, file]) => [name, JSON.parse(file) as Texts]),
        )
        const en = languages['en'] ?? {}
        return [id, { en, translate: createTranslator({ ...languages, en }) }]
      }),
    ),
)

export function setPluginLocales(
  plugins: readonly { readonly id: string; readonly locales: Texts }[],
): void {
  files.value = JSON.stringify(plugins.map(({ id, locales }) => [id, locales]))
}

/** The text of the key in the current language, or the English one of the manifest. */
export const getManifestText = (pluginId: string, key: string, english: string): string =>
  texts.value.get(pluginId)?.[key] ?? english

/** The sentence of a key of the plugin's en.json in the current language; a text that is not a key is returned as it is. */
export function getPluginText(
  pluginId: string,
  text: string,
  params: Readonly<Record<string, string>>,
): string {
  const plugin = translators.value.get(pluginId)
  return plugin && Object.hasOwn(plugin.en, text) ? plugin.translate(text, params) : text
}
