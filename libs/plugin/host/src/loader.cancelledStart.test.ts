/** What a start cancelled at the limit registers through the host services. The plugin is invented. */
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Disposable, HostServices, PluginContext } from '@numen/plugin-sdk'
import type { LoaderHost, PluginParts } from './host'
import { createSignal } from './loading'
import { createTestPluginLoader } from './testing/pluginLoader'

const HARBOR = 'org.example.harbor'

afterEach(() => {
  vi.useRealTimers()
})

function createRecordingParts(handed: Map<string, Disposable>): PluginParts {
  const hand = (name: string) => () => {
    const one = { dispose: vi.fn() }
    handed.set(name, one)
    return one
  }
  const parts: any = {
    plugin: { identity: { id: HARBOR, subscriptions: [] } },
    host: {
      vault: {
        vaults: { watch: hand('vaults.watch') },
        buffers: { track: hand('buffers.track'), addFlushHandler: hand('buffers.addFlushHandler') },
      },
      ui: {
        commands: { getIds: () => [], watch: hand('commands.watch'), run: vi.fn() },
        window: { watch: hand('window.watch') },
        mountView: () => ({ focus: vi.fn(), ...hand('mountView')() }),
      },
    },
  }
  return parts as PluginParts
}

describe('a start cancelled at the limit', () => {
  it('takes back what it registered through the host services, before and after the limit', async () => {
    vi.useFakeTimers()
    const finish = createSignal()
    const handed = new Map<string, Disposable>()
    const pushed = { dispose: vi.fn() }
    const host = {
      createContext: () => createRecordingParts(handed),
      disposePlugin: vi.fn<(pluginId: string) => void>(),
      disposeAll: vi.fn(),
      getSetting: <T>() => undefined as T,
    } satisfies LoaderHost
    const loader = createTestPluginLoader({ host })
    loader.registerPluginModule(HARBOR, async () => ({
      activate: async (plugin: PluginContext, services: HostServices) => {
        const bufferStub: any = {}
        const hostElement: any = {}
        services.ui.commands?.watch(() => undefined)
        services.vault.buffers?.track(bufferStub)
        await finish.promise
        services.vault.vaults?.watch(() => undefined)
        services.ui.window?.watch(() => undefined)
        services.vault.buffers?.addFlushHandler(async () => undefined)
        services.ui.mountView('note-editor', hostElement, { path: 'a.md' })
        plugin.identity.subscriptions.push(pushed)
      },
    }))

    await loader.start()
    const started = loader.status.startPlugin(HARBOR)
    await vi.advanceTimersByTimeAsync(30_000 + 100)
    await started
    finish.settle()
    await vi.advanceTimersByTimeAsync(0)

    expect(loader.status.getPluginFailure(HARBOR)).toBe('the plugin did not start within 30 s')
    expect(
      [...handed]
        .filter(([, one]) => vi.mocked(one.dispose).mock.calls.length !== 1)
        .map(([name]) => name),
    ).toStrictEqual([])
    expect([...handed.keys()].sort()).toStrictEqual([
      'buffers.addFlushHandler',
      'buffers.track',
      'commands.watch',
      'mountView',
      'vaults.watch',
      'window.watch',
    ])
    expect(pushed.dispose).toHaveBeenCalledTimes(1)
  })
})

describe('closing a loader during activation', () => {
  it('releases registrations and deactivates the plugin while new starts stay closed', async () => {
    const began = createSignal()
    const finish = createSignal()
    const deactivate = vi.fn()
    const lateActivate = vi.fn()
    const registration = { dispose: vi.fn() }
    const subscriptions: Disposable[] = []
    const host = {
      createContext: (): PluginParts => {
        const parts: any = { plugin: { identity: { subscriptions } }, host: {} }
        return parts
      },
      disposePlugin: vi.fn(() => subscriptions.splice(0).forEach((one) => one.dispose())),
      disposeAll: vi.fn(),
    }
    const loader = createTestPluginLoader({ host })
    const starting = loader.activation.activatePlugin(HARBOR, {
      activate: async (plugin: PluginContext) => {
        began.settle()
        await finish.promise
        plugin.identity.subscriptions.push(registration)
      },
      deactivate,
    })
    await began.promise
    const closing = loader.close()
    const late = loader.activation.activatePlugin('org.example.late', { activate: lateActivate })
    finish.settle()
    await Promise.all([closing, starting, late])

    expect(loader.status.getActivePluginIds()).toEqual([])
    expect(deactivate).toHaveBeenCalledTimes(1)
    expect(registration.dispose).toHaveBeenCalledTimes(1)
    expect(lateActivate).not.toHaveBeenCalled()
  })
})
