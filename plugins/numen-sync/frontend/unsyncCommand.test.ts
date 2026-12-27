import { afterEach, describe, expect, it, vi } from 'vitest'
import { ReportedError } from '@numen/plugin-sdk'
import {
  createMockDialogHost,
  createMockHostServices,
  createMockPluginContext,
} from '@numen/plugin-sdk/testing'
import { activate } from './index'
import type { ReceivedSharesClient } from './shares/api/shares'
import type { Vault, VaultsClient } from './vaults/api/vaults'
import EndSyncDialog from './vaults/ui/EndSyncDialog.vue'
import { NO_TRANSFER } from './testing/vaultFixture'
import { registerUnsync } from './ui/unsyncCommand'
import { WORDS } from './words'

const WORK = { id: 'v1', name: 'Work' }

const createVault = (patch: Partial<Vault> = {}): Vault => ({
  ...WORK,
  path: '/Work',
  state: 'connected',
  lastSyncedAt: '',
  conflictCount: 0,
  remoteId: '',
  ...NO_TRANSFER,
  problem: '',
  ...patch,
})

type TestHost = ReturnType<typeof createMockHostServices>

const createHost = (current: typeof WORK | null = WORK) => {
  const dialogs = createMockDialogHost()
  const host = createMockHostServices({ dialogs })
  host.vault.vaults.setState({ vaults: current === null ? [] : [current], current })
  const showNotice = vi.spyOn(host.ui.notices, 'show')
  return { host, dialogs, showNotice }
}

const createClients = (vaults: readonly Vault[]) => ({
  vaults: {
    listVaults: vi.fn<VaultsClient['listVaults']>(() => Promise.resolve({ vaults })),
    listRemoteVaults: vi.fn<VaultsClient['listRemoteVaults']>(),
    getConnectPreview: vi.fn<VaultsClient['getConnectPreview']>(),
    connectVault: vi.fn<VaultsClient['connectVault']>(),
    resolveDeletions: vi.fn<VaultsClient['resolveDeletions']>(),
    getStatus: vi.fn<VaultsClient['getStatus']>(),
    stopSyncingVault: vi.fn<VaultsClient['stopSyncingVault']>(() => Promise.resolve()),
    deleteCloudVault: vi.fn<VaultsClient['deleteCloudVault']>(),
  },
  shareInbox: {
    listReceived: vi.fn<ReceivedSharesClient['listReceived']>(),
    leaveShare: vi.fn<ReceivedSharesClient['leaveShare']>(() => Promise.resolve()),
  },
})

const runCommand = async (host: TestHost, clients: ReturnType<typeof createClients>) => {
  const context = createMockPluginContext({ pluginId: 'md.numen.sync' })
  const onEnded = vi.fn()
  registerUnsync(context, host, clients, onEnded)
  await context
    .getRegisteredCommands()
    .at(0)
    ?.handler({ path: '' } as never)
  context.dispose()
  return { onEnded }
}

const confirm = (dialogs: ReturnType<typeof createMockDialogHost>, deleteCloudCopy: boolean) => {
  const props = dialogs.getOpened().at(0)?.props
  ;(props?.['onConfirm'] as (deleteCloudCopy: boolean) => void)(deleteCloudCopy)
}

describe('the command "Stop syncing this vault"', () => {
  it('asks before it stops a synced vault, and stops it on the answer', async () => {
    const { host, dialogs } = createHost()
    const clients = createClients([createVault()])

    const { onEnded } = await runCommand(host, clients)

    expect(dialogs.getOpened().at(0)?.component).toBe(EndSyncDialog)
    expect(dialogs.getOpened().at(0)?.props).toMatchObject({ kind: 'stop', name: 'Work' })
    expect(clients.vaults.stopSyncingVault).not.toHaveBeenCalled()

    confirm(dialogs, true)

    await vi.waitFor(() => expect(onEnded).toHaveBeenCalledOnce())
    expect(clients.vaults.stopSyncingVault).toHaveBeenCalledExactlyOnceWith({
      vaultId: 'v1',
      deleteCloudCopy: true,
    })
    expect(dialogs.getOpened()).toHaveLength(0)
  })

  it('stops nothing when the question is cancelled', async () => {
    const { host, dialogs } = createHost()
    const clients = createClients([createVault()])
    await runCommand(host, clients)

    ;(dialogs.getOpened().at(0)?.props?.['onCancel'] as () => void)()

    expect(clients.vaults.stopSyncingVault).not.toHaveBeenCalled()
    expect(dialogs.getOpened()).toHaveLength(0)
  })

  it('asks to leave the received folder the window shows and leaves it on the answer', async () => {
    const { host, dialogs } = createHost({ id: 'v2', name: 'Notes' })
    const clients = createClients([
      createVault({ id: 'v1', name: 'Other' }),
      createVault({ id: 'v2', name: 'Notes', state: 'received' }),
    ])
    await runCommand(host, clients)

    expect(dialogs.getOpened().at(0)?.props).toMatchObject({ kind: 'leave', name: 'Notes' })
    confirm(dialogs, false)

    await vi.waitFor(() =>
      expect(clients.shareInbox.leaveShare).toHaveBeenCalledExactlyOnceWith({ vaultId: 'v2' }),
    )
    expect(clients.vaults.stopSyncingVault).not.toHaveBeenCalled()
  })

  it.each([
    ['does not sync', WORK, [createVault({ state: 'notConnected' })]],
    ['is not in the list', { id: 'missing', name: 'Missing' }, [createVault()]],
    ['is not open', null, [createVault()]],
  ])('shows a notice and asks nothing when the vault %s', async (_case, current, vaults) => {
    const { host, dialogs, showNotice } = createHost(current)

    await runCommand(host, createClients(vaults))

    expect(dialogs.getOpened()).toHaveLength(0)
    expect(showNotice).toHaveBeenCalledExactlyOnceWith(WORDS.notSyncedHere)
  })

  it('shows a notice when the window has no vaults', async () => {
    const { host, showNotice } = createHost()
    Object.defineProperty(host.vault, 'vaults', { value: undefined })

    await runCommand(host, createClients([createVault()]))

    expect(showNotice).toHaveBeenCalledExactlyOnceWith(WORDS.notSyncedHere)
  })

  it('does nothing when the host has no dialogs', async () => {
    const { host, showNotice } = createHost()
    Object.defineProperty(host.ui, 'dialogs', { value: undefined })
    const clients = createClients([createVault()])

    await runCommand(host, clients)

    expect(clients.vaults.stopSyncingVault).not.toHaveBeenCalled()
    expect(showNotice).not.toHaveBeenCalled()
  })

  it('shows why the vaults could not be listed', async () => {
    const { host, showNotice } = createHost()
    const clients = createClients([])
    clients.vaults.listVaults.mockRejectedValue(new ReportedError('server down'))

    await runCommand(host, clients)

    expect(showNotice).toHaveBeenCalledExactlyOnceWith('server down', 'error')
  })

  it('shows why the sync could not be stopped', async () => {
    const { host, dialogs, showNotice } = createHost()
    const clients = createClients([createVault()])
    clients.vaults.stopSyncingVault.mockRejectedValue(new ReportedError('stop failed'))
    const { onEnded } = await runCommand(host, clients)

    confirm(dialogs, false)

    await vi.waitFor(() =>
      expect(showNotice).toHaveBeenCalledExactlyOnceWith('stop failed', 'error'),
    )
    expect(onEnded).not.toHaveBeenCalled()
  })
})

describe('the command as the plugin registers it', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it.each([
    ['connected', 'StopSyncingVault'],
    ['received', 'LeaveShare'],
  ] as const)('sends the end of the sync of a vault that is %s to %s', async (state, method) => {
    const calls: string[] = []
    vi.stubGlobal('fetch', (url: string | URL | Request) => {
      const called = String(url).split('/').at(-1) ?? ''
      calls.push(called)
      const answer = called === 'ListVaults' ? { vaults: [createVault({ state })] } : {}
      return Promise.resolve(Response.json(answer))
    })
    const { host, dialogs } = createHost()
    const context = createMockPluginContext({ pluginId: 'md.numen.sync' })
    activate(context, host)

    await context
      .getRegisteredCommands()
      .find((one) => one.id === 'vault.stopSync')
      ?.handler({ path: '' } as never)
    confirm(dialogs, false)

    await vi.waitFor(() => expect(calls).toContain(method))
    context.dispose()
  })
})
