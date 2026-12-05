import { describe, expect, it, vi } from 'vitest'
import { parseManifest } from '@numen/core-client'
import { createMockManifest } from '@numen/core-client/testing'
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
