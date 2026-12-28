/** The texts of the manifests in the language of the window. Every plugin here is invented. */
import { afterEach, describe, expect, it } from 'vitest'
import { computed, ref } from 'vue'
import { getManifestText, setPluginLocales } from './index'

const GARDEN = 'org.example.garden'
const TITLE = 'manifest.commands.beds.water.title'

const language = ref('en')
const getLanguage = () => language.value
const createTranslator = () => (key: string) => key

afterEach(() => {
  language.value = 'en'
  setPluginLocales([], { createTranslator, getLanguage })
})

describe('getManifestText', () => {
  it('changes a computed text when the language changes', () => {
    setPluginLocales(
      [{ id: GARDEN, locales: { en: '{}', ru: JSON.stringify({ [TITLE]: 'Полить грядки' }) } }],
      { createTranslator, getLanguage },
    )
    const text = computed(() => getManifestText(GARDEN, TITLE, 'Water the beds'))
    expect(text.value).toBe('Water the beds')

    language.value = 'ru'

    expect(text.value).toBe('Полить грядки')
  })

  it('gives the English text when the language has no text for the key', () => {
    setPluginLocales(
      [
        { id: GARDEN, locales: { en: '{}', ru: '{}' } },
        { id: 'org.example.plain', locales: {} },
      ],
      { createTranslator, getLanguage },
    )

    language.value = 'ru'

    expect(getManifestText(GARDEN, TITLE, 'Water the beds')).toBe('Water the beds')
    expect(getManifestText('org.example.plain', TITLE, 'Water the lawn')).toBe('Water the lawn')
  })
})
