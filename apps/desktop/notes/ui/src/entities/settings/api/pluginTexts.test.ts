/** The sentences of invented plugins, made by the translator of the window. */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { computed, nextTick, shallowRef } from 'vue'
import { createPluginTasks, getPluginText, setPluginLocales } from '@numen/plugin-host'
import { createTranslator, getLanguage, setLanguage } from '@numen/ui'

const GARDEN = 'org.example.garden'

afterEach(() => {
  setLanguage('en')
  setPluginLocales([], { createTranslator, getLanguage })
})

describe('getPluginText', () => {
  const setGardenTexts = (en: Record<string, string>, ru: Record<string, string>) =>
    setPluginLocales(
      [
        { id: GARDEN, locales: { en: JSON.stringify(en), ru: JSON.stringify(ru) } },
        { id: 'org.example.plain', locales: {} },
      ],
      { createTranslator, getLanguage },
    )

  it('changes a computed text with its params when the language changes', () => {
    setGardenTexts({ 'beds.water': 'Watering {bed}' }, { 'beds.water': 'Полив: {bed}' })
    const text = computed(() => getPluginText(GARDEN, 'beds.water', { bed: 'Roses' }))
    expect(text.value).toBe('Watering Roses')

    setLanguage('ru')

    expect(text.value).toBe('Полив: Roses')
  })

  it('gives the English sentence when the language lacks the key', () => {
    setGardenTexts({ 'beds.water': 'Watering {bed}' }, {})
    setLanguage('ru')

    expect(getPluginText(GARDEN, 'beds.water', { bed: 'Roses' })).toBe('Watering Roses')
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

describe('createPluginTasks', () => {
  it('reports the title and the failure of a task again when the language changes', async () => {
    const pluginId = 'md.example.mine'
    setPluginLocales(
      [
        {
          id: pluginId,
          locales: {
            en: '{"task.read": "Reading {file}", "task.locked": "{file} is locked"}',
            ru: '{"task.read": "Чтение: {file}", "task.locked": "Файл {file} закрыт"}',
          },
        },
      ],
      { createTranslator, getLanguage },
    )
    const tasks = shallowRef([
      {
        id: 'a',
        label: 'task.read',
        about: '',
        progress: { completedCount: 1, total: 2 },
        error: 'task.locked',
        params: { file: 'tide.pdf' },
        source: { pluginId, pluginName: 'Example' },
      },
    ])
    const handler = vi.fn()
    createPluginTasks(tasks, pluginId).watch(handler)
    expect(handler.mock.lastCall?.[0]).toMatchObject([
      { title: 'Reading tide.pdf', error: 'tide.pdf is locked' },
    ])

    setLanguage('ru')
    await nextTick()

    expect(handler.mock.lastCall?.[0]).toMatchObject([
      { title: 'Чтение: tide.pdf', error: 'Файл tide.pdf закрыт' },
    ])
  })
})
