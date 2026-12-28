/** The texts of a plugin in the window, which follow the language. The plugin is invented. */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { WIRE_ERROR_CODE } from '@numen/core-client'
import type { CoreAnswers } from '@numen/core-client/testing'
import { setLanguage } from '@numen/ui'
import { Palette, type PaletteGroup } from '@numen/workbench'
import { createPendingStream } from '@/testing/answers'
import { readWindowTasks } from '@/testing/mocks/window'
import {
  createWindowTransport,
  getWindowParts,
  listCards,
  mountWindow,
  settle,
} from '@/testing/window'

const GARDEN = 'org.example.garden'
const WATER_ID = `${GARDEN}:beds.water`

const ENGLISH = {
  'task.water': 'Watering {bed}',
  'task.dry': 'The well of {bed} is dry',
  'command.locked': 'The gate of {bed} is locked',
  'health.frost': '{count, plural, one {# bed is} other {# beds are}} frozen',
  'health.frost.detail': 'The coldest is {bed}',
  'health.frost.action': 'Warm {bed}',
}

const RUSSIAN = {
  'task.water': 'Полив: {bed}',
  'task.dry': 'Колодец пуст: {bed}',
  'command.locked': 'Калитка закрыта: {bed}',
  'health.frost':
    '{count, plural, one {Замёрзла # грядка} few {Замёрзли # грядки} other {Замёрзло # грядок}}',
  'health.frost.detail': 'Самая холодная: {bed}',
  'health.frost.action': 'Согреть {bed}',
  'manifest.commands.beds.water.title': 'Полить грядки',
  'manifest.settings.season.title': 'Время года',
}

const createGardenTransport = (answers: CoreAnswers = {}) =>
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
            locales: { en: JSON.stringify(ENGLISH), ru: JSON.stringify(RUSSIAN) },
          },
        ],
        app: [
          {
            key: 'editor.softWrap',
            type: 'bool',
            title: 'Soft wrap',
            group: 'display',
            defaultJson: 'true',
            valueJson: 'true',
            isShown: true,
          },
        ],
        appGroups: [{ id: 'display', title: 'Display' }],
      }),
      ...answers.settingsService,
    },
    pluginCommands: {
      listCommands: () => ({
        commands: [{ pluginId: GARDEN, id: 'beds.water', title: 'Water the beds' }],
      }),
      ...answers.pluginCommands,
    },
    ...(answers.windowService ? { windowService: answers.windowService } : {}),
    ...(answers.pluginHealth ? { pluginHealth: answers.pluginHealth } : {}),
  })

const stubResizeObserver = () =>
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe = vi.fn()
      unobserve = vi.fn()
      disconnect = vi.fn()
    },
  )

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
    stubResizeObserver()
    const window = await mountWindow(createGardenTransport())
    const listTitles = () => window.findAll('.settings__name').map((one) => one.text())
    getWindowParts(window).palette.commandDeps.navigator.openSettings({ pluginId: GARDEN })
    await vi.waitFor(() => expect(listTitles()).toStrictEqual(['Season']))

    setLanguage('ru')
    await settle()

    expect(listTitles()).toStrictEqual(['Время года'])
  })
})

describe('the texts of the core when the language changes', () => {
  const createCoreTaskTransport = (answers: CoreAnswers = {}) =>
    createGardenTransport({
      ...answers,
      windowService: {
        watchTasks: async function* () {
          yield {
            tasks: [
              { id: 'index', title: 'task.indexVault' },
              { id: 'query', pluginId: GARDEN, title: 'task.search' },
              {
                id: 'pause',
                title: 'task.vectorsPaused',
                detail: 'task.vectorsPaused.until',
                params: { until: String(Date.UTC(2027, 2, 5, 12)) },
              },
            ],
          }
          yield* createPendingStream()
        },
      },
    })

  it('changes its tasks, also one that names a plugin', async () => {
    const window = await mountWindow(createCoreTaskTransport())
    const listTasks = () =>
      readWindowTasks(getWindowParts(window).pluginHost).map((one) => [one.label, one.about])
    await vi.waitFor(() =>
      expect(listTasks()).toStrictEqual([
        ['Indexing the vault', ''],
        ['Search', ''],
        ['Search by meaning is paused', 'until March 5, 2027'],
      ]),
    )

    setLanguage('ru')
    await settle()

    expect(listTasks()).toStrictEqual([
      ['Индексирование хранилища', ''],
      ['Поиск', ''],
      ['Поиск по смыслу приостановлен', expect.stringContaining('до 5 марта 2027')],
    ])
  })

  it('shows its tasks as sentences while the settings cannot be read', async () => {
    const window = await mountWindow(
      createCoreTaskTransport({
        settingsService: {
          getSettings: () => {
            throw new Error('numen.json is locked')
          },
        },
      }),
    )

    await vi.waitFor(() =>
      expect(
        readWindowTasks(getWindowParts(window).pluginHost).map((one) => one.label),
      ).toContain('Indexing the vault'),
    )
  })

  it('changes its settings on the open page', async () => {
    stubResizeObserver()
    const window = await mountWindow(createGardenTransport())
    const listTitles = () => window.findAll('.settings__name').map((one) => one.text())
    getWindowParts(window).palette.commandDeps.navigator.openSettings({ pluginId: 'editor' })
    await vi.waitFor(() => expect(listTitles()).toStrictEqual(['Soft wrap']))

    setLanguage('ru')
    await settle()

    expect(listTitles()).toStrictEqual(['Переносить строки'])
    expect(window.text()).toContain('Отображение')
  })
})

describe('the texts a plugin sends as keys when the language changes', () => {
  const params = { bed: 'Roses', count: '3' }

  it('changes the title and the failure of a task in the list', async () => {
    const window = await mountWindow(
      createGardenTransport({
        windowService: {
          watchTasks: async function* () {
            yield {
              tasks: [
                { id: 'water', pluginId: GARDEN, title: 'task.water', params },
                {
                  id: 'well',
                  pluginId: GARDEN,
                  title: 'task.water',
                  failureReason: 'task.dry',
                  params,
                },
                { id: 'index', title: 'Indexing the vault', failureReason: 'open {bed}: denied' },
              ],
            }
            yield* createPendingStream()
          },
        },
      }),
    )
    const listTasks = () =>
      readWindowTasks(getWindowParts(window).pluginHost).map((one) => [one.label, one.error])
    await vi.waitFor(() =>
      expect(listTasks()).toStrictEqual([
        ['Watering Roses', ''],
        ['Watering Roses', 'The well of Roses is dry'],
        ['Indexing the vault', 'open {bed}: denied'],
      ]),
    )

    setLanguage('ru')
    await settle()

    expect(listTasks()).toStrictEqual([
      ['Полив: Roses', ''],
      ['Полив: Roses', 'Колодец пуст: Roses'],
      ['Indexing the vault', 'open {bed}: denied'],
    ])
  })

  const runWater = async (message: string) => {
    const window = await mountWindow(
      createGardenTransport({
        pluginCommands: {
          runPluginCommand: () => ({ error: WIRE_ERROR_CODE.INTERNAL, message, params }),
        },
      }),
    )
    const { palette } = getWindowParts(window)
    palette.runCommand(WATER_ID, palette.getTarget())
  }

  it('changes the message of a failed command', async () => {
    await runWater('command.locked')
    await vi.waitFor(() => expect(listCards()).toStrictEqual(['The gate of Roses is locked']))

    setLanguage('ru')
    await settle()

    expect(listCards()).toStrictEqual(['Калитка закрыта: Roses'])
  })

  it('shows the message of a failed command that is not a key unchanged', async () => {
    await runWater('open {bed}: permission denied')
    await vi.waitFor(() => expect(listCards()).toStrictEqual(['open {bed}: permission denied']))

    setLanguage('ru')
    await settle()

    expect(listCards()).toStrictEqual(['open {bed}: permission denied'])
  })

  const createFrostTransport = () =>
    createGardenTransport({
      pluginHealth: {
        watchHealth: async function* () {
          yield {
            items: [
              {
                pluginId: GARDEN,
                key: 'frost',
                text: 'health.frost',
                detail: 'health.frost.detail',
                params,
                action: {
                  command: 'app:settings.open',
                  values: { plugin: GARDEN },
                  title: 'health.frost.action',
                },
              },
            ],
          }
          yield* createPendingStream()
        },
      },
    })

  it('changes a health item in the list of tasks', async () => {
    const window = await mountWindow(createFrostTransport())
    const listTasks = () =>
      readWindowTasks(getWindowParts(window).pluginHost).map((one) => [
        one.error,
        one.about,
        one.actionLabel,
      ])
    await vi.waitFor(() =>
      expect(listTasks()).toStrictEqual([
        ['3 beds are frozen', 'The coldest is Roses', 'Warm Roses'],
      ]),
    )

    setLanguage('ru')
    await settle()

    expect(listTasks()).toStrictEqual([
      ['Замёрзли 3 грядки', 'Самая холодная: Roses', 'Согреть Roses'],
    ])
  })

  it('changes a health item on the open page of the plugin', async () => {
    stubResizeObserver()
    const window = await mountWindow(createFrostTransport())
    getWindowParts(window).palette.commandDeps.navigator.openSettings({ pluginId: GARDEN })
    const getAlertText = () => window.get('[role="alert"]').text()
    await vi.waitFor(() => expect(getAlertText()).toContain('3 beds are frozen'))

    setLanguage('ru')
    await settle()

    expect(getAlertText()).toContain('Замёрзли 3 грядки')
    expect(getAlertText()).toContain('Согреть Roses')
  })
})
