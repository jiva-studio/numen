/** The texts of invented plugins and of their manifests in the language of the window. */
import { afterEach, describe, expect, it } from 'vitest'
import { computed } from 'vue'
import { setLanguage } from '@numen/ui'
import { getManifestText, getPluginText, setPluginLocales } from './index'

const GARDEN = 'org.example.garden'
const TITLE = 'manifest.commands.beds.water.title'

afterEach(() => {
  setLanguage('en')
  setPluginLocales([])
})

describe('getManifestText', () => {
  it('changes a computed text when the language changes', () => {
    setPluginLocales([
      { id: GARDEN, locales: { en: '{}', ru: JSON.stringify({ [TITLE]: 'Полить грядки' }) } },
    ])
    const text = computed(() => getManifestText(GARDEN, TITLE, 'Water the beds'))
    expect(text.value).toBe('Water the beds')

    setLanguage('ru')

    expect(text.value).toBe('Полить грядки')
  })

  it('gives the English text when the language has no text for the key', () => {
    setPluginLocales([
      { id: GARDEN, locales: { en: '{}', ru: '{}' } },
      { id: 'org.example.plain', locales: {} },
    ])

    setLanguage('ru')

    expect(getManifestText(GARDEN, TITLE, 'Water the beds')).toBe('Water the beds')
    expect(getManifestText('org.example.plain', TITLE, 'Water the lawn')).toBe('Water the lawn')
  })
})

describe('getPluginText', () => {
  const setGardenTexts = (en: Record<string, string>, ru: Record<string, string>) =>
    setPluginLocales([
      { id: GARDEN, locales: { en: JSON.stringify(en), ru: JSON.stringify(ru) } },
      { id: 'org.example.plain', locales: {} },
    ])

  it('changes a computed text with its params when the language changes', () => {
    setGardenTexts({ 'beds.water': 'Watering {bed}' }, { 'beds.water': 'Полив: {bed}' })
    const text = computed(() => getPluginText(GARDEN, 'beds.water', { bed: 'Roses' }))
    expect(text.value).toBe('Watering Roses')

    setLanguage('ru')

    expect(text.value).toBe('Полив: Roses')
  })

  it('gives a text that is not a key of the plugin unchanged', () => {
    setGardenTexts({ 'beds.water': 'Watering {bed}' }, { 'beds.water': 'Полив: {bed}' })
    setLanguage('ru')

    expect(getPluginText(GARDEN, 'open {bed}: no such file', { bed: 'Roses' })).toBe(
      'open {bed}: no such file',
    )
    expect(getPluginText('org.example.plain', 'beds.water', { bed: 'Roses' })).toBe('beds.water')
    expect(getPluginText('', 'Indexing the vault', {})).toBe('Indexing the vault')
  })

  it('selects the plural form by a count sent as a string', () => {
    setGardenTexts(
      { 'beds.count': '{count, plural, one {# bed} other {# beds}}' },
      { 'beds.count': '{count, plural, one {# грядка} few {# грядки} other {# грядок}}' },
    )
    const listTexts = () =>
      ['1', '3', '5'].map((count) => getPluginText(GARDEN, 'beds.count', { count }))
    expect(listTexts()).toStrictEqual(['1 bed', '3 beds', '5 beds'])

    setLanguage('ru')

    expect(listTexts()).toStrictEqual(['1 грядка', '3 грядки', '5 грядок'])
  })

  it('writes a date sent as a string of milliseconds in the current language', () => {
    setGardenTexts(
      { 'beds.until': 'Closed until {time, date, long}' },
      { 'beds.until': 'Закрыто до {time, date, long}' },
    )
    const params = { time: String(Date.UTC(2026, 2, 5, 12)) }
    expect(getPluginText(GARDEN, 'beds.until', params)).toBe('Closed until March 5, 2026')

    setLanguage('ru')

    expect(getPluginText(GARDEN, 'beds.until', params)).toContain('Закрыто до 5 марта 2026')
  })
})
