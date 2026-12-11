/** Review 1687: what a start cancelled at 30_000 registers after the cancel. */
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { PluginContext } from '@numen/plugin-sdk'
import type { Manifest } from '@numen/core-client'
import { createSignal } from './loading'
import { createTestPluginLoader } from './testing/pluginLoader'
import { createTestPluginHost, type TestHostDeps } from './testing/hostDeps'

const PLUGIN = 'org.example.ledger'
const MANIFEST = {
  id: PLUGIN,
  name: 'Ledger bar',
  version: '1.0.0',
  contributes: { slots: [{ slot: 'titleBar', placed: { case: 'view', value: 'bar' } }] },
} as unknown as Manifest

function createWindow(activate: (context: PluginContext) => Promise<void>) {
  const deps: TestHostDeps = {
    target: 'desktop.editor',
    registerKind: vi.fn(() => vi.fn()),
    registerExtensionReader: vi.fn(() => vi.fn()),
    openTab: vi.fn(async () => 'tab-1'),
    getCommandDeclarations: () => [],
    hasPluginFrontend: () => true,
    hasPluginBackend: () => false,
  }
  const host = createTestPluginHost(deps)
  const loader = createTestPluginLoader({ host: host.lifecycle, onError: vi.fn() })
  loader.registerPluginManifest(PLUGIN, MANIFEST)
  loader.registerPluginModule(PLUGIN, async () => ({ activate }))
  return { host, loader }
}

afterEach(() => vi.useRealTimers())

describe('a start cancelled at 30 s', () => {
  it('draws no title bar view it registers after the cancel', async () => {
    vi.useFakeTimers()
    const finish = createSignal()
    const { host, loader } = createWindow(async (context) => {
      await finish.promise
      context.register.addSlotView({ id: 'bar', component: {} })
    })
    const bar = host.slotViews.getSlotView('titleBar')

    const started = loader.start()
    await vi.advanceTimersByTimeAsync(30_000 + 100)
    await started
    finish.settle()
    await vi.advanceTimersByTimeAsync(0)

    expect(loader.status.getPluginFailure(PLUGIN)).toBe('the plugin did not start within 30 s')
    expect(loader.status.isPluginActive(PLUGIN)).toBe(false)
    expect(bar.value).toBeNull()
  })

  it('draws no title bar view once the plugin is turned off after a newer start', async () => {
    vi.useFakeTimers()
    const finishFirst = createSignal()
    let starts = 0
    const { host, loader } = createWindow(async (context) => {
      starts += 1
      if (starts === 1) {
        await finishFirst.promise
      }
      context.register.addSlotView({ id: 'bar', component: {} })
    })
    const bar = host.slotViews.getSlotView('titleBar')
    const started = loader.start()
    await vi.advanceTimersByTimeAsync(30_000 + 100)
    await started
    expect(await loader.activation.activatePlugin(PLUGIN)).toBe(true)
    finishFirst.settle()
    await vi.advanceTimersByTimeAsync(0)

    await loader.activation.deactivatePlugin(PLUGIN)

    expect(loader.status.isPluginActive(PLUGIN)).toBe(false)
    expect(bar.value).toBeNull()
  })
})

describe('a start cancelled at 30 s that ends while a newer start runs', () => {
  it('reports no command of the newer start as missing', async () => {
    vi.useFakeTimers()
    const finishFirst = createSignal()
    const finishSecond = createSignal()
    const reportCommandIssue = vi.fn()
    const host = createTestPluginHost({
      target: 'desktop.editor',
      registerKind: vi.fn(() => vi.fn()),
      registerExtensionReader: vi.fn(() => vi.fn()),
      openTab: vi.fn(async () => 'tab-1'),
      getCommandDeclarations: () => [
        { pluginId: PLUGIN, id: 'ledger.open', title: 'Open ledger' },
        { pluginId: PLUGIN, id: 'ledger.close', title: 'Close ledger' },
      ],
      hasPluginFrontend: () => true,
      hasPluginBackend: () => false,
      reportCommandIssue,
    })
    const loader = createTestPluginLoader({ host: host.lifecycle, onError: vi.fn() })
    let starts = 0
    loader.registerPluginModule(PLUGIN, async () => ({
      activate: async (context: PluginContext) => {
        starts += 1
        if (starts === 1) {
          await finishFirst.promise
          return
        }
        context.register.addCommand({ id: 'ledger.open', handler: () => undefined })
        await finishSecond.promise
        context.register.addCommand({ id: 'ledger.close', handler: () => undefined })
      },
    }))
    await loader.start()
    const started = loader.status.startPlugin(PLUGIN)
    await vi.advanceTimersByTimeAsync(30_000 + 100)
    await started
    const retry = loader.activation.activatePlugin(PLUGIN)

    await vi.advanceTimersByTimeAsync(0)
    finishFirst.settle()
    await vi.advanceTimersByTimeAsync(0)
    host.commands.getPaletteCommands()
    finishSecond.settle()
    await retry

    expect(reportCommandIssue).not.toHaveBeenCalled()
  })
})
