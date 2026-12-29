/** The sentence of the plugin that provides a capability. Every plugin here is invented. */
import { afterEach, describe, expect, it } from 'vitest'
import { getProviderText, setPluginLocales } from './manifestTexts'

type Texts = Readonly<Record<string, string>>

const createTranslator = (files: { readonly en: Texts }) => (key: string, params: Texts) =>
  (files.en[key] ?? key).replace('{name}', params['name'] ?? '')

const setLocales = (): void =>
  setPluginLocales(
    [
      { id: 'org.example.garden', locales: { en: '{"error.gone":"The bed is gone"}' } },
      {
        id: 'org.example.cloud',
        capabilities: ['vault.provider'],
        locales: { en: '{"error.gone":"{name} is gone"}' },
      },
    ],
    createTranslator,
  )

afterEach(() => setPluginLocales([], createTranslator))

describe('getProviderText', () => {
  it('returns the sentence of the plugin that declares the capability', () => {
    setLocales()

    expect(getProviderText('vault.provider', 'error.gone', { name: 'Recipes' })).toBe(
      'Recipes is gone',
    )
  })

  it('returns nothing for a text that is no key of the provider and for a capability of no plugin', () => {
    setLocales()

    expect(getProviderText('vault.provider', 'the index is closed', {})).toBeUndefined()
    expect(getProviderText('files.provider', 'error.gone', {})).toBeUndefined()
  })
})
