import { afterEach, describe, expect, it, vi } from 'vitest'
import { ReportedError } from '@numen/plugin-sdk'
import type { MockVaultsHost } from '@numen/plugin-sdk/testing'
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

const calls: string[] = []
const bodies: unknown[] = []

const run = async (state: 'notConnected' | 'connected' | 'received') => {
  calls.length = 0
  vi.stubGlobal('fetch', (url: string | URL | Request, init?: RequestInit) => {
    const method = String(url).split('/').at(-1) ?? ''
    calls.push(method)
    if (method === 'StopSyncingVault') bodies.push(JSON.parse(String(init?.body)))
    if (method !== 'ListVaults') return Promise.resolve(Response.json({}))
    const vault = { id: 'v1', name: 'Work', path: '/Work', lastSyncedAt: '', conflictCount: 0 }
    return Promise.resolve(Response.json({ vaults: [{ ...vault, state }] }))
  })
  const dialogs = createMockDialogHost()
  const host = createMockHostServices({ dialogs })
  const current = { id: 'v1', name: 'Work' } as never
  ;(host.vault.vaults as MockVaultsHost).setState({ vaults: [current], current })
  const context = createMockPluginContext({ pluginId: 'md.numen.tools.sync' })
  activate(context, host)
  const command = context.getRegisteredCommands().find((one) => one.id === 'vault.stopSync')
  await command?.handler({ path: '' } as never)
  return { context, dialogs }
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('the command "Stop syncing this vault"', () => {
  it('asks before it stops a synced vault, and stops it on the answer', async () => {
    const { context, dialogs } = await run('connected')

    const opened = dialogs.getOpened().at(0)
    expect(opened?.component).toBe(EndSyncDialog)
    expect(opened?.props).toMatchObject({ kind: 'stop', name: 'Work' })
    expect(calls).not.toContain('StopSyncingVault')
    ;(opened?.props?.['onConfirm'] as (deleteCloudCopy: boolean) => void)(true)
    await vi.waitFor(() => expect(calls).toContain('StopSyncingVault'))
    expect(bodies.at(-1)).toStrictEqual({ vaultId: 'v1', deleteCloudCopy: true })
    expect(dialogs.getOpened()).toHaveLength(0)
    context.dispose()
  })

  it('stops nothing when the question is cancelled', async () => {
    const { context, dialogs } = await run('connected')

    ;(dialogs.getOpened().at(0)?.props?.['onCancel'] as () => void)()

    expect(calls).not.toContain('StopSyncingVault')
    expect(dialogs.getOpened()).toHaveLength(0)
    context.dispose()
  })

  it('asks to leave when the vault is a received folder and leaves on confirm', async () => {
    const { context, dialogs } = await run('received')

    const opened = dialogs.getOpened().at(0)
    expect(opened?.props).toMatchObject({ kind: 'leave', name: 'Work' })
    ;(opened?.props?.['onConfirm'] as (deleteCloudCopy: boolean) => void)(false)
    await vi.waitFor(() => expect(calls).toContain('LeaveShare'))
    expect(calls).not.toContain('StopSyncingVault')
    context.dispose()
  })

  it('opens no question and shows a notice for a vault that is not synced', async () => {
    const { context, dialogs } = await run('notConnected')

    expect(dialogs.getOpened()).toHaveLength(0)
    context.dispose()
  })
})

describe('registerUnsync', () => {
  const createVault = (patch: Partial<Vault> = {}): Vault => ({
    id: 'v1',
    name: 'Work',
    path: '/Work',
    state: 'connected',
    lastSyncedAt: '',
    conflictCount: 0,
    remoteId: '',
    ...NO_TRANSFER,
    problem: '',
    ...patch,
  })

  const createVaultsClient = (overrides: Partial<VaultsClient> = {}): VaultsClient => ({
    listVaults: vi.fn(() => Promise.resolve({ vaults: [] })),
    listRemoteVaults: vi.fn(),
    getConnectPreview: vi.fn(),
    connectVault: vi.fn(),
    resolveDeletions: vi.fn(),
    getStatus: vi.fn(),
    stopSyncingVault: vi.fn(() => Promise.resolve()),
    deleteCloudVault: vi.fn(),
    ...overrides,
  })

  const createShareInboxClient = (
    overrides: Partial<ReceivedSharesClient> = {},
  ): ReceivedSharesClient => ({
    listReceived: vi.fn(),
    leaveShare: vi.fn(() => Promise.resolve()),
    ...overrides,
  })

  it('matches the current vault among multiple vaults and sends vaultId on leave', async () => {
    const dialogs = createMockDialogHost()
    const host = createMockHostServices({ dialogs })
    const current = { id: 'v2', name: 'Notes' } as never
    ;(host.vault.vaults as MockVaultsHost).setState({ vaults: [current], current })
    const shareInbox = createShareInboxClient()
    const vaults = createVaultsClient({
      listVaults: vi.fn(() =>
        Promise.resolve({
          vaults: [
            createVault({ id: 'v1', name: 'Other', path: '/Other', state: 'connected' }),
            createVault({ id: 'v2', name: 'Notes', path: '/Notes', state: 'received' }),
          ],
        }),
      ),
    })
    const context = createMockPluginContext({ pluginId: 'md.numen.tools.sync' })
    registerUnsync(context, host, { vaults, shareInbox })

    await context
      .getRegisteredCommands()
      .at(0)
      ?.handler({ path: '' } as never)

    const opened = dialogs.getOpened().at(0)
    expect(opened?.props).toMatchObject({ kind: 'leave', name: 'Notes' })
    ;(opened?.props?.['onConfirm'] as (deleteCloudCopy: boolean) => void)(false)
    await vi.waitFor(() => expect(shareInbox.leaveShare).toHaveBeenCalledWith({ vaultId: 'v2' }))
    expect(vaults.stopSyncingVault).not.toHaveBeenCalled()
    context.dispose()
  })

  it('shows a notice when the current vault is absent from listVaults', async () => {
    const dialogs = createMockDialogHost()
    const host = createMockHostServices({ dialogs })
    const showNotice = vi.spyOn(host.ui.notices, 'show')
    const current = { id: 'missing', name: 'Missing' } as never
    ;(host.vault.vaults as MockVaultsHost).setState({ vaults: [current], current })
    const context = createMockPluginContext({ pluginId: 'md.numen.tools.sync' })
    registerUnsync(context, host, {
      vaults: createVaultsClient(),
      shareInbox: createShareInboxClient(),
    })

    await context
      .getRegisteredCommands()
      .at(0)
      ?.handler({ path: '' } as never)

    expect(dialogs.getOpened()).toHaveLength(0)
    expect(showNotice).toHaveBeenCalledWith('This vault is not synced.')
    context.dispose()
  })

  it('falls back to empty vault id when vaults host or current vault is absent', async () => {
    const dialogs = createMockDialogHost()
    const hostWithoutVaults = createMockHostServices({ dialogs })
    Object.defineProperty(hostWithoutVaults.vault, 'vaults', { value: undefined })
    const showNotice = vi.spyOn(hostWithoutVaults.ui.notices, 'show')
    const vaults = createVaultsClient({
      listVaults: vi.fn(() =>
        Promise.resolve({
          vaults: [createVault({ id: '', name: 'Empty', path: '/', state: 'connected' })],
        }),
      ),
    })
    const context = createMockPluginContext({ pluginId: 'md.numen.tools.sync' })
    registerUnsync(context, hostWithoutVaults, { vaults, shareInbox: createShareInboxClient() })

    await context
      .getRegisteredCommands()
      .at(0)
      ?.handler({ path: '' } as never)

    expect(dialogs.getOpened().at(0)?.props).toMatchObject({ kind: 'stop', name: 'Empty' })
    expect(showNotice).not.toHaveBeenCalled()

    const hostWithoutCurrent = createMockHostServices({ dialogs: createMockDialogHost() })
    ;(hostWithoutCurrent.vault.vaults as MockVaultsHost).setState({ vaults: [], current: null })
    const showNotice2 = vi.spyOn(hostWithoutCurrent.ui.notices, 'show')
    const context2 = createMockPluginContext({ pluginId: 'md.numen.tools.sync' })
    registerUnsync(context2, hostWithoutCurrent, {
      vaults: createVaultsClient(),
      shareInbox: createShareInboxClient(),
    })

    await context2
      .getRegisteredCommands()
      .at(0)
      ?.handler({ path: '' } as never)

    expect(showNotice2).toHaveBeenCalledWith('This vault is not synced.')
    context.dispose()
    context2.dispose()
  })

  it('does nothing when the host provides no dialogs', async () => {
    const host = createMockHostServices()
    Object.defineProperty(host.ui, 'dialogs', { value: undefined })
    const current = { id: 'v1', name: 'Work' } as never
    ;(host.vault.vaults as MockVaultsHost).setState({ vaults: [current], current })
    const vaults = createVaultsClient({
      listVaults: vi.fn(() => Promise.resolve({ vaults: [createVault()] })),
    })
    const context = createMockPluginContext({ pluginId: 'md.numen.tools.sync' })
    registerUnsync(context, host, { vaults, shareInbox: createShareInboxClient() })

    await expect(
      context
        .getRegisteredCommands()
        .at(0)
        ?.handler({ path: '' } as never),
    ).resolves.toBeUndefined()
    context.dispose()
  })

  it('shows an error notice when listing or stopping fails', async () => {
    const dialogs = createMockDialogHost()
    const host = createMockHostServices({ dialogs })
    const showNotice = vi.spyOn(host.ui.notices, 'show')
    const current = { id: 'v1', name: 'Work' } as never
    ;(host.vault.vaults as MockVaultsHost).setState({ vaults: [current], current })
    const context = createMockPluginContext({ pluginId: 'md.numen.tools.sync' })
    registerUnsync(context, host, {
      vaults: createVaultsClient({
        listVaults: vi.fn(() => Promise.reject(new ReportedError('server down'))),
      }),
      shareInbox: createShareInboxClient(),
    })

    await context
      .getRegisteredCommands()
      .at(0)
      ?.handler({ path: '' } as never)

    expect(showNotice).toHaveBeenCalledWith('server down', 'error')

    showNotice.mockClear()
    const context2 = createMockPluginContext({ pluginId: 'md.numen.tools.sync' })
    registerUnsync(context2, host, {
      vaults: createVaultsClient({
        listVaults: vi.fn(() => Promise.resolve({ vaults: [createVault()] })),
        stopSyncingVault: vi.fn(() => Promise.reject(new ReportedError('stop failed'))),
      }),
      shareInbox: createShareInboxClient(),
    })

    await context2
      .getRegisteredCommands()
      .at(0)
      ?.handler({ path: '' } as never)
    ;(dialogs.getOpened().at(0)?.props?.['onConfirm'] as (deleteCloudCopy: boolean) => void)(false)
    await vi.waitFor(() => expect(showNotice).toHaveBeenCalledWith('stop failed', 'error'))

    context.dispose()
    context2.dispose()
  })
})
