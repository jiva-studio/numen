/**
 * The settings of the window, put together: the lists the palette offers for
 * each setting, and the settings tab reaching each setting through the same
 * piece of code the palette does.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import { getLanguage, setLanguage } from '@numen/ui'
import { createWindowSettingsPart } from '@/testing/windowSettings'
import { createSettingsStore, type PluginInfo, type PluginSettingInfo } from '@/entities/settings'
import { createSettingsCoreApi, type SettingsCore } from '@/testing/settingsWire'
import type { MessageLog, MessageWriter } from '@/shared/model/notices/messages'
import type { WindowTabs } from '@/entities/tab'
import { win } from '@numen/ui'
import { createLostConnection, type CoreAnswers } from '@numen/core-client/testing'

const createSettings = (
  overrides: Partial<Parameters<typeof createWindowSettingsPart>[0]> = {},
  others: CoreAnswers = {},
) => {
  const writers: string[] = []
  const writerFns: Record<string, ReturnType<typeof vi.fn<MessageWriter>>> = {}
  const core = {
    getSettings: vi.fn(async () => ({
      written: '{}',
      path: '/vault/.numen/settings.json',
    })),
    updateSettings: vi.fn(async () => undefined),
    watchSettings: vi.fn(async function* () {
      yield* []
    }),
    retryPlugin: vi.fn(async () => ({ ok: true, value: null })),
    choosePluginPath: vi.fn(async () => ({ path: '/picked', isChosen: true, problem: '' })),
    getPluginData: vi.fn(async () => 5),
    deletePluginData: vi.fn(async () => undefined),
  } as unknown as SettingsCore
  const api = createSettingsCoreApi(core, others)
  const log = {
    getWriter: (name: string) => {
      writers.push(name)
      const fn = vi.fn()
      writerFns[name] = fn
      return fn
    },
  } as unknown as MessageLog
  const handle = { openTab: vi.fn(async () => ''), openTabAdjacent: vi.fn(async () => '') }
  const windowTabs = { handle } as unknown as WindowTabs
  const onSizeChanged = vi.fn()
  const settings = createWindowSettingsPart({
    api,
    rest: createSettingsStore(api.configuration.settings, (text, level) =>
      writerFns.configured?.(text, level),
    ),
    log,
    windowTabs,
    onSizeChanged,
    getSettingsViews: () => new Map(),
    getPlatform: () => 'linux',
    ...overrides,
  })
  return { api, settings, writers, writerFns, handle, core, onSizeChanged }
}

const SHELL_DECLARATION: readonly PluginSettingInfo[] = [
  {
    key: 'appearance.theme',
    type: 'enum',
    title: 'Theme',
    description: '',
    default: 'preset:numen',
    palette: true,
    icon: 'palette',
    preview: true,
    activeOptions: [{ value: 'preset:numen', title: 'numen', detail: '' }],
    value: 'preset:numen',
  },
  {
    key: 'appearance.mode',
    type: 'enum',
    title: 'Light or dark',
    description: '',
    default: 'system',
    palette: true,
    preview: true,
    options: [{ value: 'system', title: 'System', detail: '' }],
  },
  {
    key: 'appearance.interfaceScale',
    type: 'range',
    title: 'Interface size',
    description: '',
    default: 1,
    palette: true,
    preview: true,
    min: 0.8,
    max: 2,
    step: 0.1,
  },
  {
    key: 'appearance.textScale',
    type: 'range',
    title: 'Reading size',
    description: '',
    default: 1,
    palette: true,
    preview: true,
    min: 0.8,
    max: 1.75,
    step: 0.1,
  },
  {
    key: 'naming.syncTitleAndFilename',
    type: 'boolean',
    title: 'Sync title and filename',
    description: '',
    default: true,
    palette: true,
  },
  {
    key: 'performance.profile',
    type: 'enum',
    title: 'Performance profile',
    description: '',
    default: 'balanced',
    palette: true,
    options: [
      { value: 'eco', title: 'Eco', detail: '' },
      { value: 'balanced', title: 'Balanced', detail: '' },
    ],
  },
]

const SCANNER: PluginInfo = {
  id: 'md.example.scanner',
  name: 'Scanner',
  version: '1.0.0',
  description: '',
  isActive: true,
  capabilities: [],
  hasFrontend: false,
  hasBackend: false,
  settings: [
    {
      key: 'autoScan',
      type: 'boolean',
      title: 'Auto scan',
      description: '',
      default: false,
      palette: true,
    },
  ],
}

describe('the settings as they are put together', () => {
  it('gives each setting a message writer under a name of its own', () => {
    const { writers } = createSettings()

    expect([...writers].sort()).toStrictEqual([
      'appearance',
      'configured',
      'connections',
      'plugins',
    ])
  })

  it('opens the settings tab as kind of tab', () => {
    const { settings } = createSettings()

    expect(settings.kinds).toStrictEqual([settings.configured.kind])
  })

  it('puts the appearance away when it is put away', async () => {
    vi.useFakeTimers()
    try {
      const { settings, onSizeChanged } = createSettings()

      settings.appearance.preview.keyboard.showSizePreview('interfaceScale', 1.2)
      settings.close()
      vi.advanceTimersByTime(1000)
      await Promise.resolve()

      expect(onSizeChanged).not.toHaveBeenCalled()
    } finally {
      vi.useRealTimers()
    }
  })

  it('reads the settings once when it starts and never again on a timer', async () => {
    vi.useFakeTimers()
    try {
      const listThemes = vi.fn(() => ({
        themes: [],
        appliedTheme: 'preset:numen',
        mode: 0,
        interfaceScale: 1,
        textScale: 1,
        interfaceScaleBounds: { min: 0.8, max: 2 },
        textScaleBounds: { min: 0.8, max: 1.75 },
      }))
      const { settings, core } = createSettings(
        {},
        {
          theme: {
            listThemes,
            readTheme: () => ({ css: '' }),
            async *watchThemes() {
              yield* []
            },
          },
        },
      )

      await settings.start()
      expect(listThemes).toHaveBeenCalledTimes(1)
      expect(core.getSettings).toHaveBeenCalledTimes(1)

      vi.advanceTimersByTime(20000)
      expect(core.getSettings).toHaveBeenCalledTimes(1)

      settings.close()
    } finally {
      vi.useRealTimers()
    }
  })

  it('notifies onSizeChanged when appearance.sized changes', async () => {
    const { settings, onSizeChanged } = createSettings()
    settings.appearance.state.settings.value = { interfaceScale: 110, textScale: 105 }
    await Promise.resolve()
    expect(onSizeChanged).toHaveBeenCalledTimes(1)
  })
})

describe('the language of dictation', () => {
  const listLanguagesWritten = async (value: string | undefined, options: readonly string[]) => {
    const device = vi.spyOn(win.navigator, 'language', 'get').mockReturnValue('ru-RU')
    const { settings, core } = createSettings()
    const language: PluginSettingInfo = {
      key: 'speech.language',
      type: 'enum',
      title: 'Dictation language',
      description: '',
      default: undefined,
      activeOptions: options.map((tag) => ({ value: tag, title: tag, detail: '' })),
      value,
    }
    vi.mocked(core.getSettings).mockResolvedValue({ written: '{}', path: '', app: [language] })
    await settings.start()
    await settings.rest.write.writeSetting(['app', 'naming', 'syncTitleAndFilename'], true)
    settings.close()
    device.mockRestore()
    const edits = vi.mocked(core.updateSettings).mock.calls.flatMap(([batch]) => batch)
    return edits.filter((one) => one.at.includes('language')).map((one) => one.value)
  }

  it('is written from the device while the settings have none', async () => {
    expect(await listLanguagesWritten(undefined, ['en', 'ru'])).toStrictEqual(['"ru"'])
  })

  it('stays as the settings have it', async () => {
    expect(await listLanguagesWritten('de', ['de', 'en', 'ru'])).toStrictEqual([])
  })

  it('is not written while no plugin gives a language', async () => {
    expect(await listLanguagesWritten(undefined, [])).toStrictEqual([])
  })
})

describe('the lists the palette offers for a setting', () => {
  it('offers nothing for a command that is over no setting', () => {
    const { settings } = createSettings()
    settings.rest.state.target.value = {
      indexing: { embedding: { model: { name: 'people/own-model' } } },
    }

    expect(settings.paletteLists.getStepGroups('app:note.createChild', '')).toStrictEqual([])
  })

  it('offers the six settings of the shell from the declaration the core sends', () => {
    const { settings } = createSettings()
    settings.rest.state.app.value = SHELL_DECLARATION

    const ids = settings.settingPalette.getCommands().map((one) => one.id)

    expect(ids).toStrictEqual([
      'setting:app:appearance.theme',
      'setting:app:appearance.mode',
      'setting:app:appearance.interfaceScale',
      'setting:app:appearance.textScale',
      'setting:app:naming.syncTitleAndFilename',
      'setting:app:performance.profile',
    ])
  })

  it('offers the settings of the installed plugins together with those of the shell', () => {
    const { settings } = createSettings()
    settings.rest.state.app.value = SHELL_DECLARATION
    settings.rest.state.plugins.value = [SCANNER]

    const ids = settings.settingPalette.getCommands().map((one) => one.id)

    expect(ids).toContain('setting:app:performance.profile')
    expect(ids).toContain('setting:md.example.scanner:autoScan')
  })

  it('draws the rows of every command from the adapter, whichever owner declares the setting', () => {
    const { settings } = createSettings()
    settings.rest.state.app.value = SHELL_DECLARATION
    settings.rest.state.plugins.value = [SCANNER]

    for (const command of [
      'setting:app:performance.profile',
      'setting:app:naming.syncTitleAndFilename',
      'setting:md.example.scanner:autoScan',
    ]) {
      const groups = settings.paletteLists.getStepGroups(command, '')
      expect(groups.length, command).toBe(1)
      expect(groups).toStrictEqual(settings.settingPalette.lists.getStepGroups(command, ''))
    }
  })

  it('writes the row chosen under the path of the setting through the settings the window holds', async () => {
    const { settings, core } = createSettings()
    settings.rest.state.app.value = SHELL_DECLARATION

    await settings.settingPalette.choose('setting:app:performance.profile', 'eco')

    expect(core.updateSettings).toHaveBeenCalledWith([
      { at: ['app', 'performance', 'profile'], value: '"eco"' },
    ])
  })
})

const PLUGINS: readonly PluginInfo[] = [
  { ...SCANNER, id: 'plugin.other', name: 'Other Plugin', settings: [] },
  { ...SCANNER, id: 'plugin.ocr', name: 'OCR Plugin', settings: [] },
]

describe('the settings tab', () => {
  it('reads and writes the rest of the file through the settings the window holds', async () => {
    vi.useFakeTimers()
    try {
      const { settings, core } = createSettings()
      const { installation } = settings.configured.state
      const edits = [{ at: ['app', 'performance', 'profile'], value: '"eco"' }]

      await (installation.settings.write(edits) as unknown as Promise<void>)
      vi.advanceTimersByTime(1500)

      expect(installation.settings.getSetting(['app', 'performance', 'profile'])).toBe('eco')
      expect(core.updateSettings).toHaveBeenCalledWith(edits)
      expect(core.getSettings).not.toHaveBeenCalled()
      settings.close()
    } finally {
      vi.useRealTimers()
    }
  })

  it('shows the settings views of the plugins and the catalog', () => {
    const getSettingsViews = vi.fn(() => new Map())
    const { settings } = createSettings({ getSettingsViews })
    const { plugin } = settings.configured.state.installation

    expect(plugin.getSettingsViews).toBe(getSettingsViews)
    expect(plugin.catalog).toBeDefined()
  })

  it('reads a setting the core confirmed, with no write pending', () => {
    const { settings } = createSettings()
    const { installation } = settings.configured.state

    settings.rest.state.target.value = { a: { b: 'committed-val' } }

    expect(installation.settings.getConfirmedSetting?.(['a', 'b'])).toBe('committed-val')
    expect(installation.settings.isPending?.(['a', 'b'])).toBe(false)
  })

  it.each([
    ['plugin.ocr', 'Failed to start', 'OCR Plugin stopped: failed to start'],
    ['unknown.id', 'Failed unknown', 'unknown.id stopped: failed unknown'],
  ])('reports why the plugin %s did not start again', async (id, error, message) => {
    const { settings, core, writerFns } = createSettings()
    vi.mocked(core.getSettings).mockImplementation(async () => ({
      written: '{}',
      path: '/vault/.numen/settings.json',
      plugins: PLUGINS,
    }))
    settings.rest.state.plugins.value = PLUGINS
    vi.mocked(core.retryPlugin).mockResolvedValueOnce({ ok: false, error })

    await (settings.configured.state.installation.plugin.retryPlugin(
      id,
    ) as unknown as Promise<void>)

    expect(core.retryPlugin).toHaveBeenCalledWith(id)
    expect(writerFns.plugins).toHaveBeenCalledWith(message, 'warning')
    settings.close()
  })

  it('reads the settings once after a path is chosen, and not after the choice is cancelled', async () => {
    vi.useFakeTimers()
    try {
      const { settings, core } = createSettings()
      const { plugin } = settings.configured.state.installation
      vi.mocked(core.choosePluginPath).mockResolvedValueOnce({
        path: '/folder',
        isChosen: true,
        problem: '',
      })
      expect(await plugin.choosePath('plugin.ocr', 'dir')).toBe('')
      expect(core.getSettings).toHaveBeenCalledTimes(1)
      vi.advanceTimersByTime(1500)
      expect(core.getSettings).toHaveBeenCalledTimes(1)

      vi.mocked(core.choosePluginPath).mockResolvedValueOnce({
        path: '',
        isChosen: false,
        problem: 'cancelled',
      })
      expect(await plugin.choosePath('plugin.ocr', 'dir')).toBe('cancelled')
      expect(core.getSettings).toHaveBeenCalledTimes(1)
      settings.close()
    } finally {
      vi.useRealTimers()
    }
  })

  it('answers with the reason when the path dialog fails', async () => {
    const { settings, core } = createSettings()
    vi.mocked(core.choosePluginPath).mockRejectedValueOnce(createLostConnection('dialog crashed'))

    expect(
      await settings.configured.state.installation.plugin.choosePath('plugin.ocr', 'dir'),
    ).toBe('Numen is not responding; retrying')
  })

  it('reads and deletes the data of a plugin in the vault the window shows', async () => {
    const { api, settings, core } = createSettings(
      {},
      { windowService: { getCurrentVault: () => ({ vaultId: 'writing' }) } },
    )
    await api.window.shownVault.getShownVault()
    const { files } = settings.configured.state.installation.plugin

    expect(await files.getPluginData('plugin.ocr')).toBe(5)
    expect(core.getPluginData).toHaveBeenCalledWith('plugin.ocr')

    expect(await files.deletePluginData('plugin.ocr')).toBe('')
    expect(core.deletePluginData).toHaveBeenCalledWith('plugin.ocr')

    vi.mocked(core.deletePluginData).mockRejectedValueOnce(
      createLostConnection('permission denied'),
    )
    expect(await files.deletePluginData('plugin.ocr')).toBe('Numen is not responding; retrying')
  })

  it('reports a setting that could not be saved', async () => {
    const { settings, core, writerFns } = createSettings()
    vi.mocked(core.updateSettings).mockRejectedValueOnce(createLostConnection('write failed'))

    const failed = settings.configured.state.installation.settings.write([
      { at: ['app', 'performance', 'profile'], value: '"eco"' },
    ]) as unknown as Promise<void>
    await failed.catch(() => undefined)

    await vi.waitFor(() =>
      expect(writerFns.configured).toHaveBeenCalledWith(
        'Setting not saved: Numen is not responding; retrying',
        'error',
      ),
    )
    settings.close()
  })
})

describe('the plugin catalog', () => {
  it('writes the reason a plugin source failed to the window log', async () => {
    const { settings, writerFns } = createSettings(
      {},
      {
        pluginCatalog: {
          listCatalog: () => ({
            entries: [],
            sourceErrors: [
              {
                source: 'local',
                message: 'duplicate plugin id "sample.notes" in /plugins/a and /plugins/b',
              },
            ],
          }),
        },
      },
    )

    settings.rest.state.plugins.value = [SCANNER]

    await vi.waitFor(() =>
      expect(writerFns.configured).toHaveBeenCalledWith(
        'The plugin source local failed: duplicate plugin id "sample.notes" in /plugins/a and /plugins/b',
        'error',
      ),
    )
    settings.close()
  })

  it('writes the reason the catalog is unavailable to the window log', async () => {
    const { settings, writerFns } = createSettings(
      {},
      {
        pluginCatalog: {
          listCatalog: () => {
            throw createLostConnection('the catalog is down')
          },
        },
      },
    )

    settings.rest.state.plugins.value = [SCANNER]

    await vi.waitFor(() =>
      expect(writerFns.configured).toHaveBeenCalledWith(
        'The plugin catalog is unavailable: Numen is not responding; retrying',
        'error',
      ),
    )
    settings.close()
  })
})

describe('the language of the window', () => {
  afterEach(() => setLanguage('en'))

  const LANGUAGE: PluginSettingInfo = {
    key: 'appearance.language',
    type: 'enum',
    title: 'Language',
    description: '',
    default: 'system',
    palette: true,
    preview: true,
    options: [
      { value: 'system', title: 'System', detail: '' },
      { value: 'en', title: 'English', detail: '' },
      { value: 'ru', title: 'Русский', detail: '' },
    ],
  }

  const loadWindow = async (language: string) => {
    const parts = createSettings()
    vi.mocked(parts.core.getSettings).mockResolvedValue({
      written: JSON.stringify({ app: { appearance: { language } } }),
      path: '/vault/.numen/settings.json',
      app: [{ ...LANGUAGE, value: language }],
    })
    await parts.settings.start()
    await nextTick()
    return parts.settings
  }

  it('is the one the settings hold', async () => {
    const settings = await loadWindow('ru')

    expect(getLanguage()).toBe('ru')
    settings.close()
  })

  it('changes at once when another one is written', async () => {
    const settings = await loadWindow('ru')

    await settings.rest.write.writeSettings([
      { at: ['app', 'appearance', 'language'], value: '"en"' },
    ])
    await nextTick()

    expect(getLanguage()).toBe('en')
    settings.close()
  })

  it('is previewed in the palette and restored when the list is left', async () => {
    const settings = await loadWindow('en')

    settings.paletteLists.applyItemPreview('setting:app:appearance.language', 'ru')
    expect(getLanguage()).toBe('ru')

    settings.paletteLists.applyItemPreview('setting:app:appearance.language', '')
    expect(getLanguage()).toBe('en')
    settings.close()
  })
})
