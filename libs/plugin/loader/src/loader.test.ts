import { describe, expect, it, vi } from 'vitest'
import type { PluginSettings, PluginLifecycle } from '@numen/plugin-sdk'
import { parseManifest } from '@numen/core-client'
import { createMockManifest } from '@numen/core-client/testing'
import { createMockNoticeHost, createMockSlotHost } from '@numen/plugin-sdk/testing'
import type { LoaderHost, PluginParts } from './host'
import { createPluginLoader } from './loader'
import { createSignal } from './loading'
import { createPluginStyles } from './styles'
import { createTestPluginLoader } from './testing/pluginLoader'
import { parseLifecycleHooks, resolveModule } from './module'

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
              slotView: vi.fn(noop),
              reader: vi.fn(noop),
              tabKind: vi.fn(noop),
              command: vi.fn(noop),
              view: vi.fn(noop),
              settingsView: vi.fn(noop),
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

describe('createPluginLoader failures, order and toggles', () => {
  const styles = createPluginStyles()

  function createHost(settings: Record<string, unknown> = {}) {
    const listeners = new Map<string, (value: unknown) => void | Promise<void>>()
    const host = {
      createContext: vi.fn(
        (pluginId: string) =>
          ({ plugin: { identity: { id: pluginId } }, host: {} }) as unknown as PluginParts,
      ),
      disposePlugin: vi.fn(),
      disposeAll: vi.fn(),
      getSetting: vi.fn((id: string, key: string) => settings[`${id}.${key}`]),
      watchSetting: vi.fn(
        (id: string, _key: string, handler: (value: unknown) => void | Promise<void>) => {
          listeners.set(id, handler)
          return {
            dispose: () => {
              listeners.delete(id)
            },
          }
        },
      ),
    } as unknown as LoaderHost
    return { host, listeners }
  }

  it('shows a plugin whose activate throws as failed with its message and reports it', async () => {
    const { host } = createHost()
    const onError = vi.fn()
    const fault = new Error('activate exploded')
    const loader = registerModules(
      createTestPluginLoader({
        host,
        onError,
      }),
      {
        bad: async () => ({
          activate: () => {
            throw fault
          },
        }),
      },
    )

    await loader.start()

    expect(loader.status.isPluginActive('bad')).toBe(false)
    expect(loader.status.getPluginFailure('bad')).toBe('activate exploded')
    expect(loader.status.getFailedPlugins()).toStrictEqual([
      { id: 'bad', error: 'activate exploded' },
    ])
    expect(onError).toHaveBeenCalledWith('bad', fault)
  })

  it('clears the failure when the plugin activates later', async () => {
    const { host } = createHost()
    let shouldFail = true
    const loader = registerModules(
      createTestPluginLoader({
        host,
        onError: vi.fn(),
      }),
      {
        flaky: async () => ({
          activate: () => {
            if (shouldFail) throw new Error('first try')
          },
        }),
      },
    )
    await loader.activation.activatePlugin('flaky')
    shouldFail = false
    await loader.activation.activatePlugin('flaky')

    expect(loader.status.getPluginFailure('flaky')).toBeUndefined()
    expect(loader.status.getFailedPlugins()).toEqual([])
    expect(loader.status.isPluginActive('flaky')).toBe(true)
    expect(await loader.activation.activatePlugin('flaky')).toBe(true)
  })

  it('does not call a failed plugin active when its module cannot be loaded', async () => {
    const { host } = createHost()
    const loader = registerModules(
      createTestPluginLoader({
        host,
        onError: vi.fn(),
      }),
      {
        gone: async () => {
          throw new Error('chunk missing')
        },
      },
    )
    await loader.activation.activatePlugin('gone')
    expect(loader.status.getPluginFailure('gone')).toBe('chunk missing')
  })

  it('activates in the order the modules were registered, one after the other', async () => {
    const { host } = createHost()
    const log: string[] = []
    const make = (id: string) => async () => ({
      activate: async () => {
        log.push(`${id}:start`)
        await new Promise((resolve) => setTimeout(resolve, 10))
        log.push(`${id}:end`)
      },
    })
    const loader = registerModules(createTestPluginLoader({ host }), { a: make('a'), b: make('b') })

    await loader.start()

    expect(log).toStrictEqual(['a:start', 'a:end', 'b:start', 'b:end'])
  })

  it('reads every plugin at once, so a slow one does not delay the reading of the others', async () => {
    const { host } = createHost()
    const read: string[] = []
    const make = (id: string) => async () => {
      read.push(id)
      return { activate: () => undefined }
    }
    const loader = registerModules(createTestPluginLoader({ host }), {
      a: make('a'),
      b: make('b'),
      c: make('c'),
    })

    const started = loader.start()

    await vi.waitFor(() => expect(read).toStrictEqual(['a', 'b', 'c']))
    await started
  })

  it('goes on to the next plugin when one is not read within the wait, and activates it when it is read', async () => {
    vi.useFakeTimers()
    try {
      const { host } = createHost()
      const log: string[] = []
      let finishReading: (module: object) => void = () => undefined
      const slow = () =>
        new Promise<object>((resolve) => {
          finishReading = resolve
        })
      const quick = async () => ({
        activate: () => {
          log.push('quick')
        },
      })
      const loader = registerModules(createTestPluginLoader({ host }), { slow, quick })

      const started = loader.start()
      await vi.advanceTimersByTimeAsync(3_000)
      expect(log).toStrictEqual(['quick'])
      expect(loader.status.isPluginActive('slow')).toBe(false)

      finishReading({
        activate: () => {
          log.push('slow')
        },
      })
      await started
      expect(log).toStrictEqual(['quick', 'slow'])
      expect(loader.status.isPluginActive('slow')).toBe(true)
    } finally {
      vi.useRealTimers()
    }
  })

  it('reports a plugin that cannot be read and still starts the others', async () => {
    const { host } = createHost()
    const log: string[] = []
    const loader = registerModules(createTestPluginLoader({ host }), {
      broken: () => Promise.reject(new Error('chunk missing')),
      fine: async () => ({
        activate: () => {
          log.push('fine')
        },
      }),
    })

    await loader.start()

    expect(loader.status.getPluginFailure('broken')).toBe('chunk missing')
    expect(log).toStrictEqual(['fine'])
  })

  it('activates once when two activations are requested at the same time', async () => {
    const { host } = createHost()
    const activate = vi.fn(async () => {
      await Promise.resolve()
    })
    const loader = registerModules(createTestPluginLoader({ host }), {
      p: async () => ({ activate }),
    })

    await Promise.all([
      loader.activation.activatePlugin('p'),
      loader.activation.activatePlugin('p'),
    ])

    expect(activate).toHaveBeenCalledTimes(1)
  })

  it('starts a plugin on use, and the use settles once the plugin is active', async () => {
    const { host } = createHost()
    const activate = vi.fn()
    const loader = createTestPluginLoader({ host })
    loader.registerPluginModule('p', async () => ({ activate }))
    await loader.start()
    expect(activate).not.toHaveBeenCalled()

    await loader.status.startPlugin('p')

    expect(activate).toHaveBeenCalledOnce()
    expect(loader.status.isPluginActive('p')).toBe(true)
  })

  it('settles a use at once when the plugin is already active', async () => {
    const { host } = createHost()
    const activate = vi.fn()
    const loader = registerModules(createTestPluginLoader({ host }), {
      p: async () => ({ activate }),
    })
    await loader.start()

    await expect(loader.status.startPlugin('p')).resolves.toBeUndefined()
    expect(activate).toHaveBeenCalledOnce()
  })

  it('settles a use of a plugin whose activation failed', async () => {
    const { host } = createHost()
    const loader = createTestPluginLoader({ host, onError: vi.fn() })
    loader.registerPluginModule('p', async () => ({
      activate: () => {
        throw new Error('boom')
      },
    }))
    await loader.start()

    await expect(loader.status.startPlugin('p')).resolves.toBeUndefined()
    expect(loader.status.getPluginFailure('p')).toBe('boom')
  })

  it('settles a use at once for a plugin the window does not list', async () => {
    const { host } = createHost()
    const loader = createTestPluginLoader({ host })
    await loader.start()

    await expect(loader.status.startPlugin('never')).resolves.toBeUndefined()
    expect(loader.status.isPluginActive('never')).toBe(false)
  })

  it('runs a deactivation requested during an activation after it', async () => {
    const { host } = createHost()
    const log: string[] = []
    const loader = registerModules(
      createTestPluginLoader({
        host,
      }),
      {
        p: async () => ({
          activate: async () => {
            await Promise.resolve()
            log.push('activate')
          },
          deactivate: () => {
            log.push('deactivate')
          },
        }),
      },
    )

    await Promise.all([
      loader.activation.activatePlugin('p'),
      loader.activation.deactivatePlugin('p'),
    ])

    expect(log).toStrictEqual(['activate', 'deactivate'])
    expect(loader.status.isPluginActive('p')).toBe(false)
  })

  it('treats a plugin with no enabled setting as enabled', async () => {
    const { host } = createHost()
    const activate = vi.fn()
    const loader = registerModules(createTestPluginLoader({ host }), {
      p: async () => ({ activate }),
    })
    await loader.start()
    expect(activate).toHaveBeenCalledTimes(1)
  })

  it('follows the enabled setting through one subscription per plugin', async () => {
    const { host, listeners } = createHost()
    const loader = registerModules(
      createTestPluginLoader({
        host,
      }),
      { p: async () => ({ activate: () => undefined }) },
    )
    await loader.start()
    await loader.trackPlugins(['p'])

    expect(host.watchSetting).toHaveBeenCalledTimes(1)
    await listeners.get('p')?.(false)
    expect(loader.status.isPluginActive('p')).toBe(false)
    await listeners.get('p')?.(true)
    expect(loader.status.isPluginActive('p')).toBe(true)
  })

  /** A loader whose one plugin, `dyn`, is known only by a manifest with a frontend, and the urls it imports. */
  const createDynamicLoader = () => {
    const { host } = createHost()
    const imports: string[] = []
    const loader = createTestPluginLoader({
      host,
      fetch: (async () =>
        ({
          ok: true,
          text: async () => JSON.stringify({ id: 'dyn', frontend: {} }),
        }) as Response) as unknown as typeof fetch,
      importModule: async (url) => {
        imports.push(url)
        return { activate: () => undefined }
      },
    })
    return { host, imports, loader }
  }

  it('tracks a plugin that is only known by id, and loads it from its manifest on use', async () => {
    const { host, loader } = createDynamicLoader()
    await loader.start()
    await loader.trackPlugins(['dyn'])
    expect(loader.status.isPluginActive('dyn')).toBe(false)

    await loader.status.startPlugin('dyn')

    expect(loader.status.isPluginActive('dyn')).toBe(true)
    expect(host.watchSetting).toHaveBeenCalledTimes(1)
  })

  it('imports a dynamic plugin from its entrypoint url at each activation', async () => {
    const { imports, loader } = createDynamicLoader()
    await loader.activation.activatePlugin('dyn')
    await loader.activation.deactivatePlugin('dyn')
    await loader.activation.activatePlugin('dyn')

    expect(imports).toStrictEqual(['/plugin/dyn/dist/index.js', '/plugin/dyn/dist/index.js'])
  })

  it('neither imports nor fails a plugin whose manifest has no frontend', async () => {
    const { host } = createHost()
    const importModule = vi.fn()
    const loader = createTestPluginLoader({
      host,
      fetch: (async () =>
        ({
          ok: true,
          text: async () => JSON.stringify({ id: 'ocr' }),
        }) as Response) as unknown as typeof fetch,
      importModule,
    })
    await expect(loader.activation.activatePlugin('ocr')).resolves.toBe(false)
    expect(importModule).not.toHaveBeenCalled()
    expect(loader.status.getPluginFailure('ocr')).toBeUndefined()
  })

  it('fails a dynamic plugin whose manifest.json cannot be fetched', async () => {
    const { host } = createHost()
    const loader = createTestPluginLoader({
      host,
      onError: vi.fn(),
      fetch: (async () => ({ ok: false, status: 404 }) as Response) as unknown as typeof fetch,
    })
    await loader.activation.activatePlugin('lost')
    expect(loader.status.getPluginFailure('lost')).toBe(
      'manifest.json of plugin "lost" answered 404',
    )
  })

  it('fails a dynamic plugin whose manifest.json is invalid JSON', async () => {
    const { host } = createHost()
    const loader = createTestPluginLoader({
      host,
      onError: vi.fn(),
      fetch: (async () =>
        ({
          ok: true,
          text: async () => '{invalid',
        }) as Response) as unknown as typeof fetch,
    })
    await loader.activation.activatePlugin('corrupt')
    expect(loader.status.getPluginFailure('corrupt')).toContain(
      'manifest.json of plugin "corrupt" is invalid:',
    )
  })

  it('cleans up styles on activation failure, non-Error throws, and unactivated deactivations', async () => {
    const { host } = createHost()
    const onError = vi.fn()
    const loader = createTestPluginLoader({
      host,
      styles,
      onError,
      fetch: (async () =>
        ({
          ok: true,
          text: async () => JSON.stringify({ id: 'styled.bad', frontend: {} }),
        }) as Response) as unknown as typeof fetch,
      importModule: async () => ({
        activate: () => {
          throw 'string fault'
        },
      }),
    })

    expect(await loader.activation.activatePlugin('styled.bad')).toBe(false)
    expect(styles.getUrl('styled.bad')).toBeUndefined()
    expect(loader.status.getPluginFailure('styled.bad')).toBe(
      'the plugin threw a string, not an Error',
    )

    styles.register('never.active', '/plugin/never.active/dist/styles.css')
    loader.registerPluginManifest('never.active', createMockManifest('never.active'))
    expect(await loader.activation.deactivatePlugin('never.active')).toBe(false)
    expect(styles.getUrl('never.active')).toBeUndefined()
    expect(host.disposePlugin).toHaveBeenCalledWith('never.active')
    await loader.activation.activatePlugin('never.active', { activate: () => undefined })
    expect(host.createContext).toHaveBeenLastCalledWith('never.active', undefined)
  })

  it('handles deactivation errors and plugins without activate or deactivate hooks', async () => {
    const { host } = createHost()
    const onError = vi.fn()
    const deactivateFault = new Error('deactivate boom')
    let manifestFetches = 0
    const loader = createTestPluginLoader({
      host,
      onError,
      fetch: (async (url: string | URL | Request) => {
        if (String(url).endsWith('/manifest.json')) manifestFetches++
        return {
          ok: true,
          text: async () => JSON.stringify({ id: 'dyn.throw', frontend: {} }),
        } as Response
      }) as unknown as typeof fetch,
      importModule: async () => ({
        deactivate: () => {
          throw deactivateFault
        },
      }),
    })

    expect(await loader.activation.activatePlugin('dyn.throw')).toBe(true)
    expect(await loader.activation.deactivatePlugin('dyn.throw')).toBe(true)
    expect(onError).toHaveBeenCalledWith('dyn.throw', deactivateFault)
    expect(loader.status.isPluginActive('dyn.throw')).toBe(false)

    // Re-activating with inline module after deactivation uses undefined manifest because deactivate deleted it
    await loader.activation.activatePlugin('dyn.throw', { activate: () => undefined })
    expect(host.createContext).toHaveBeenLastCalledWith('dyn.throw', undefined)
    await loader.activation.deactivatePlugin('dyn.throw')

    // Re-activating dynamically re-runs loadDynamicModule and passes the newly fetched manifest
    await loader.activation.activatePlugin('dyn.throw')
    expect(manifestFetches).toBe(2)

    // Deactivating a plugin without deactivate hook does not report an error
    loader.registerPluginModule('no.hooks', async () => ({}))
    expect(await loader.activation.activatePlugin('no.hooks')).toBe(true)
    expect(host.createContext).not.toHaveBeenCalledWith('no.hooks', expect.anything())
    expect(await loader.activation.deactivatePlugin('no.hooks')).toBe(true)
    expect(onError).toHaveBeenCalledTimes(1)
  })

  it('handles registerPluginModule and trackPlugins before and after start and close', async () => {
    const { host, listeners } = createHost({
      'disabled.after.enabled': false,
      'disabled.tracked.enabled': false,
    })
    let manifestCount = 0
    const loader = createTestPluginLoader({
      host,
      fetch: (async (url: string | URL | Request) => {
        if (String(url).endsWith('/manifest.json')) manifestCount++
        const isBackendOnly = String(url).includes('backend.only')
        return {
          ok: true,
          text: async () =>
            JSON.stringify(
              isBackendOnly ? { id: 'backend.only' } : { id: 'tracked.one', frontend: {} },
            ),
        } as Response
      }) as unknown as typeof fetch,
      importModule: async () => ({ activate: () => undefined }),
    })

    await loader.trackPlugins(['tracked.one', 'tracked.one', 'backend.only'])
    expect(loader.status.isPluginActive('tracked.one')).toBe(false)
    expect(host.watchSetting).not.toHaveBeenCalled()

    await loader.start()
    expect(loader.status.isPluginActive('tracked.one')).toBe(false)
    await loader.status.startPlugin('tracked.one')
    await loader.status.startPlugin('backend.only')
    expect(loader.status.isPluginActive('tracked.one')).toBe(true)
    expect(loader.status.isPluginActive('backend.only')).toBe(false)
    expect(manifestCount).toBe(2)

    // Deactivating tracked.one and calling trackPlugins(['tracked.one']) again skips already-tracked id
    await loader.activation.deactivatePlugin('tracked.one')
    await loader.trackPlugins(['tracked.one'])
    expect(loader.status.isPluginActive('tracked.one')).toBe(false)

    // Tracking a disabled plugin after start listens to settings without activating it
    await loader.trackPlugins(['disabled.tracked'])
    expect(loader.status.isPluginActive('disabled.tracked')).toBe(false)
    expect(listeners.has('disabled.tracked')).toBe(true)

    let lateActivated = false
    loader.registerPluginModule('late.enabled', async () => ({
      activate: () => {
        lateActivated = true
      },
    }))
    await new Promise((resolve) => setTimeout(resolve, 0))
    expect(lateActivated).toBe(false)
    expect(await loader.activation.isInterface('late.enabled')).toBe(false)
    expect(listeners.has('late.enabled')).toBe(true)
    await loader.status.startPlugin('late.enabled')
    expect(lateActivated).toBe(true)

    let disabledActivated = false
    loader.registerPluginModule('disabled.after', async () => ({
      activate: () => {
        disabledActivated = true
      },
    }))
    await new Promise((resolve) => setTimeout(resolve, 0))
    expect(disabledActivated).toBe(false)
    expect(listeners.has('disabled.after')).toBe(true)

    await loader.trackPlugins(['disabled.after'])
    await loader.close()

    loader.registerPluginModule('after.close.mod', async () => ({}))
    await loader.trackPlugins(['after.close'])
    expect(loader.status.isPluginActive('after.close')).toBe(false)
    expect(listeners.has('after.close')).toBe(false)
    expect(listeners.has('after.close.mod')).toBe(false)
  })

  it('tracks concurrent start runs and deduplicates concurrent startPlugin calls', async () => {
    const { host } = createHost()
    let loadCalls = 0
    let resolveLoad: (() => void) | undefined
    const loader = createTestPluginLoader({ host })
    await loader.start()
    loader.registerPluginModule(
      'concurrent',
      () =>
        new Promise((resolve) => {
          loadCalls++
          resolveLoad = () => resolve({ activate: () => undefined })
        }),
    )
    await new Promise((resolve) => setTimeout(resolve, 0))

    expect(loader.status.isPluginStarting('concurrent')).toBe(false)
    const first = loader.status.startPlugin('concurrent')
    const second = loader.status.startPlugin('concurrent')
    const queued = loader.activation.activatePlugin('concurrent', { activate: () => undefined })
    expect(loader.status.isPluginStarting('concurrent')).toBe(true)

    await new Promise((resolve) => setTimeout(resolve, 0))
    resolveLoad?.()
    await Promise.all([first, second])
    await queued
    expect(loadCalls).toBe(1)
    expect(loader.status.isPluginStarting('concurrent')).toBe(false)
    expect(loader.status.isPluginActive('concurrent')).toBe(true)
  })
})

describe('parseLifecycleHooks and resolveModule', () => {
  it('extracts activate and deactivate from module or default export', () => {
    expect(parseLifecycleHooks(null)).toEqual({})
    expect(parseLifecycleHooks(undefined)).toEqual({})
    expect(parseLifecycleHooks('string')).toEqual({})
    expect(parseLifecycleHooks(42)).toEqual({})

    const activate = () => undefined
    const deactivate = () => undefined
    expect(parseLifecycleHooks({ default: { activate, deactivate } })).toEqual({
      activate,
      deactivate,
    })
    expect(
      parseLifecycleHooks({
        default: { activate: 'not-a-fn', deactivate: 123 },
        activate,
        deactivate,
      }),
    ).toEqual({ activate, deactivate })
    expect(
      parseLifecycleHooks({
        default: null,
        activate: 'not-a-fn',
        deactivate: 'not-a-fn',
      }),
    ).toEqual({ activate: undefined, deactivate: undefined })
  })

  it('resolves candidate modules and loader functions in resolveModule', async () => {
    const ctx = {
      baseUrl: '/plugin',
      fetchFn: vi.fn() as unknown as typeof fetch,
      importFn: vi.fn(),
      styles: createPluginStyles(),
      manifests: new Map(),
      loaders: new Map(),
    }
    const mod = { activate: () => undefined }
    const defaultMod = { default: mod }
    expect(await resolveModule('p', () => Promise.resolve(mod), ctx)).toBe(mod)
    expect(await resolveModule('p', mod, ctx)).toBe(mod)
    expect(await resolveModule('p', defaultMod, ctx)).toBe(defaultMod)

    const fnWithActivate = Object.assign(() => Promise.resolve('called'), {
      activate: () => undefined,
    })
    expect(await resolveModule('p', fnWithActivate, ctx)).toBe(fnWithActivate)
  })
})

describe('createPluginLoader failure state', () => {
  it('keeps the failure of a plugin that never activated when it is deactivated', async () => {
    const host = {
      createContext: vi.fn(
        (pluginId: string) =>
          ({ plugin: { identity: { id: pluginId } }, host: {} }) as unknown as PluginParts,
      ),
      disposePlugin: vi.fn(),
      disposeAll: vi.fn(),
    } as unknown as LoaderHost
    const loader = registerModules(
      createTestPluginLoader({
        host,
        onError: vi.fn(),
      }),
      {
        bad: async () => ({
          activate: () => {
            throw new Error('no start')
          },
        }),
      },
    )
    await loader.activation.activatePlugin('bad')

    await loader.activation.deactivatePlugin('bad')

    expect(loader.status.getPluginFailure('bad')).toBe('no start')
  })
})

describe('createPluginLoader lifecycle edge cases', () => {
  function createSimpleHost(overrides: Partial<LoaderHost> = {}): LoaderHost {
    return {
      createContext: vi.fn(
        (pluginId: string) =>
          ({ plugin: { identity: { id: pluginId } }, host: {} }) as unknown as PluginParts,
      ),
      disposePlugin: vi.fn(),
      disposeAll: vi.fn(),
      ...overrides,
    }
  }

  it('disposes setting subscriptions when closing', async () => {
    const dispose = vi.fn()
    const host = createSimpleHost({
      watchSetting: vi.fn(() => ({ dispose })),
    })
    const loader = registerModules(createTestPluginLoader({ host }), {
      p: async () => ({ activate: () => undefined }),
    })

    await loader.start()
    await loader.close()

    expect(dispose).toHaveBeenCalledTimes(1)
  })

  it('keeps isPluginStarting true across overlapping activations and resets after they finish', async () => {
    const firstFinish = createSignal()
    const secondStarted = createSignal()
    const secondFinish = createSignal()
    const host = createSimpleHost()
    const loader = createTestPluginLoader({ host, onError: vi.fn() })
    await loader.start()

    const first = loader.activation.activatePlugin('overlap', {
      activate: async () => {
        await firstFinish.promise
        throw new Error('first')
      },
    })
    const second = loader.activation.activatePlugin('overlap', {
      activate: async () => {
        secondStarted.settle()
        await secondFinish.promise
      },
    })

    firstFinish.settle()
    await first
    await secondStarted.promise
    expect(loader.status.isPluginStarting('overlap')).toBe(true)

    secondFinish.settle()
    await second
    expect(loader.status.isPluginStarting('overlap')).toBe(false)

    await loader.activation.activatePlugin('overlap', { activate: () => undefined })
    expect(loader.status.isPluginStarting('overlap')).toBe(false)
  })

  it('returns the same promise for concurrent activation.startPlugin calls', async () => {
    const finishLoad = createSignal()
    const host = createSimpleHost()
    const loader = createTestPluginLoader({ host })
    loader.registerPluginModule('dedup', async () => {
      await finishLoad.promise
      return { activate: () => undefined }
    })

    const first = loader.activation.startPlugin('dedup')
    const second = loader.activation.startPlugin('dedup')

    expect(second).toBe(first)
    finishLoad.settle()
    expect(await first).toBe(true)
  })

  it('stops limit and returns false for activatePlugin and deactivatePlugin after close', async () => {
    const host = createSimpleHost()
    const loader = createTestPluginLoader({ host })
    await loader.close()

    const stop = vi.fn()
    const activateResult = await loader.activation.activatePlugin(
      'late',
      { activate: vi.fn() },
      { expired: new Promise<'expired'>(() => undefined), isPassed: () => false, stop },
    )
    const deactivateResult = await loader.activation.deactivatePlugin('late')

    expect(activateResult).toBe(false)
    expect(stop).toHaveBeenCalledTimes(1)
    expect(deactivateResult).toBe(false)
  })

  it('does not activate or fail a tracked plugin when isInterface rejects', async () => {
    const host = createSimpleHost()
    const onError = vi.fn()
    const loader = createTestPluginLoader({
      host,
      onError,
      fetch: vi.fn(async () => {
        throw new Error('network down')
      }) as unknown as typeof fetch,
    })

    await loader.start()
    await loader.trackPlugins(['net.fail'])

    expect(loader.status.isPluginActive('net.fail')).toBe(false)
    expect(loader.status.getPluginFailure('net.fail')).toBeUndefined()
    expect(onError).not.toHaveBeenCalled()
  })

  it('skips already-tracked interface plugins on subsequent trackPlugins calls', async () => {
    const host = createSimpleHost()
    const loader = createTestPluginLoader({
      host,
      fetch: (async () =>
        ({
          ok: true,
          text: async () =>
            JSON.stringify({
              id: 'tracked.ui',
              name: 'Tracked UI',
              version: '1.0.0',
              frontend: {},
              contributes: { slots: [{ slot: 'titleBar', view: 'bar' }] },
            }),
        }) as Response) as unknown as typeof fetch,
      importModule: async () => ({ activate: () => undefined }),
    })

    await loader.start()
    await loader.trackPlugins(['tracked.ui'])
    expect(loader.status.isPluginActive('tracked.ui')).toBe(true)

    await loader.activation.deactivatePlugin('tracked.ui')
    expect(loader.status.isPluginActive('tracked.ui')).toBe(false)

    await loader.trackPlugins(['tracked.ui'])
    expect(loader.status.isPluginActive('tracked.ui')).toBe(false)
  })

  it('settles waitForInterface and unregisters manifest-only stylesheets on close', async () => {
    const host = createSimpleHost()
    const styles = createPluginStyles()
    const loader = createTestPluginLoader({ host, styles })
    loader.registerPluginManifest('styled.only', createMockManifest('styled.only'))
    styles.register('styled.only', '/plugin/styled.only/dist/styles.css')

    let isSettled = false
    const waitPromise = loader.status.waitForInterface().then(() => {
      isSettled = true
    })

    await loader.close()
    await waitPromise

    expect(isSettled).toBe(true)
    expect(styles.getUrl('styled.only')).toBeUndefined()
  })

  it('waits for a pending close before starting or closing a new run, and skips aborted starts', async () => {
    const deactivateStarted = createSignal()
    const finishDeactivate = createSignal()
    let activateCount = 0
    const watchSetting = vi.fn(() => ({ dispose: vi.fn() }))
    const host = createSimpleHost({ watchSetting })
    const loader = registerModules(createTestPluginLoader({ host }), {
      'slow.close': async () => ({
        activate: () => {
          activateCount++
        },
        deactivate: async () => {
          deactivateStarted.settle()
          await finishDeactivate.promise
        },
      }),
    })

    await loader.start()
    expect(activateCount).toBe(1)
    expect(watchSetting).toHaveBeenCalledTimes(1)

    const firstClose = loader.close()
    await deactivateStarted.promise

    const restart = loader.start()
    await Promise.resolve()
    await Promise.resolve()
    expect(watchSetting).toHaveBeenCalledTimes(1)
    expect(activateCount).toBe(1)

    const secondClose = loader.close()
    await Promise.resolve()
    await Promise.resolve()
    expect(host.disposeAll).not.toHaveBeenCalled()

    finishDeactivate.settle()
    await Promise.all([firstClose, restart, secondClose])

    expect(activateCount).toBe(1)
    expect(watchSetting).toHaveBeenCalledTimes(1)
    expect(host.disposeAll).toHaveBeenCalledTimes(2)
  })

  it('creates default status from host.getSetting when status is omitted in createPluginLoader', async () => {
    const onActivate = vi.fn()
    const offActivate = vi.fn()
    const hostWithSettings = createSimpleHost({
      getSetting: vi.fn((id: string, key: string) =>
        id === 'off' && key === 'enabled' ? false : undefined,
      ) as unknown as NonNullable<LoaderHost['getSetting']>,
    })
    const loaderWithSettings = createPluginLoader({
      host: hostWithSettings,
      styles: createPluginStyles(),
    })
    loaderWithSettings.registerPluginModule('on', async () => ({ activate: onActivate }))
    loaderWithSettings.registerPluginManifest('on', createWindowSlotManifest('on'))
    loaderWithSettings.registerPluginModule('off', async () => ({ activate: offActivate }))
    loaderWithSettings.registerPluginManifest('off', createWindowSlotManifest('off'))

    await loaderWithSettings.start()

    expect(onActivate).toHaveBeenCalledTimes(1)
    expect(offActivate).not.toHaveBeenCalled()

    const noSettingsActivate = vi.fn()
    const loaderWithoutGetSetting = createPluginLoader({
      host: createSimpleHost(),
      styles: createPluginStyles(),
    })
    loaderWithoutGetSetting.registerPluginModule('on', async () => ({
      activate: noSettingsActivate,
    }))
    loaderWithoutGetSetting.registerPluginManifest('on', createWindowSlotManifest('on'))

    await loaderWithoutGetSetting.start()

    expect(noSettingsActivate).toHaveBeenCalledTimes(1)
  })
})
