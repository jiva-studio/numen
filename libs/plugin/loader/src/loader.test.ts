import { describe, expect, it, vi } from 'vitest'
import type { PluginSettings, PluginLifecycle } from '@numen/plugin-sdk'
import { parseManifest } from '@numen/core-client'
import { createMockManifest } from '@numen/core-client/testing'
import { createMockNoticeHost, createMockSlotHost } from '@numen/plugin-sdk/testing'
import type { LoaderHost, PluginParts } from './host'
import { createPluginStyles } from './styles'
import { createTestPluginLoader } from './testing/pluginLoader'

function createWindowSlotManifest(id: string) {
  const parsed = parseManifest(
    JSON.stringify({
      id,
      name: id,
      version: '1.0.0',
      contributes: { slots: [{ slot: 'titleBar', view: 'bar' }] },
    }),
  )
  if (!parsed.ok) throw new Error(parsed.error)
  return parsed.value
}

function registerModules(
  loader: ReturnType<typeof createTestPluginLoader>,
  modules: Record<string, () => Promise<object>>,
) {
  for (const [id, load] of Object.entries(modules)) {
    loader.registerPluginModule(id, load)
    loader.registerPluginManifest(id, createWindowSlotManifest(id))
  }
  return loader
}

describe('createPluginLoader', () => {
  function createMockHost(): LoaderHost & {
    triggerSettingChange: (pluginId: string, key: string, value: unknown) => Promise<void>
    settings: Map<string, unknown>
  } {
    const contexts = new Map<string, PluginParts>()
    const settings = new Map<string, unknown>()
    const settingListeners = new Map<string, Set<(val: unknown) => void | Promise<void>>>()

    const getSetting: NonNullable<LoaderHost['getSetting']> = vi.fn(
      (pluginId: string, key: string) => settings.get(`${pluginId}.${key}`),
    ) as unknown as NonNullable<LoaderHost['getSetting']>
    const watchSetting = vi.fn(
      (pluginId: string, key: string, handler: (val: unknown) => void | Promise<void>) => {
        const compositeKey = `${pluginId}.${key}`
        let activeSet = settingListeners.get(compositeKey)
        if (!activeSet) {
          activeSet = new Set()
          settingListeners.set(compositeKey, activeSet)
        }
        activeSet.add(handler)
        return {
          dispose: () => {
            activeSet?.delete(handler)
          },
        }
      },
    )

    const triggerSettingChange = async (pluginId: string, key: string, value: unknown) => {
      settings.set(`${pluginId}.${key}`, value)
      const listeners = settingListeners.get(`${pluginId}.${key}`)
      if (listeners) {
        for (const handler of [...listeners]) await handler(value)
      }
    }

    return {
      registerManifest: vi.fn(),
      createContext: vi.fn((pluginId: string, _manifest?: unknown) => {
        const noop = () => ({ dispose: vi.fn() })
        const parts: PluginParts = {
          plugin: {
            identity: {
              id: pluginId,
              target: 'desktop.test',
              subscriptions: [],
              legal: [],
              app: { name: 'numen', version: '0.0.0-test', build: 1, platform: 'linux' },
              openExternal: vi.fn(async () => ({ ok: true as const, value: null })),
            },
            register: {
              addSlotView: vi.fn(noop),
              addReader: vi.fn(noop),
              addTabKind: vi.fn(noop),
              addCommand: vi.fn(noop),
              addView: vi.fn(noop),
              addSettingsView: vi.fn(noop),
            },
            settings: {
              get: vi.fn((key: string) =>
                getSetting(pluginId, key),
              ) as unknown as PluginSettings['get'],
              onChange: vi.fn((key: string, handler: (val: unknown) => void) =>
                watchSetting(pluginId, key, handler),
              ),
              getEditor: vi.fn(() => undefined),
              onEditorChange: vi.fn(() => ({ dispose: vi.fn() })),
            },
            licenses: {
              has: vi.fn(() => false),
              getKey: vi.fn(() => undefined),
              onChange: vi.fn(noop),
            },
          },
          host: {
            events: {
              onVaultChange: vi.fn(noop),
              onFileSelect: vi.fn(noop),
              emitVaultChange: vi.fn(),
              emitFileSelect: vi.fn(),
            },
            tabs: { open: vi.fn(), navigate: vi.fn(), close: vi.fn() },
            vault: {},
            ui: {
              slots: createMockSlotHost(),
              notices: createMockNoticeHost(),
              mountView: vi.fn(() => ({ focus: vi.fn(), dispose: vi.fn() })),
            },
            work: {},
          },
        }
        contexts.set(pluginId, parts)
        return parts
      }),
      getSetting,
      watchSetting,
      disposePlugin: vi.fn(),
      disposeAll: vi.fn(),
      triggerSettingChange,
      settings,
    }
  }

  const frontendManifestFetch = (async () =>
    ({
      ok: true,
      text: async () => JSON.stringify({ id: 'x', frontend: {} }),
    }) as Response) as unknown as typeof fetch

  const styles = createPluginStyles()

  function createTestLoader(
    host: LoaderHost,
    extra: Partial<Omit<Parameters<typeof createTestPluginLoader>[0], 'host'>> = {},
  ) {
    return createTestPluginLoader({ host, styles, ...extra })
  }

  it('activates and deactivates plugins with lifecycle hooks', async () => {
    const host = createMockHost()
    const loader = createTestLoader(host)

    let activated = false
    let deactivated = false

    const mockPluginModule: PluginLifecycle = {
      activate: async (ctx) => {
        expect(ctx.identity.id).toBe('sample.plugin')
        activated = true
      },
      deactivate: async () => {
        deactivated = true
      },
    }

    loader.registerPluginModule('sample.plugin', async () => mockPluginModule)

    expect(loader.status.isPluginActive('sample.plugin')).toBe(false)

    const success = await loader.activation.activatePlugin('sample.plugin')
    expect(success).toBe(true)
    expect(activated).toBe(true)
    expect(loader.status.isPluginActive('sample.plugin')).toBe(true)
    expect(loader.status.getActivePluginIds()).toContain('sample.plugin')

    const deactivatedSuccess = await loader.activation.deactivatePlugin('sample.plugin')
    expect(deactivatedSuccess).toBe(true)
    expect(deactivated).toBe(true)
    expect(loader.status.isPluginActive('sample.plugin')).toBe(false)
    expect(host.disposePlugin).toHaveBeenCalledWith('sample.plugin')
  })

  it('handles start and close cycles', async () => {
    const host = createMockHost()
    const loader = createTestLoader(host)

    let activatedCount = 0
    loader.registerPluginModule('p1', async () => ({
      activate: () => {
        activatedCount++
      },
    }))

    await loader.start()
    expect(activatedCount).toBe(0)
    await loader.status.startPlugin('p1')
    expect(activatedCount).toBe(1)
    expect(loader.status.isPluginActive('p1')).toBe(true)

    await loader.close()
    expect(loader.status.isPluginActive('p1')).toBe(false)
    expect(host.disposeAll).toHaveBeenCalled()

    await host.triggerSettingChange('p1', 'enabled', true)
    expect(loader.status.isPluginActive('p1')).toBe(false)

    await loader.start()
    await loader.status.startPlugin('p1')
    expect(activatedCount).toBe(2)
    await host.triggerSettingChange('p1', 'enabled', false)
    expect(loader.status.isPluginActive('p1')).toBe(false)
  })

  it('does not activate disabled plugins on start or on use', async () => {
    const host = createMockHost()
    host.settings.set('disabled.plugin.enabled', false)
    const loader = createTestLoader(host)

    let activated = false
    loader.registerPluginModule('disabled.plugin', async () => ({
      activate: () => {
        activated = true
      },
    }))

    await loader.start()
    await loader.status.startPlugin('disabled.plugin')
    expect(activated).toBe(false)
    expect(loader.status.isPluginActive('disabled.plugin')).toBe(false)
  })

  it('deactivates and reactivates plugins when enabled setting is toggled', async () => {
    const host = createMockHost()
    const loader = createTestLoader(host)

    let activated = false
    let deactivated = false

    loader.registerPluginModule('toggleable.plugin', async () => ({
      activate: () => {
        activated = true
      },
      deactivate: () => {
        deactivated = true
      },
    }))

    await loader.start()
    await loader.status.startPlugin('toggleable.plugin')
    expect(activated).toBe(true)
    expect(loader.status.isPluginActive('toggleable.plugin')).toBe(true)

    // Toggle enabled -> false in settings
    await host.triggerSettingChange('toggleable.plugin', 'enabled', false)

    expect(deactivated).toBe(true)
    expect(loader.status.isPluginActive('toggleable.plugin')).toBe(false)
    expect(host.disposePlugin).toHaveBeenCalledWith('toggleable.plugin')

    // Toggle enabled -> true in settings
    activated = false
    await host.triggerSettingChange('toggleable.plugin', 'enabled', true)

    expect(activated).toBe(true)
    expect(loader.status.isPluginActive('toggleable.plugin')).toBe(true)
  })

  it('loads plugin dynamically via manifest URL and mounts/unmounts stylesheet', async () => {
    const host = createMockHost()
    let dynamicImportCalledWith = ''
    let manifestFetchedUrl = ''

    let activated = false
    let deactivated = false

    const mockFetch = vi.fn(async (url: string | URL | Request) => {
      if (String(url).endsWith('manifest.json')) manifestFetchedUrl = String(url)
      return {
        ok: true,
        text: async () =>
          JSON.stringify({
            id: 'dynamic.sample',
            name: 'Dynamic Sample',
            frontend: {},
          }),
      } as Response
    })

    const mockDynamicImport = vi.fn(async (url: string) => {
      dynamicImportCalledWith = url
      return {
        activate: () => {
          activated = true
        },
        deactivate: () => {
          deactivated = true
        },
      }
    })

    const loader = createTestLoader(host, {
      fetch: mockFetch as unknown as typeof fetch,
      importModule: mockDynamicImport,
    })

    const success = await loader.activation.activatePlugin('dynamic.sample')
    expect(success).toBe(true)
    expect(activated).toBe(true)
    expect(manifestFetchedUrl).toBe('/plugin/dynamic.sample/manifest.json')
    expect(dynamicImportCalledWith).toBe('/plugin/dynamic.sample/dist/index.js')

    expect(document.head.querySelector('link[data-plugin-id="dynamic.sample"]')).toBeNull()
    expect(document.querySelector('link[data-plugin-id="dynamic.sample"]')).toBeNull()
    expect(styles.getUrl('dynamic.sample')).toBe('/plugin/dynamic.sample/dist/styles.css')
    expect(host.createContext).toHaveBeenCalledWith(
      'dynamic.sample',
      expect.objectContaining({ id: 'dynamic.sample' }),
    )

    const deactivateSuccess = await loader.activation.deactivatePlugin('dynamic.sample')
    expect(deactivateSuccess).toBe(true)
    expect(deactivated).toBe(true)

    expect(styles.getUrl('dynamic.sample')).toBeUndefined()
    expect(document.head.querySelector('link[data-plugin-id="dynamic.sample"]')).toBeNull()
  })

  it('handles dynamic load failures gracefully without throwing', async () => {
    const host = createMockHost()
    const mockDynamicImport = vi.fn(async () => {
      throw new Error('Network failure or invalid bundle')
    })

    const loader = createTestLoader(host, {
      fetch: frontendManifestFetch,
      importModule: mockDynamicImport,
    })

    const success = await loader.activation.activatePlugin('failing.plugin')
    expect(success).toBe(false)
    expect(loader.status.isPluginActive('failing.plugin')).toBe(false)
    expect(host.disposePlugin).toHaveBeenCalledWith('failing.plugin')
  })

  it('handles activation throws gracefully and cleans up', async () => {
    const host = createMockHost()
    const mockDynamicImport = vi.fn(async () => ({
      activate: () => {
        throw new Error('Activation error in plugin code')
      },
    }))

    const loader = createTestLoader(host, {
      fetch: frontendManifestFetch,
      importModule: mockDynamicImport,
    })

    const success = await loader.activation.activatePlugin('throwing.plugin')
    expect(success).toBe(false)
    expect(loader.status.isPluginActive('throwing.plugin')).toBe(false)
    expect(host.disposePlugin).toHaveBeenCalledWith('throwing.plugin')
  })
})

describe('createPluginLoader catalog manifests', () => {
  it('passes the registered manifest to the context of a plugin', async () => {
    const createContext = vi.fn(
      (pluginId: string) =>
        ({ plugin: { identity: { id: pluginId } }, host: {} }) as unknown as PluginParts,
    )
    const host = {
      createContext,
      disposePlugin: vi.fn(),
      disposeAll: vi.fn(),
    } as unknown as LoaderHost
    const manifest = createMockManifest('cat.plugin', {
      name: 'Cat',
      version: '1',
      permissions: ['vault:read'],
    })
    const loader = registerModules(createTestPluginLoader({ host }), {
      'cat.plugin': async () => ({ activate: () => undefined }),
    })
    loader.registerPluginManifest('cat.plugin', manifest)
    await loader.start()
    await loader.status.startPlugin('cat.plugin')
    expect(createContext).toHaveBeenCalledWith('cat.plugin', manifest)
  })
})
