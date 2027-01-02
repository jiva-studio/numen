/**
 * Every Disposable-returning member of HostServices is tracked in the plugin's subscriptions and
 * released on deactivation.
 */
import { describe, expect, it, vi } from 'vitest'
import { PERMISSION } from '@numen/core-client'
import type { Disposable, HostServices, ProcessHost, SlotHost, TaskHost } from '@numen/plugin-sdk'
import {
  createMockCommandsHost,
  createMockSlotHost,
  createMockVaultsHost,
  createMockWindowHost,
} from '@numen/plugin-sdk/testing'
import { createPluginParts } from './context'
import { createTestContextHost } from '../testing/contextHost'

type DisposableMemberPaths<T> = {
  [K in keyof T]-?: NonNullable<T[K]> extends (...args: never[]) => infer R
    ? R extends Disposable
      ? K & string
      : never
    : NonNullable<T[K]> extends readonly unknown[] | string | number | boolean
      ? never
      : NonNullable<T[K]> extends object
        ? `${K & string}.${DisposableMemberPaths<NonNullable<T[K]>>}`
        : never
}[keyof T]

type SubscriptionPath = DisposableMemberPaths<HostServices>

const ALL_PERMISSIONS = Object.values(PERMISSION)

const SUBSCRIPTIONS: Readonly<Record<SubscriptionPath, (services: HostServices) => Disposable>> = {
  'vault.files.watchDownloads': (s) => s.vault.files!.watchDownloads!(vi.fn()),
  'vault.attachments.watchDownloads': (s) => s.vault.attachments!.watchDownloads!(vi.fn()),
  'vault.buffers.addFlushHandler': (s) => s.vault.buffers!.addFlushHandler(() => Promise.resolve()),
  'vault.vaults.watch': (s) => s.vault.vaults!.watch(vi.fn()),
  'history.watchChanges': (s) => s.history!.watchChanges('01HV', vi.fn()),
  'ui.window.watch': (s) => s.ui.window!.watch(vi.fn()),
  'ui.commands.watch': (s) => s.ui.commands!.watch(vi.fn()),
  'ui.slots.watchEntries': (s) => s.ui.slots.watchEntries('titleBar', vi.fn()),
  'ui.mountView': (s) =>
    s.ui.mountView('note-editor', document.createElement('div'), { path: 'a.md' }),
  'work.tasks.watch': (s) => s.work.tasks!.watch(vi.fn()),
  'work.tasks.watchAll': (s) => s.work.tasks!.watchAll(vi.fn()),
  'work.backgroundTasks.watch': (s) => s.work.backgroundTasks!.watch(vi.fn()),
  'work.processes.watch': (s) => s.work.processes!.watch(vi.fn()),
  'work.logs.watch': (s) => s.work.logs!.watch(vi.fn()),
  'work.connections.onChange': (s) => s.work.connections!.onChange!(vi.fn()),
  'events.onVaultChange': (s) => s.events.onVaultChange(vi.fn()),
  'events.onFileSelect': (s) => s.events.onFileSelect(vi.fn()),
  'editor.onChange': (s) => s.editor!.onChange(vi.fn()),
}

function createTrackingHost() {
  const disposers: ReturnType<typeof vi.fn>[] = []
  const createDisposable = (): Disposable => {
    const dispose = vi.fn()
    disposers.push(dispose)
    return { dispose }
  }

  const files: any = {
    watchDownloads: vi.fn(() => createDisposable()),
  }
  const buffers: any = {
    addFlushHandler: vi.fn(() => createDisposable()),
  }
  const vaults: any = {
    watch: vi.fn(() => createDisposable()),
  }
  const history: any = {
    watchChanges: vi.fn(() => createDisposable()),
  }
  const windowHost: any = {
    watch: vi.fn(() => createDisposable()),
  }
  const commands: any = {
    getIds: vi.fn(() => []),
    watch: vi.fn(() => createDisposable()),
    listItems: vi.fn(() => Promise.resolve([])),
    run: vi.fn(() => Promise.resolve('')),
  }
  const slots: any = {
    getEntries: vi.fn(() => []),
    watchEntries: vi.fn(() => createDisposable()),
  }
  const tasks: TaskHost = {
    watch: vi.fn(() => createDisposable()),
    watchAll: vi.fn(() => createDisposable()),
  }
  const backgroundTasks: any = {
    watch: vi.fn(() => createDisposable()),
  }
  const processes: ProcessHost = {
    watch: vi.fn(() => createDisposable()),
  }
  const logs: any = {
    watch: vi.fn(() => createDisposable()),
  }
  const connections: any = {
    call: vi.fn(),
    onChange: vi.fn(() => createDisposable()),
  }

  const host = createTestContextHost({
    vault: {
      getFiles: () => files,
      getAttachments: () => files,
      getBuffers: () => buffers,
      getVaults: () => vaults,
      getHistory: () => history,
    },
    window: {
      getWindow: () => windowHost,
      getCommands: () => commands,
    },
    ui: { getSlots: () => slots },
    work: {
      getTasks: () => tasks,
      getBackgroundTasks: () => backgroundTasks,
      getProcesses: () => processes,
      getLogs: () => logs,
      getConnections: () => connections,
    },
    events: {
      onVaultChange: vi.fn(() => createDisposable()),
      onFileSelect: vi.fn(() => createDisposable()),
    },
    views: {
      editorExtensions: {
        get: () => [],
        onChange: vi.fn(() => createDisposable()),
        fail: () => undefined,
      },
      mountView: vi.fn(() => ({ focus: vi.fn(), ...createDisposable() })),
    },
  })

  return { host, disposers }
}

function createParts(host: ReturnType<typeof createTestContextHost>) {
  return createPluginParts('md.numen.sample', host, {
    id: 'md.numen.sample',
    name: 'Sample',
    version: '1.0.0',
    permissions: ALL_PERMISSIONS,
  })
}

describe('host service subscriptions', () => {
  it.each(Object.entries(SUBSCRIPTIONS) as [SubscriptionPath, (s: HostServices) => Disposable][])(
    'releases %s on deactivation',
    (_path, subscribe) => {
      const { host, disposers } = createTrackingHost()
      const parts = createParts(host)

      subscribe(parts.host)

      expect(disposers).toHaveLength(1)
      expect(parts.plugin.identity.subscriptions).toHaveLength(1)
      expect(disposers[0]).not.toHaveBeenCalled()

      parts.subscriptions.disposeAll()

      expect(disposers[0]).toHaveBeenCalledOnce()
      expect(parts.plugin.identity.subscriptions).toHaveLength(0)
    },
  )

  it.each(Object.entries(SUBSCRIPTIONS) as [SubscriptionPath, (s: HostServices) => Disposable][])(
    'untracks %s when disposed by the plugin before deactivation',
    (_path, subscribe) => {
      const { host, disposers } = createTrackingHost()
      const parts = createParts(host)

      const subscription = subscribe(parts.host)
      subscription.dispose()
      parts.subscriptions.disposeAll()

      expect(disposers[0]).toHaveBeenCalledOnce()
      expect(parts.plugin.identity.subscriptions).toHaveLength(0)
    },
  )

  it('stops delivering callbacks from the five watch subscriptions after deactivation', () => {
    const downloadWatchers = new Set<(paths: readonly string[]) => void>()
    const files: any = {
      watchDownloads: (handler: (paths: readonly string[]) => void): Disposable => {
        downloadWatchers.add(handler)
        return { dispose: () => downloadWatchers.delete(handler) }
      },
    }
    const vaults = createMockVaultsHost()
    const windowHost = createMockWindowHost()
    const commands = createMockCommandsHost()
    const slots = createMockSlotHost()

    const parts = createParts(
      createTestContextHost({
        vault: { getFiles: () => files, getVaults: () => vaults },
        window: { getWindow: () => windowHost, getCommands: () => commands },
        ui: { getSlots: () => slots },
      }),
    )

    const onDownloads = vi.fn()
    const onVaults = vi.fn()
    const onWindow = vi.fn()
    const onCommands = vi.fn()
    const onSlots = vi.fn()

    parts.host.vault.files!.watchDownloads!(onDownloads)
    parts.host.vault.vaults!.watch(onVaults)
    parts.host.ui.window!.watch(onWindow)
    parts.host.ui.commands!.watch(onCommands)
    parts.host.ui.slots.watchEntries('titleBar', onSlots)

    onDownloads.mockClear()
    onVaults.mockClear()
    onWindow.mockClear()
    onCommands.mockClear()
    onSlots.mockClear()

    parts.subscriptions.disposeAll()

    for (const watcher of downloadWatchers) watcher(['Notes/a.md'])
    vaults.setState({ vaults: [{ id: 'v1', name: 'Main' }], current: { id: 'v1', name: 'Main' } })
    windowHost.setState({ isMaximized: true, isFullscreen: false })
    commands.setIds(['app:vault.create'])
    slots.setEntries('titleBar', [{ kind: 'separator', key: 'sep-1' }])

    expect(downloadWatchers.size).toBe(0)
    expect(onDownloads).not.toHaveBeenCalled()
    expect(onVaults).not.toHaveBeenCalled()
    expect(onWindow).not.toHaveBeenCalled()
    expect(onCommands).not.toHaveBeenCalled()
    expect(onSlots).not.toHaveBeenCalled()
  })

  it('keeps vault.files.watchDownloads undefined when the host does not provide it', () => {
    const files: any = { list: vi.fn(() => Promise.resolve([])) }
    const parts = createParts(createTestContextHost({ vault: { getFiles: () => files } }))

    expect(parts.host.vault.files?.watchDownloads).toBeUndefined()
  })

  it('forwards slot, handler, and target to slots.watchEntries', () => {
    const watchEntries = vi.fn(() => ({ dispose: vi.fn() }))
    const slots: SlotHost = { getEntries: () => [], watchEntries }
    const parts = createParts(createTestContextHost({ ui: { getSlots: () => slots } }))
    const handler = vi.fn()
    const target = { path: 'a.md', title: 'A', isFolder: false, others: [], tab: '' }

    parts.host.ui.slots.watchEntries('titleBar', handler, target)

    expect(watchEntries).toHaveBeenCalledWith('titleBar', handler, target)
  })
})
