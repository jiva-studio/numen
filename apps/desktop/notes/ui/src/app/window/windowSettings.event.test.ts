/**
 * What the window does when a setting changes: one event reaches every reader of the setting,
 * whoever wrote it, and nothing reads the settings again on a timer.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import { createLostConnection } from '@numen/core-client/testing'
import { THEME_MODE, type ThemeModeCode } from '@numen/core-client'
import { createTestTabs } from '@/testing/tabs'
import {
  createSettingsStore,
  SETTINGS_WORDS,
  type PluginInfo,
  type SettingEdit,
} from '@/entities/settings'
import { createSettingsCoreApi, type SettingsCore } from '@/testing/settingsWire'
import type { MessageLog } from '@/shared/model/notices/messages'
import { WORDS } from '@/shared/ui/words'
import { createTestPluginSupport } from '@/testing/pluginSupport'
import { createWindowSettingsPart } from '@/testing/windowSettings'

const file = { current: {} as Record<string, unknown> }

const createFeed = () => {
  const pending: ((batch: readonly SettingEdit[]) => void)[] = []
  const queued: (readonly SettingEdit[])[] = []
  let signal: AbortSignal | undefined
  return {
    open: (given: AbortSignal): AsyncIterable<readonly SettingEdit[]> => {
      signal = given
      return {
        [Symbol.asyncIterator]: () => ({
          next: async () => {
            const batch =
              queued.shift() ??
              (await new Promise<readonly SettingEdit[]>((resolve) => pending.push(resolve)))
            return { done: false, value: batch }
          },
        }),
      }
    },
    push: (batch: readonly SettingEdit[]) => {
      const resolve = pending.shift()
      if (resolve) resolve(batch)
      else queued.push(batch)
    },
    isAborted: () => signal?.aborted ?? false,
  }
}

const settle = async () => {
  for (let step = 0; step < 50; step++) await Promise.resolve()
  await nextTick()
}

const PLUGIN = 'md.numen.eventful'

/** Puts back the transport that was installed before the core of the test. */

const create = (plugins: readonly PluginInfo[] = []) => {
  file.current = { app: { appearance: { mode: 'light' }, naming: { syncTitleAndFilename: true } } }
  const feed = createFeed()
  const core = {
    getSettings: vi.fn(async () => ({
      written: JSON.stringify(file.current),
      path: '/config/numen.json',
      plugins,
      app: [],
    })),
    updateSettings: vi.fn(async () => undefined),
    watchSettings: vi.fn((signal: AbortSignal) => feed.open(signal)),
  } as unknown as SettingsCore
  const api = createSettingsCoreApi(core, { theme: THEME })
  const log = { getWriter: () => vi.fn() } as unknown as MessageLog
  const windowTabs = createTestTabs()
  const settings = createWindowSettingsPart({
    api,
    rest: createSettingsStore(
      api.configuration.settings,
      SETTINGS_WORDS,
      log.getWriter('configured'),
    ),
    words: WORDS,
    log,
    windowTabs,
    onSizeChanged: vi.fn(),
    getSettingsViews: () => new Map(),
    getPlatform: () => 'linux',
  })
  return { settings, core, feed, windowTabs }
}

const change = (feed: ReturnType<typeof createFeed>, path: readonly string[], value: unknown) => {
  let target = file.current
  for (const step of path.slice(0, -1)) {
    target[step] = { ...((target[step] as Record<string, unknown> | undefined) ?? {}) }
    target = target[step] as Record<string, unknown>
  }
  target[path[path.length - 1] as string] = value
  feed.push([{ at: path, value: JSON.stringify(value) }])
}

const EVENTFUL: PluginInfo = {
  id: PLUGIN,
  name: 'Eventful',
  version: '1.0.0',
  description: '',
  isActive: false,
  capabilities: [],
  hasFrontend: true,
  hasBackend: false,
  settings: [],
}

const MODES: Record<string, ThemeModeCode> = {
  system: THEME_MODE.SYSTEM,
  light: THEME_MODE.LIGHT,
  dark: THEME_MODE.DARK,
}

/** What the core answers about the themes: the mode the file holds. */
const THEME = {
  listThemes: () => {
    const app = (file.current['app'] ?? {}) as Record<string, Record<string, unknown>>
    const mode = app['appearance']?.['mode'] as string | undefined
    return {
      themes: [],
      appliedTheme: 'preset:numen',
      mode: MODES[mode ?? 'system'] ?? THEME_MODE.SYSTEM,
      interfaceScale: 1,
      textScale: 1,
      interfaceScaleBounds: { min: 0.8, max: 1.4 },
      textScaleBounds: { min: 0.8, max: 1.4 },
    }
  },
  readTheme: () => ({ css: '' }),
  async *watchThemes() {
    yield* []
  },
}

describe('a setting that changes', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('recovers the saved appearance on retry and keeps one settings stream', async () => {
    const themes = vi.spyOn(THEME, 'listThemes').mockImplementationOnce(() => {
      throw createLostConnection('appearance offline')
    })
    const { settings, core } = create()
    vi.mocked(core.getSettings).mockRejectedValueOnce(createLostConnection('settings offline'))
    try {
      await expect(settings.start()).rejects.toThrow('settings offline')
      await settings.start()
      await settle()

      expect(settings.appearance.state.mode.value).toBe('light')
      expect(core.watchSettings).toHaveBeenCalledTimes(1)
    } finally {
      settings.close()
      themes.mockRestore()
    }
  })

  it('shows its new value in the settings of the window when the event arrives', async () => {
    const { settings, feed } = create()
    await settings.start()
    expect(settings.rest.read.getSetting(['app', 'appearance', 'mode'])).toBe('light')

    change(feed, ['app', 'appearance', 'mode'], 'dark')
    await vi.advanceTimersByTimeAsync(0)
    await settle()

    expect(settings.rest.read.getSetting(['app', 'appearance', 'mode'])).toBe('dark')
    settings.close()
  })

  it('shows the new value of a plugin setting when the event arrives', async () => {
    const { settings, feed } = create()
    await settings.start()

    change(feed, [PLUGIN, 'mode'], 'b')
    await vi.advanceTimersByTimeAsync(0)
    await settle()

    expect(settings.rest.read.getSetting([PLUGIN, 'mode'])).toBe('b')
    settings.close()
  })

  it('draws the mode in the window when the event arrives', async () => {
    const { settings, feed } = create()
    await settings.start()
    await vi.waitFor(() => expect(settings.appearance.state.mode.value).toBe('light'))

    change(feed, ['app', 'appearance', 'mode'], 'dark')

    await vi.waitFor(() => expect(settings.appearance.state.mode.value).toBe('dark'))
    settings.close()
  })

  it('shows the naming setting in the palette when the event arrives', async () => {
    const { settings, feed } = create()
    await settings.start()
    await settle()
    expect(settings.rest.read.getSetting(['app', 'naming', 'syncTitleAndFilename'])).toBe(true)

    change(feed, ['app', 'naming', 'syncTitleAndFilename'], false)
    await vi.advanceTimersByTimeAsync(0)
    await settle()

    expect(settings.rest.read.getSetting(['app', 'naming', 'syncTitleAndFilename'])).toBe(false)
    settings.close()
  })

  it('calls the handler a plugin registered for the setting once with the new value', async () => {
    const { settings, feed, windowTabs } = create()
    const support = createTestPluginSupport({
      windowTabs,
      tabOpeners: {
        registerExtensionReader: vi.fn(() => () => undefined),
        registerEditor: vi.fn(() => () => undefined),
      } as never,
      rest: settings.rest,
      getServices: () => ({}),
    })
    await settings.start()
    const handler = vi.fn()
    support.pluginHost.lifecycle.createContext(PLUGIN).plugin.settings.onChange('mode', handler)

    change(feed, [PLUGIN, 'mode'], 'b')
    await vi.advanceTimersByTimeAsync(0)
    await settle()

    expect(handler).toHaveBeenCalledExactlyOnceWith('b')
    settings.close()
  })

  it('loads a plugin switched off and on again once the core announces that it serves the plugin', async () => {
    const { settings, feed, windowTabs } = create([EVENTFUL])
    const support = createTestPluginSupport({
      windowTabs,
      tabOpeners: {
        registerExtensionReader: vi.fn(() => () => undefined),
        registerEditor: vi.fn(() => () => undefined),
      } as never,
      rest: settings.rest,
      getServices: () => ({}),
    })
    let isServed = true
    const deactivate = vi.fn()
    const load = vi.fn(async () => {
      if (!isServed) throw new Error('manifest.json answered 404')
      return { activate: () => undefined, deactivate }
    })
    const { status, start, registerPluginModule } = support.pluginLoader
    const writeSwitch = async (isEnabled: boolean) => {
      file.current = { ...file.current, [PLUGIN]: { enabled: isEnabled } }
      await settings.rest.write.writeSetting([PLUGIN, 'enabled'], isEnabled)
      await settle()
    }
    const announce = async (isEnabled: boolean) => {
      isServed = isEnabled
      feed.push([{ at: [PLUGIN, 'enabled'], value: String(isEnabled) }])
      await vi.advanceTimersByTimeAsync(0)
      await settle()
    }
    await settings.start()
    registerPluginModule(PLUGIN, load)
    await start()
    await status.startPlugin(PLUGIN)
    expect(load).toHaveBeenCalledTimes(1)

    await writeSwitch(false)
    await writeSwitch(true)
    await announce(false)
    expect(deactivate).toHaveBeenCalledTimes(1)
    expect(load).toHaveBeenCalledTimes(1)

    await announce(true)
    expect(load).toHaveBeenCalledTimes(2)
    expect(status.getFailedPlugins()).toStrictEqual([])
    settings.close()
  })

  it.each([
    ['the core announces it', true],
    ['the stream of changes was lost', false],
  ])('loads again a plugin asked for before the core served it once %s', async (_, isAnnounced) => {
    const { settings, feed, windowTabs } = create([EVENTFUL])
    const support = createTestPluginSupport({
      windowTabs,
      tabOpeners: {
        registerExtensionReader: vi.fn(() => () => undefined),
        registerEditor: vi.fn(() => () => undefined),
      } as never,
      rest: settings.rest,
      getServices: () => ({}),
    })
    let isServed = false
    const load = vi.fn(async () => {
      if (!isServed) throw new Error('manifest.json answered 404')
      return { activate: () => undefined }
    })
    const { status, start, registerPluginModule } = support.pluginLoader
    await settings.start()
    registerPluginModule(PLUGIN, load)
    await start()
    await status.startPlugin(PLUGIN)
    expect(status.getFailedPlugins()).toHaveLength(1)

    isServed = true
    if (isAnnounced) change(feed, [PLUGIN, 'enabled'], true)
    else settings.rest.changes.emit([])
    await vi.advanceTimersByTimeAsync(0)
    await settle()

    expect(load).toHaveBeenCalledTimes(2)
    expect(status.getFailedPlugins()).toStrictEqual([])
    settings.close()
  })

  it('does not call the handler of a plugin for a setting of another plugin', async () => {
    const { settings, feed, windowTabs } = create()
    const support = createTestPluginSupport({
      windowTabs,
      tabOpeners: {
        registerExtensionReader: vi.fn(() => () => undefined),
        registerEditor: vi.fn(() => () => undefined),
      } as never,
      rest: settings.rest,
      getServices: () => ({}),
    })
    await settings.start()
    const handler = vi.fn()
    support.pluginHost.lifecycle.createContext(PLUGIN).plugin.settings.onChange('mode', handler)

    change(feed, ['md.numen.other', 'mode'], 'b')
    await vi.advanceTimersByTimeAsync(0)
    await settle()

    expect(handler).not.toHaveBeenCalled()
    settings.close()
  })

  it('notifies the connections of a plugin of a change of the connections, the detected connections or an enabled plugin', async () => {
    const { settings, feed, windowTabs } = create()
    const support = createTestPluginSupport({
      windowTabs,
      tabOpeners: {
        registerExtensionReader: vi.fn(() => () => undefined),
        registerEditor: vi.fn(() => () => undefined),
      } as never,
      rest: settings.rest,
      getServices: () => ({}),
    })
    await settings.start()
    const handler = vi.fn()
    support.pluginHost.lifecycle.createContext(PLUGIN).host.work.connections!.onChange!(handler)

    change(feed, ['app', 'appearance', 'mode'], 'dark')
    await vi.advanceTimersByTimeAsync(0)
    await settle()
    expect(handler).not.toHaveBeenCalled()

    const pushes = [
      () => feed.push([{ at: ['detectedConnections'], value: '["c-gemini"]' }]),
      () => change(feed, ['connections'], { 'c-orchard': { type: 'acp' } }),
      () => change(feed, ['md.numen.agents.acp', 'enabled'], false),
    ]
    for (const push of pushes) {
      push()
      await vi.advanceTimersByTimeAsync(0)
      await settle()
    }

    expect(handler).toHaveBeenCalledTimes(3)
    settings.close()
  })

  it('is not read again at 1.5, 3.5, 7, 11 or 16 seconds after the window wrote it', async () => {
    const { settings, core } = create()
    await settings.start()
    await settle()
    const { installation } = settings.configured.state
    const reads = vi.mocked(core.getSettings).mock.calls.length

    await (installation.settings.write([
      { at: ['app', 'appearance', 'mode'], value: '"dark"' },
    ]) as unknown as Promise<void>)
    for (const second of [1.5, 3.5, 7, 11, 16, 20]) {
      await vi.advanceTimersByTimeAsync(second * 1000)
      await settle()
    }

    expect(vi.mocked(core.getSettings).mock.calls.length).toBeLessThanOrEqual(reads + 1)
    settings.close()
  })

  it('is read no more than once after the window started it, however long the window stays open', async () => {
    const { settings, core } = create()
    await settings.start()
    await settle()
    const reads = vi.mocked(core.getSettings).mock.calls.length

    await vi.advanceTimersByTimeAsync(60_000)
    await settle()

    expect(vi.mocked(core.getSettings).mock.calls.length).toBe(reads)
    settings.close()
  })

  it('is ignored by a window that closed', async () => {
    const { settings, feed } = create()
    await settings.start()
    settings.close()

    change(feed, ['app', 'appearance', 'mode'], 'dark')
    await vi.advanceTimersByTimeAsync(0)
    await settle()

    expect(feed.isAborted()).toBe(true)
    expect(settings.rest.read.getSetting(['app', 'appearance', 'mode'])).toBe('light')
  })

  it('does not change anything when the event that opens the stream holds no change', async () => {
    const { settings, feed } = create()
    await settings.start()

    feed.push([])
    await vi.advanceTimersByTimeAsync(0)
    await settle()

    expect(settings.rest.read.getSetting(['app', 'appearance', 'mode'])).toBe('light')
    settings.close()
  })
})
