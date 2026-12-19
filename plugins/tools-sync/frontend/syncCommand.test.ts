import { afterEach, describe, expect, it, vi } from 'vitest'
import { SETTINGS_IDENTITY_PAGE, SETTINGS_OPEN_COMMAND } from '@numen/plugin-sdk'
import type { MockVaultsHost } from '@numen/plugin-sdk/testing'
import {
  createMockDialogHost,
  createMockHostServices,
  createMockNoticeHost,
  createMockPickerHost,
  createMockPluginContext,
} from '@numen/plugin-sdk/testing'
import { activate, SYNC_COMMAND } from './index'
import { BackupGateDialog } from './identity'
import { ConfirmDialog } from '@numen/ui'
import { flushPromises } from '@vue/test-utils'
import { WORDS } from './words'

interface Server {
  readonly cloud: { remoteId: string; name: string; isConnected: boolean; sizeBytes: number }[]
  readonly state: 'notConnected' | 'connected'
  readonly differCount?: number
  readonly phase?: 'none' | 'active' | 'grace' | 'readOnly' | 'deleted'
  readonly isSyncChosen?: boolean
  readonly isBackedUp?: boolean
}

const calls: string[] = []

const stubServer = (server: Server) => {
  let isSyncChosen = server.isSyncChosen ?? true
  vi.stubGlobal('fetch', (url: string | URL | Request, init?: RequestInit) => {
    const method = String(url).split('/').at(-1) ?? ''
    calls.push(method === 'ConnectVault' ? `${method} ${String(init?.body)}` : method)
    switch (method) {
      case 'ListVaults':
        return Promise.resolve(
          Response.json({
            vaults: [
              {
                id: 'v1',
                name: 'Work',
                path: '/Work',
                state: server.state,
                lastSyncedAt: '',
                conflictCount: 0,
              },
            ],
          }),
        )
      case 'ListRemoteVaults':
        isSyncChosen = true
        return Promise.resolve(Response.json({ vaults: server.cloud }))
      case 'GetOrCreateIdentity':
        return Promise.resolve(Response.json({ isBackedUp: server.isBackedUp ?? true }))
      case 'PreviewConnect':
        return Promise.resolve(Response.json({ differCount: server.differCount ?? 0 }))
      case 'GetSubscription':
        return Promise.resolve(
          Response.json({
            hasIdentity: true,
            isSyncChosen,
            phase: isSyncChosen ? (server.phase ?? 'active') : '',
            periodEndAt: '',
            writesEndAt: '',
            deleteAt: '',
            plan: '',
            quotaBytes: 0,
            usedBytes: 0,
          }),
        )
      default:
        return Promise.resolve(Response.json({}))
    }
  })
}

const run = async (server: Server) => {
  calls.length = 0
  stubServer(server)
  const dialogs = createMockDialogHost()
  const picker = createMockPickerHost()
  const notices = createMockNoticeHost()
  const host = createMockHostServices({ dialogs, picker, notices })
  const current = { id: 'v1', name: 'Work' }
  ;(host.vault.vaults as MockVaultsHost).setState({ vaults: [current], current })
  const context = createMockPluginContext({ pluginId: 'md.numen.tools.sync' })
  activate(context, host)
  const command = context.getRegisteredCommands().find((one) => one.id === SYNC_COMMAND)
  const running = command?.handler({ path: '' } as never)
  await flushPromises()
  return { context, dialogs, picker, running, host, notices }
}

const OPEN_PLANS = {
  command: SETTINGS_OPEN_COMMAND,
  target: undefined,
  itemId: undefined,
  values: { page: SETTINGS_IDENTITY_PAGE },
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('the command "Sync this vault"', () => {
  it('sends the vault as a new vault when the cloud holds no vault to pick', async () => {
    const { context, dialogs } = await run({ cloud: [], state: 'notConnected' })

    expect(calls.some((one) => one.startsWith('ConnectVault'))).toBe(true)
    expect(dialogs.getOpened()).toHaveLength(0)
    context.dispose()
  })

  it.each(['none', 'readOnly', 'deleted'] as const)(
    'opens Identity and licenses, sends nothing and shows no error while the phase is %j',
    async (phase) => {
      const { context, host, notices, running } = await run({
        cloud: [],
        state: 'notConnected',
        phase,
      })
      await running

      expect(host.ui.commands.getRuns()).toStrictEqual([OPEN_PLANS])
      expect(calls.some((one) => one.startsWith('ConnectVault'))).toBe(false)
      expect(notices.getShown()).toStrictEqual([])
      context.dispose()
    },
  )

  it('opens Identity and licenses and sends nothing where the account has no plan and Numen Sync was not chosen on this device', async () => {
    const { context, host, notices, running } = await run({
      cloud: [],
      state: 'notConnected',
      phase: 'none',
      isSyncChosen: false,
    })
    await running

    expect(host.ui.commands.getRuns()).toStrictEqual([OPEN_PLANS])
    expect(calls.some((one) => one.startsWith('ConnectVault'))).toBe(false)
    expect(notices.getShown()).toStrictEqual([])
    context.dispose()
  })

  it('sends the vault of an account with a plan where Numen Sync was not chosen on this device yet', async () => {
    const { context, host, running } = await run({
      cloud: [],
      state: 'notConnected',
      phase: 'active',
      isSyncChosen: false,
    })
    await running

    expect(calls).toContain('ConnectVault {"vaultId":"v1","mode":"new"}')
    expect(host.ui.commands.getRuns()).toStrictEqual([])
    context.dispose()
  })

  it('sends the vault in the grace of an ended subscription', async () => {
    const { context, host, running } = await run({
      cloud: [],
      state: 'notConnected',
      phase: 'grace',
    })
    await running

    expect(calls).toContain('ConnectVault {"vaultId":"v1","mode":"new"}')
    expect(host.ui.commands.getRuns()).toStrictEqual([])
    context.dispose()
  })

  it('connects nothing for a vault that is synced already', async () => {
    const { context } = await run({ cloud: [], state: 'connected' })

    expect(calls.some((one) => one.startsWith('ConnectVault'))).toBe(false)
    context.dispose()
  })

  it('asks which cloud vault to use, the one of the same name first', async () => {
    const { context, picker, running } = await run({
      cloud: [
        { remoteId: 'bb22', name: 'Journal', isConnected: false, sizeBytes: 0 },
        { remoteId: 'aa11', name: 'Work', isConnected: false, sizeBytes: 2048 },
      ],
      state: 'notConnected',
    })

    expect(picker.getQuestion()).toStrictEqual({
      title: 'Sync “Work”',
      options: [
        { value: 'aa11', title: 'Use “Work” from the cloud (2 KB)', icon: 'cloud-download' },
        { value: 'bb22', title: 'Use “Journal” from the cloud (0 MB)', icon: 'cloud-download' },
        { value: 'send', title: 'Send as a new vault', icon: 'cloud-upload' },
      ],
    })
    expect(calls.some((one) => one.startsWith('ConnectVault'))).toBe(false)
    picker.dismiss()
    await running
    expect(calls.some((one) => one.startsWith('ConnectVault'))).toBe(false)
    context.dispose()
  })

  it('connects to a cloud vault of another name when the person picks it', async () => {
    const { context, picker, running } = await run({
      cloud: [{ remoteId: 'cc33', name: 'Phone notes', isConnected: false, sizeBytes: 0 }],
      state: 'notConnected',
    })

    picker.answer('cc33')
    await running
    await flushPromises()

    expect(calls).toContain('ConnectVault {"vaultId":"v1","mode":"existing","remoteId":"cc33"}')
    context.dispose()
  })

  it('sends the vault as a new vault when the person chooses so', async () => {
    const { context, picker, running } = await run({
      cloud: [{ remoteId: 'aa11', name: 'Work', isConnected: false, sizeBytes: 0 }],
      state: 'notConnected',
    })

    picker.answer('send')
    await running
    await flushPromises()

    expect(calls).toContain('ConnectVault {"vaultId":"v1","mode":"new"}')
    context.dispose()
  })
})

describe('the cloud copy chosen in "Sync this vault"', () => {
  const WORK = { remoteId: 'aa11', name: 'Work', isConnected: false, sizeBytes: 0 }

  const useCloudCopy = async (differCount: number) => {
    const opened = await run({ cloud: [WORK], state: 'notConnected', differCount })
    opened.picker.answer(WORK.remoteId)
    await flushPromises()
    return opened
  }

  const isConnected = (): boolean => calls.some((one) => one.startsWith('ConnectVault'))

  it('asks first when notes differ from the cloud copy, and connects once the person agrees', async () => {
    const { context, dialogs } = await useCloudCopy(2)

    const question = dialogs.getOpened().at(-1)
    expect(question?.component).toBe(ConfirmDialog)
    expect(question?.props).toMatchObject({
      text: WORDS.notesDiffer(2),
      confirmText: 'Use the cloud copy',
    })
    expect(isConnected()).toBe(false)

    ;(question?.props as { onConfirm: () => void }).onConfirm()
    await flushPromises()

    expect(calls).toContain('ConnectVault {"vaultId":"v1","mode":"existing","remoteId":"aa11"}')
    context.dispose()
  })

  it('connects nothing when the person declines the question', async () => {
    const { context, dialogs } = await useCloudCopy(1)

    ;(dialogs.getOpened().at(-1)?.props as { onCancel: () => void }).onCancel()
    await flushPromises()

    expect(isConnected()).toBe(false)
    expect(dialogs.getOpened()).toHaveLength(0)
    context.dispose()
  })

  it('connects at once when no note differs', async () => {
    const { context, dialogs } = await useCloudCopy(0)

    expect(isConnected()).toBe(true)
    expect(dialogs.getOpened()).toHaveLength(0)
    context.dispose()
  })
})

describe('the backup before "Sync this vault"', () => {
  it('asks to back up the identity first and opens the check of the words on Identity and licenses', async () => {
    const { context, dialogs, host } = await run({
      cloud: [],
      state: 'notConnected',
      isBackedUp: false,
    })

    const question = dialogs.getOpened().at(-1)
    expect(question?.component).toBe(BackupGateDialog)
    expect(question?.props).toMatchObject({ problem: '' })
    expect(calls.some((one) => one.startsWith('ConnectVault'))).toBe(false)

    ;(question?.props as { onWords: () => void }).onWords()
    await flushPromises()

    expect(host.ui.commands.getRuns()).toStrictEqual([
      { ...OPEN_PLANS, values: { page: SETTINGS_IDENTITY_PAGE, setting: 'backup.words' } },
    ])
    expect(dialogs.getOpened()).toHaveLength(0)
    context.dispose()
  })

  it('syncs the vault the command ran for once the backup is made, when another vault is open by then', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout'] })
    const server = { cloud: [], state: 'notConnected' as const, isBackedUp: false }
    const { context, dialogs, host } = await run(server)

    ;(dialogs.getOpened().at(-1)?.props as { onWords: () => void }).onWords()
    const home = { id: 'v2', name: 'Home' }
    ;(host.vault.vaults as MockVaultsHost).setState({
      vaults: [{ id: 'v1', name: 'Work' }, home],
      current: home,
    })
    server.isBackedUp = true
    await vi.advanceTimersByTimeAsync(2_000)
    await flushPromises()

    expect(calls).toContain('ConnectVault {"vaultId":"v1","mode":"new"}')
    expect(calls.filter((one) => one.startsWith('ConnectVault'))).toHaveLength(1)
    vi.useRealTimers()
    context.dispose()
  })

  it('leaves the vault as it was on Cancel', async () => {
    const { context, dialogs, running } = await run({
      cloud: [],
      state: 'notConnected',
      isBackedUp: false,
    })

    ;(dialogs.getOpened().at(-1)?.props as { onCancel: () => void }).onCancel()
    await running

    expect(calls.some((one) => one.startsWith('ConnectVault'))).toBe(false)
    expect(dialogs.getOpened()).toHaveLength(0)
    context.dispose()
  })
})
