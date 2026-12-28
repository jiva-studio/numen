/**
 * The texts of the manifests of the plugins in the language of the window, from the locale files the core sends.
 */
import { computed, shallowRef } from 'vue'
import { getLanguage } from '@numen/ui'

type Texts = Readonly<Record<string, string>>

/** The files as text: a read that answers the same files changes no text, so no command is registered again. */
const files = shallowRef('[]')

const texts = computed(() => {
  const plugins = JSON.parse(files.value) as readonly (readonly [string, Texts])[]
  return new Map(
    plugins.map(([id, locales]) => [id, JSON.parse(locales[getLanguage()] ?? '{}') as Texts]),
  )
})

export function setPluginLocales(
  plugins: readonly { readonly id: string; readonly locales: Texts }[],
): void {
  files.value = JSON.stringify(plugins.map(({ id, locales }) => [id, locales]))
}

/** The text of the key in the current language, or the English one of the manifest. */
export const getManifestText = (pluginId: string, key: string, english: string): string =>
  texts.value.get(pluginId)?.[key] ?? english
