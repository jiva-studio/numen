import { describe, expect, it, vi } from 'vitest'
import { parseManifest } from '@numen/core-client'
import { createMockManifest } from '@numen/core-client/testing'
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
