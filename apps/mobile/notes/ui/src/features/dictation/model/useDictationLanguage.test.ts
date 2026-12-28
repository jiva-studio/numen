/** The language of dictation against the settings calls of the core. */
import { flushPromises } from '@vue/test-utils'
import { createSettingsRpc } from '@numen/core-client'
import { createCoreTransport } from '@numen/core-client/testing'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import { createPluginSettingsApi, usePluginSettings } from '@/entities/plugin-settings'
import { win } from '@numen/ui'
import { useDictationLanguage } from './useDictationLanguage'

afterEach(() => vi.restoreAllMocks())

async function startWith(device: string, stored: string, tags: readonly string[]) {
  vi.spyOn(win.navigator, 'language', 'get').mockReturnValue(device)
  const written: unknown[] = []
  const transport = createCoreTransport({
    settingsService: {
      getSettings: () => ({
        app: [
          {
            key: 'speech.language',
            type: 'enum',
            valueJson: stored,
            optionsFrom: 'languages:speech.dictate',
            activeOptions: tags.map((value) => ({ value, title: value })),
          },
        ],
      }),
      writeSettings: (request) => {
        written.push(...request.settings.map(({ keyPath, value }) => ({ keyPath, value })))
        return {}
      },
    },
  })
  const settings = usePluginSettings(
    createPluginSettingsApi({ settings: createSettingsRpc(transport) }),
  )
  const getLanguage = effectScope().run(() => useDictationLanguage(() => settings))!
  const before = getLanguage()
  await settings.load()
  await flushPromises()
  return { settings, getLanguage, before, written }
}

describe('useDictationLanguage', () => {
  it.each([
    ['pt-BR', ['en', 'pt', 'pt-BR'], 'pt-BR'],
    ['ru-RU', ['en', 'ru'], 'ru'],
    ['fi-FI', ['de', 'en'], 'en'],
  ])(
    'writes the language of the phone %s once while the settings have none',
    async (device, tags, expected) => {
      const { settings, getLanguage, before, written } = await startWith(device, '', tags)

      expect(before).toBe('')
      expect(getLanguage()).toBe(expected)
      expect(written).toEqual([
        { keyPath: ['app', 'speech', 'language'], value: JSON.stringify(expected) },
      ])

      await settings.write('app/speech.language', 'en')
      await flushPromises()
      expect(getLanguage()).toBe('en')
      expect(written).toHaveLength(2)
    },
  )

  it('keeps the language the person chose', async () => {
    const { getLanguage, written } = await startWith('ru-RU', '"sr"', ['en', 'ru', 'sr'])

    expect(getLanguage()).toBe('sr')
    expect(written).toEqual([])
  })

  it('writes nothing while no plugin recognizes speech', async () => {
    const { getLanguage, written } = await startWith('ru-RU', '', [])

    expect(getLanguage()).toBe('')
    expect(written).toEqual([])
  })
})
