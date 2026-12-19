/**
 * The Numen Sync screen of the phone: an identity made or restored there, the backup of its recovery words by the
 * check of three of them, and the vault of the phone connected to a synced vault. The core is the in-memory IdentityService, the Sync
 * plugin answers through `fetch`, and the native half is the NumenCore plugin of Capacitor.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import type * as Capacitor from '@capacitor/core'
import { createIdentityApi } from '@/entities/identity'
import { createSyncApi } from '@/entities/synced-vault'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createRecoveryWordsApi } from '@/shared/api/recoveryWords'
import {
  COMPUTER_IDENTITY,
  COMPUTER_WORDS,
  RECOVERY_WORDS,
  createIdentityCore,
} from '@/shared/testing/identityCore'
import { createPluginFetch, PluginRefusal, waitForStream } from '@/shared/testing/pluginFetch'
import {
  PHONE_VAULT_ID,
  SYNC_SERVICE,
  createRemoteVault,
  createStatusChange,
  createWireVault,
} from '@/shared/testing/syncWire'
import SyncPage from './SyncPage.vue'

const numenCore = vi.hoisted(() => ({
  checkScreenLock: vi.fn(async () => undefined),
  shareText: vi.fn(async (_text: { text: string }) => undefined),
  copySensitiveText: vi.fn(async (_text: { text: string }) => undefined),
}))

vi.mock('@capacitor/core', async (importOriginal) => ({
  ...(await importOriginal<typeof Capacitor>()),
  registerPlugin: () => numenCore,
}))

type PluginAnswers = Parameters<typeof createPluginFetch>[0]

interface PhoneOptions {
  readonly identity?: 'none' | 'notBackedUp' | 'backedUp'
  readonly core?: ReturnType<typeof createIdentityCore>
  readonly plugin?: PluginAnswers
}

const mounted: VueWrapper[] = []

async function openSync(options: PhoneOptions = {}) {
  const core = options.core ?? createIdentityCore()
  const identity = createIdentityApi(core.rpc)
  if (options.identity === 'notBackedUp') await identity.createIdentity(RECOVERY_WORDS)
  if (options.identity === 'backedUp') {
    await identity.startRestore(COMPUTER_WORDS)
    await identity.getIdentity()
  }
  const hasIdentity = options.identity !== undefined && options.identity !== 'none'
  const plugin = createPluginFetch({
    ListRemoteVaults: { vaults: [] },
    ConnectVault: {},
    ...(hasIdentity
      ? {}
      : {
          WatchStatus: new PluginRefusal('requirement_unmet', 'Numen Sync needs an identity', 412),
        }),
    ...options.plugin,
  })
  const page = mount(SyncPage, {
    props: {
      identity: createIdentityApi(core.rpc),
      sync: createSyncApi(
        createPluginCaller('http://127.0.0.1:41234', 't0ken', plugin.fetch),
        SYNC_SERVICE,
        () => PHONE_VAULT_ID,
      ),
      words: createRecoveryWordsApi(),
    },
    attachTo: document.body,
  })
  mounted.push(page)
  await flushPromises()
  return { core, plugin, page }
}

const find = (page: VueWrapper, id: string) => page.find(`[data-testid="${id}"]`)
const findAll = (page: VueWrapper, id: string) => page.findAll(`[data-testid="${id}"]`)

async function tap(page: VueWrapper, id: string): Promise<void> {
  await page.get(`[data-testid="${id}"]`).trigger('click')
  await flushPromises()
}

async function sendStatus(
  plugin: ReturnType<typeof createPluginFetch>,
  vault: Parameters<typeof createWireVault>[0] = {},
): Promise<void> {
  ;(await waitForStream(plugin)).send(createStatusChange({ vaults: [createWireVault(vault)] }))
  await flushPromises()
}

const isInOrder = (text: string, words: readonly string[]): boolean => {
  let from = 0
  for (const word of words) {
    const at = text.indexOf(word, from)
    if (at < 0) return false
    from = at + word.length
  }
  return true
}

/** Types the words of the recovery words at the positions the check asks for; `wrong` takes the place of the second. */
async function enterCheckedWords(page: VueWrapper, wrong?: string): Promise<void> {
  const fields = findAll(page, 'check-word')
  for (const [index, field] of fields.entries()) {
    const position = Number(field.attributes('data-position'))
    await field.setValue(index === 1 && wrong !== undefined ? wrong : (RECOVERY_WORDS[position - 1] ?? ''))
  }
  await flushPromises()
}

beforeEach(() => {
  for (const spy of Object.values(numenCore)) spy.mockClear()
  numenCore.checkScreenLock.mockResolvedValue(undefined)
})

afterEach(() => {
  for (const page of mounted.splice(0)) page.unmount()
  document.body.innerHTML = ''
})

describe('SyncPage on a phone with no identity', () => {
  it('offers to create an identity or to restore one from words', async () => {
    const { page } = await openSync()

    expect(find(page, 'sync-screen').exists()).toBe(true)
    expect(find(page, 'create-identity').text()).toBe('Create identity')
    expect(find(page, 'restore-from-words').text()).toBe('Restore from words')
    expect(findAll(page, 'remote-vault')).toHaveLength(0)
    expect(find(page, 'backup-reminder').exists()).toBe(false)
  })
})

describe('SyncPage creating an identity', () => {
  it('shows the 12 recovery words numbered in their order and creates nothing yet', async () => {
    const { page, core } = await openSync()

    await tap(page, 'create-identity')

    const shown = findAll(page, 'recovery-word')
    expect(shown).toHaveLength(12)
    shown.forEach((word, index) => {
      expect(word.text()).toContain(String(index + 1))
      expect(word.text()).toContain(RECOVERY_WORDS[index])
    })
    expect(core.calls.generateRecoveryWords).toBe(1)
    expect(core.calls.createIdentity).toBe(0)
  })

  it('opens the share sheet with the words on "Save"', async () => {
    const { page } = await openSync()
    await tap(page, 'create-identity')

    expect(find(page, 'save-words').text()).toBe('Save')
    await tap(page, 'save-words')

    expect(numenCore.shareText).toHaveBeenCalledTimes(1)
    expect(isInOrder(numenCore.shareText.mock.calls[0]?.[0].text ?? '', RECOVERY_WORDS)).toBe(true)
  })

  it('copies the words as a sensitive text with "Copy"', async () => {
    const { page } = await openSync()
    await tap(page, 'create-identity')

    expect(find(page, 'copy-words').text()).toBe('Copy')
    await tap(page, 'copy-words')

    expect(numenCore.copySensitiveText).toHaveBeenCalledTimes(1)
    expect(
      isInOrder(numenCore.copySensitiveText.mock.calls[0]?.[0].text ?? '', RECOVERY_WORDS),
    ).toBe(true)
  })

  it('creates the identity once the person wrote the words down, and asks for three of them', async () => {
    const { page, core } = await openSync()
    await tap(page, 'create-identity')

    expect(find(page, 'continue').text()).toBe('I wrote the words down')
    await tap(page, 'continue')

    expect(core.sent.created).toStrictEqual([[...RECOVERY_WORDS]])
    expect(findAll(page, 'recovery-word')).toHaveLength(0)
    const fields = findAll(page, 'check-word')
    expect(fields).toHaveLength(3)
    const positions = fields.map((field) => field.attributes('data-position'))
    expect(find(page, 'sync-screen').text()).toContain(
      `Enter words #${positions[0]}, #${positions[1]} and #${positions[2]} from your record.`,
    )
  })

  it('makes the backup with the three right words and says the words were checked', async () => {
    const { page, core } = await openSync()
    await tap(page, 'create-identity')
    await tap(page, 'continue')

    await enterCheckedWords(page)
    await tap(page, 'check-continue')

    expect(core.getKeptWords()).toBeUndefined()
    expect(findAll(page, 'check-word')).toHaveLength(0)
    expect(find(page, 'backup-reminder').exists()).toBe(false)
    expect(find(page, 'sync-screen').text()).toContain('Recovery words checked')
  })

  it('marks a wrong word and keeps the words in the core', async () => {
    const { page, core } = await openSync()
    await tap(page, 'create-identity')
    await tap(page, 'continue')

    await enterCheckedWords(page, 'zoo')
    await tap(page, 'check-continue')

    expect(findAll(page, 'check-word')[1]?.attributes('aria-invalid')).toBe('true')
    expect(findAll(page, 'check-word')[0]?.attributes('aria-invalid')).toBe('false')
    expect(core.getKeptWords()).toStrictEqual([...RECOVERY_WORDS])
    expect(core.calls.confirmRecoveryWords).toBe(0)
  })

  it('goes back from the check to the words', async () => {
    const { page } = await openSync()
    await tap(page, 'create-identity')
    await tap(page, 'continue')

    await tap(page, 'check-back')

    expect(findAll(page, 'recovery-word')).toHaveLength(12)
    expect(findAll(page, 'check-word')).toHaveLength(0)
  })

  it('keeps showing the words and says why when the identity is not created', async () => {
    const { page } = await openSync({ core: createIdentityCore({ failingCalls: { createIdentity: 1 } }) })
    await tap(page, 'create-identity')

    await tap(page, 'continue')

    expect(findAll(page, 'recovery-word')).toHaveLength(12)
    expect(find(page, 'sync-screen').text()).toContain(
      'The identity could not be saved. Check the screen lock of the phone.',
    )
  })

  it('reminds to back up an identity whose words were not checked', async () => {
    const core = createIdentityCore()
    const { page } = await openSync({ core })
    await tap(page, 'create-identity')
    await tap(page, 'continue')

    const { page: again } = await openSync({ core })

    expect(find(again, 'backup-reminder').text()).toContain('Back up your identity')
  })
})

describe('SyncPage with an identity without backup', () => {
  it('reminds to back up the identity, with the check of the words and the words', async () => {
    const { page } = await openSync({ identity: 'notBackedUp' })

    const reminder = find(page, 'backup-reminder')
    expect(reminder.text()).toContain('Back up your identity')
    expect(reminder.text()).toContain(
      'Your identity is kept only on this phone. Check the recovery words to bring it back if this phone is lost.',
    )
    expect(find(page, 'check-words').text()).toBe('Check the words')
    expect(find(page, 'show-words').text()).toBe('Show recovery words')
  })

  it('shows the 12 kept words after the screen lock passed, and hides them on "Done"', async () => {
    const { page } = await openSync({ identity: 'notBackedUp' })

    await tap(page, 'show-words')

    expect(numenCore.checkScreenLock).toHaveBeenCalledTimes(1)
    const shown = findAll(page, 'recovery-word')
    expect(shown).toHaveLength(12)
    shown.forEach((word, index) => {
      expect(word.text()).toContain(RECOVERY_WORDS[index])
    })
    expect(find(page, 'continue').text()).toBe('Done')

    await tap(page, 'continue')

    expect(findAll(page, 'recovery-word')).toHaveLength(0)
    expect(find(page, 'backup-reminder').exists()).toBe(true)
  })

  it('shows no word when the screen lock does not pass', async () => {
    numenCore.checkScreenLock.mockRejectedValue(new Error('the screen lock was cancelled'))
    const { page, core } = await openSync({ identity: 'notBackedUp' })

    await tap(page, 'show-words')

    expect(findAll(page, 'recovery-word')).toHaveLength(0)
    expect(core.calls.getRecoveryWords).toBe(0)
    expect(find(page, 'sync-screen').text()).toContain(
      'The recovery words could not be shown: the screen lock was cancelled',
    )
  })

  it('makes the backup from "Check the words": the words after the screen lock, then three of them', async () => {
    const { page, core } = await openSync({ identity: 'notBackedUp' })

    await tap(page, 'check-words')
    expect(findAll(page, 'recovery-word')).toHaveLength(12)
    await tap(page, 'continue')
    await enterCheckedWords(page)
    await tap(page, 'check-continue')

    expect(numenCore.checkScreenLock).toHaveBeenCalledTimes(1)
    expect(core.getKeptWords()).toBeUndefined()
    expect(find(page, 'backup-reminder').exists()).toBe(false)
    expect(find(page, 'show-words').exists()).toBe(false)
  })
})

describe('SyncPage with an identity with a backup', () => {
  it('shows no reminder, no words and no restore', async () => {
    const { page } = await openSync({ identity: 'backedUp' })

    expect(find(page, 'backup-reminder').exists()).toBe(false)
    expect(find(page, 'show-words').exists()).toBe(false)
    expect(find(page, 'restore-from-words').exists()).toBe(false)
  })
})

describe('SyncPage restoring from words', () => {
  it('offers one field for the 12 recovery words', async () => {
    const { page } = await openSync()

    await tap(page, 'restore-from-words')

    expect(findAll(page, 'recovery-words')).toHaveLength(1)
    expect(find(page, 'sync-screen').text()).toContain('Recovery words')
    expect(find(page, 'restore').text()).toBe('Restore')
  })

  it('warns that some words are not valid and keeps nothing', async () => {
    const { page, core } = await openSync()
    await tap(page, 'restore-from-words')

    await page
      .get('[data-testid="recovery-words"]')
      .setValue(Array.from({ length: 12 }, () => 'zoo').join(' '))
    await flushPromises()
    await tap(page, 'restore')

    expect(find(page, 'invalid-words').text()).toBe('Some words are not valid.')
    expect(core.getIdentity()).toBeUndefined()
  })

  it('counts the words and asks nothing of the core for 11 of them', async () => {
    const { page, core } = await openSync()
    await tap(page, 'restore-from-words')

    await page.get('[data-testid="recovery-words"]').setValue(COMPUTER_WORDS.slice(0, 11).join(' '))
    await flushPromises()
    await page.get('[data-testid="restore"]').trigger('click')
    await flushPromises()

    expect(find(page, 'sync-screen').text()).toContain('11 of 12 words')
    expect(core.calls.startRestore).toBe(0)
  })

  async function restoreComputerWords(page: VueWrapper, core: ReturnType<typeof createIdentityCore>) {
    await page.get('[data-testid="recovery-words"]').setValue(COMPUTER_WORDS.join(' '))
    await flushPromises()
    await tap(page, 'restore')
    await vi.waitFor(() => expect(core.getIdentity()).toBeDefined(), { timeout: 5000 })
  }

  it('restores the identity of the computer with its backup and lists the synced vaults', async () => {
    const { page, core } = await openSync({
      plugin: { ListRemoteVaults: { vaults: [createRemoteVault('Test')] } },
    })
    await tap(page, 'restore-from-words')

    await restoreComputerWords(page, core)
    await vi.waitFor(
      async () => {
        await flushPromises()
        expect(findAll(page, 'remote-vault')).toHaveLength(1)
      },
      { timeout: 5000 },
    )

    expect(core.sent.restored).toStrictEqual([
      { words: [...COMPUTER_WORDS], confirmUnmarked: true, replaceUnsavedIdentity: true },
    ])
    expect(find(page, 'backup-reminder').exists()).toBe(false)
  })

  it('asks before it replaces an identity without backup, and keeps it on "Cancel"', async () => {
    const { page, core } = await openSync({ identity: 'notBackedUp' })

    await tap(page, 'restore-from-words')

    expect(find(page, 'sync-screen').text()).toContain('Replace the identity of this device?')
    expect(find(page, 'sync-screen').text()).toContain(
      'The identity of this device has no backup. Its free use of Numen Compute goes with it.',
    )
    expect(findAll(page, 'recovery-words')).toHaveLength(0)
    await tap(page, 'keep-identity')

    expect(find(page, 'backup-reminder').exists()).toBe(true)
    expect(core.calls.startRestore).toBe(0)
  })

  it('replaces an identity without backup with the identity of the computer', async () => {
    const { page, core } = await openSync({ identity: 'notBackedUp' })
    await tap(page, 'restore-from-words')
    await tap(page, 'replace-identity')

    await restoreComputerWords(page, core)
    await vi.waitFor(
      async () => {
        await flushPromises()
        expect(find(page, 'sync-screen').text()).toContain(COMPUTER_IDENTITY.accountFingerprint)
      },
      { timeout: 5000 },
    )

    expect(core.getKeptWords()).toBeUndefined()
    expect(find(page, 'backup-reminder').exists()).toBe(false)
  })
})

describe('SyncPage connecting the vault of the phone', () => {
  it('lists the synced vaults of the account by name', async () => {
    const { page, plugin } = await openSync({
      identity: 'notBackedUp',
      plugin: {
        ListRemoteVaults: { vaults: [createRemoteVault('Test'), createRemoteVault('Work')] },
      },
    })
    await sendStatus(plugin)

    expect(
      findAll(page, 'remote-vault').map((row) => row.attributes('data-vault-name')),
    ).toStrictEqual(['Test', 'Work'])
  })

  it('connects the vault of the phone to the synced vault when no note differs', async () => {
    const { page, plugin } = await openSync({
      identity: 'notBackedUp',
      plugin: {
        ListRemoteVaults: { vaults: [createRemoteVault('Test')] },
        PreviewConnect: { differCount: 0 },
      },
    })
    await sendStatus(plugin)

    const row = page.get('[data-testid="remote-vault"][data-vault-name="Test"]')
    expect(row.get('[data-testid="connect-vault"]').text()).toBe('Connect')
    await row.get('[data-testid="connect-vault"]').trigger('click')
    await flushPromises()

    expect(plugin.getRequests('ConnectVault').map((request) => request.body)).toStrictEqual([
      { vaultId: PHONE_VAULT_ID, mode: 'existing', remoteId: 'remote-Test' },
    ])
  })

  it('asks before it connects a vault with a note of another text', async () => {
    const { page, plugin } = await openSync({
      identity: 'notBackedUp',
      plugin: {
        ListRemoteVaults: { vaults: [createRemoteVault('Test')] },
        PreviewConnect: { differCount: 1 },
      },
    })
    await sendStatus(plugin)

    await page
      .get('[data-testid="remote-vault"][data-vault-name="Test"] [data-testid="connect-vault"]')
      .trigger('click')
    await flushPromises()

    expect(find(page, 'sync-screen').text()).toContain(
      '1 note differs from the vault in the cloud. Get it anyway?',
    )
    expect(plugin.getRequests('ConnectVault')).toHaveLength(0)

    await tap(page, 'confirm-connect')

    expect(plugin.getRequests('ConnectVault').map((request) => request.body)).toStrictEqual([
      { vaultId: PHONE_VAULT_ID, mode: 'existing', remoteId: 'remote-Test' },
    ])
  })

  it('makes a new synced vault of the vault of the phone', async () => {
    const { page, plugin } = await openSync({ identity: 'notBackedUp' })
    await sendStatus(plugin)

    await tap(page, 'new-synced-vault')

    expect(plugin.getRequests('ConnectVault').map((request) => request.body)).toStrictEqual([
      { vaultId: PHONE_VAULT_ID, mode: 'new' },
    ])
  })

  it('says why the synced vaults could not be listed and lists them again on "Try again"', async () => {
    const { page, plugin } = await openSync({
      identity: 'notBackedUp',
      plugin: { ListRemoteVaults: new PluginRefusal('unavailable', 'the server is away', 503) },
    })
    await sendStatus(plugin)

    expect(find(page, 'sync-screen').text()).toContain(
      'The cloud vaults could not be listed: the server is away',
    )
    const retry = page.findAll('button').find((button) => button.text() === 'Try again')
    expect(retry).toBeDefined()
    await retry?.trigger('click')
    await flushPromises()

    expect(plugin.getRequests('ListRemoteVaults').length).toBeGreaterThan(1)
  })
})

describe('SyncPage with a connected vault', () => {
  it('shows the vault as synced and offers no other connection', async () => {
    const { page, plugin } = await openSync({ identity: 'notBackedUp' })

    await sendStatus(plugin, { state: 'connected', remoteId: 'remote-Test' })

    expect(find(page, 'vault-status').text()).toBe('Synced')
    expect(find(page, 'new-synced-vault').exists()).toBe(false)
    expect(findAll(page, 'connect-vault')).toHaveLength(0)
  })

  it('shows the vault as syncing while it syncs', async () => {
    const { page, plugin } = await openSync({ identity: 'notBackedUp' })

    await sendStatus(plugin, { state: 'connected', remoteId: 'remote-Test', syncing: true })

    expect(find(page, 'vault-status').text()).toBe('Syncing…')
  })
})
