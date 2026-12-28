/** The texts of a plugin's manifest in the window, which follow the language. The plugin is invented. */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { setLanguage } from '@numen/ui'
import { Palette, type PaletteGroup } from '@numen/workbench'
import { createWindowTransport, getWindowParts, mountWindow, settle } from '@/testing/window'

const GARDEN = 'org.example.garden'
const WATER_ID = `${GARDEN}:beds.water`

const RUSSIAN = {
  'manifest.commands.beds.water.title': 'Полить грядки',
  'manifest.settings.season.title': 'Время года',
}

const createGardenTransport = () =>
  createWindowTransport({
    settingsService: {
      getSettings: () => ({
        settingsJson: '{}',
        version: 1n,
        path: '/vaults/Physics/.numen/settings.json',
        plugins: [
          {
            id: GARDEN,
            name: 'Garden',
            version: '1.0.0',
            isActive: true,
            hasBackend: true,
            settings: [
              {
                key: 'season',
                type: 'string',
                title: 'Season',
                defaultJson: '"spring"',
                valueJson: '"spring"',
                isShown: true,
              },
            ],
            locales: { en: '{}', ru: JSON.stringify(RUSSIAN) },
          },
        ],
      }),
    },
    pluginCommands: {
      listCommands: () => ({
        commands: [{ pluginId: GARDEN, id: 'beds.water', title: 'Water the beds' }],
      }),
    },
  })

afterEach(() => {
  setLanguage('en')
  vi.unstubAllGlobals()
})

describe('the texts of a manifest when the language changes', () => {
  it('changes the title of a command in the open palette', async () => {
    const window = await mountWindow(createGardenTransport())
    const getTitle = () => {
      const groups = window.findComponent(Palette).props('groups') as readonly PaletteGroup[]
      return groups.flatMap((group) => group.items).find((one) => one.id === WATER_ID)?.title
    }
    globalThis.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'p', ctrlKey: true, cancelable: true }),
    )
    await vi.waitFor(() => expect(getTitle()).toBe('Water the beds'))

    setLanguage('ru')
    await settle()

    expect(getTitle()).toBe('Полить грядки')
  })

  it('changes the title of a setting on the open page of the plugin', async () => {
    vi.stubGlobal(
      'ResizeObserver',
      class {
        observe = vi.fn()
        unobserve = vi.fn()
        disconnect = vi.fn()
      },
    )
    const window = await mountWindow(createGardenTransport())
    const listTitles = () => window.findAll('.settings__name').map((one) => one.text())
    getWindowParts(window).palette.commandDeps.navigator.openSettings({ pluginId: GARDEN })
    await vi.waitFor(() => expect(listTitles()).toStrictEqual(['Season']))

    setLanguage('ru')
    await settle()

    expect(listTitles()).toStrictEqual(['Время года'])
  })
})
