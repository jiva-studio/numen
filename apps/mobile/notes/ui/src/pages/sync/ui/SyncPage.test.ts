/**
 * The Numen Sync screen of the phone: an identity made or restored there, its recovery words kept behind the screen
 * lock, and the vault of the phone connected to a synced vault. The core is the in-memory IdentityService, the Sync
 * plugin answers through `fetch`, and the native half is the NumenCore plugin of Capacitor.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import type * as Capacitor from '@capacitor/core'
import { createIdentityApi } from '@/entities/identity'
import { createSyncApi } from '@/entities/synced-vault'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createRecoveryWordsApi } from '@/shared/api/recoveryWords'
import { enterText, tick } from '@/shared/testing/fields'
import {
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
  saveRecoveryWords: vi.fn(async (_words: { words: string[]; isSaved: boolean }) => undefined),
  markRecoveryWordsSaved: vi.fn(async () => undefined),
  getRecoveryWordsState: vi.fn(async () => ({ isKept: false, isSaved: false })),
  readRecoveryWords: vi.fn(async () => ({ words: [] as string[] })),
  shareText: vi.fn(async (_text: { text: string }) => undefined),
  copySensitiveText: vi.fn(async (_text: { text: string }) => undefined),
}))

vi.mock('@capacitor/core', async (importOriginal) => ({
  ...(await importOriginal<typeof Capacitor>()),
  registerPlugin: () => numenCore,
}))

type PluginAnswers = Parameters<typeof createPluginFetch>[0]

interface PhoneOptions {
  readonly hasIdentity?: boolean
  readonly plugin?: PluginAnswers
}

const mounted: VueWrapper[] = []

async function openSync(options: PhoneOptions = {}) {
  const core = createIdentityCore()
  if (options.hasIdentity === true) await createIdentityApi(core.rpc).createIdentity(RECOVERY_WORDS)
  const plugin = createPluginFetch({
    ListRemoteVaults: { vaults: [] },
    ConnectVault: {},
    ...(options.hasIdentity === true
      ? {}
      : { WatchStatus: new PluginRefusal('requirement_unmet', 'Numen Sync needs an identity', 412) }),
    ...options.plugin,
  })
  const page = mount(SyncPage, {
    props: {
      identity: createIdentityApi(core.rpc),
      sync: createSyncApi(createPluginCaller('http://127.0.0.1:41234', 't0ken', plugin.fetch), SYNC_SERVICE, () => PHONE_VAULT_ID),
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

beforeEach(() => {
  for (const spy of Object.values(numenCore)) spy.mockClear()
  numenCore.getRecoveryWordsState.mockResolvedValue({ isKept: false, isSaved: false })
  numenCore.readRecoveryWords.mockResolvedValue({ words: [] })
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
    expect(find(page, 'words-not-saved').exists()).toBe(false)
  })

  it('goes back to the vault from "Back"', async () => {
    const { page } = await openSync()

    expect(find(page, 'close-sync').text()).toBe('Back')
    await tap(page, 'close-sync')

    expect(page.emitted('close')).toHaveLength(1)
  })
})

describe('SyncPage creating an identity', () => {
  it('shows the 12 recovery words numbered in their order and keeps nothing yet', async () => {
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
    expect(numenCore.saveRecoveryWords).not.toHaveBeenCalled()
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
    expect(isInOrder(numenCore.copySensitiveText.mock.calls[0]?.[0].text ?? '', RECOVERY_WORDS)).toBe(true)
  })

  it('keeps the identity and the saved words behind the screen lock when the person continues', async () => {
    const { page, core } = await openSync()
    await tap(page, 'create-identity')

    await tick(page.get('[data-testid="words-saved"]'))
    await flushPromises()
    await tap(page, 'continue')

    expect(core.sent.created).toStrictEqual([[...RECOVERY_WORDS]])
    expect(core.getIdentity()).toBeDefined()
    expect(numenCore.saveRecoveryWords).toHaveBeenCalledWith({ words: [...RECOVERY_WORDS], isSaved: true })
    expect(findAll(page, 'recovery-word')).toHaveLength(0)
    expect(find(page, 'words-not-saved').exists()).toBe(false)
  })

  it('reminds that the recovery words are not saved when the person continues without marking them', async () => {
    const { page, core } = await openSync()
    await tap(page, 'create-identity')

    await tap(page, 'continue')

    expect(core.getIdentity()).toBeDefined()
    expect(numenCore.saveRecoveryWords).toHaveBeenCalledWith({ words: [...RECOVERY_WORDS], isSaved: false })
    expect(find(page, 'words-not-saved').text()).toBe('Recovery words not saved')
  })

  it('keeps showing the words with "Save" and "Copy" and says why when the phone cannot keep them', async () => {
    numenCore.saveRecoveryWords.mockRejectedValueOnce(new Error('the keystore is locked'))
    const { page } = await openSync()
    await tap(page, 'create-identity')

    await tap(page, 'continue')

    const shown = findAll(page, 'recovery-word')
    expect(shown).toHaveLength(12)
    shown.forEach((word, index) => {
      expect(word.text()).toContain(RECOVERY_WORDS[index])
    })
    expect(find(page, 'sync-screen').text()).toContain(
      'The recovery words could not be kept on this phone: the keystore is locked',
    )
    expect(find(page, 'continue').exists()).toBe(true)
    expect(find(page, 'show-words').exists()).toBe(false)
    expect(find(page, 'words-not-saved').exists()).toBe(false)

    await tap(page, 'save-words')
    await tap(page, 'copy-words')

    expect(isInOrder(numenCore.shareText.mock.calls[0]?.[0].text ?? '', RECOVERY_WORDS)).toBe(true)
    expect(isInOrder(numenCore.copySensitiveText.mock.calls[0]?.[0].text ?? '', RECOVERY_WORDS)).toBe(true)
  })

  it('tries keeping the words again on "Continue" and shows the identity once they are kept', async () => {
    numenCore.saveRecoveryWords.mockRejectedValueOnce(new Error('the keystore is locked'))
    const { page, core } = await openSync()
    await tap(page, 'create-identity')
    await tick(page.get('[data-testid="words-saved"]'))
    await flushPromises()

    await tap(page, 'continue')
    await tap(page, 'continue')

    expect(numenCore.saveRecoveryWords.mock.calls).toStrictEqual([
      [{ words: [...RECOVERY_WORDS], isSaved: true }],
      [{ words: [...RECOVERY_WORDS], isSaved: true }],
    ])
    expect(core.calls.createIdentity).toBe(1)
    expect(core.getIdentity()).toBeDefined()
    expect(findAll(page, 'recovery-word')).toHaveLength(0)
    expect(find(page, 'continue').exists()).toBe(false)
    expect(find(page, 'sync-screen').text()).not.toContain('could not be kept')
  })
})

describe('SyncPage showing the kept recovery words', () => {
  it('shows the 12 words after the screen lock passed', async () => {
    numenCore.getRecoveryWordsState.mockResolvedValue({ isKept: true, isSaved: true })
    numenCore.readRecoveryWords.mockResolvedValue({ words: [...RECOVERY_WORDS] })
    const { page } = await openSync({ hasIdentity: true })
    expect(findAll(page, 'recovery-word')).toHaveLength(0)

    expect(find(page, 'show-words').text()).toBe('Show recovery words')
    await tap(page, 'show-words')

    expect(numenCore.readRecoveryWords).toHaveBeenCalledTimes(1)
    const shown = findAll(page, 'recovery-word')
    expect(shown).toHaveLength(12)
    shown.forEach((word, index) => {
      expect(word.text()).toContain(RECOVERY_WORDS[index])
    })
  })

  it('shows no word when the screen lock does not pass', async () => {
    numenCore.getRecoveryWordsState.mockResolvedValue({ isKept: true, isSaved: true })
    numenCore.readRecoveryWords.mockRejectedValue(new Error('the screen lock was cancelled'))
    const { page } = await openSync({ hasIdentity: true })

    await tap(page, 'show-words')

    expect(findAll(page, 'recovery-word')).toHaveLength(0)
  })

  it('reminds while the kept words are not marked saved', async () => {
    numenCore.getRecoveryWordsState.mockResolvedValue({ isKept: true, isSaved: false })
    const { page } = await openSync({ hasIdentity: true })

    expect(find(page, 'words-not-saved').text()).toBe('Recovery words not saved')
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

    await enterText(page.get('[data-testid="recovery-words"]'), Array.from({ length: 12 }, () => 'zoo').join(' '))
    await flushPromises()
    await tap(page, 'restore')

    expect(find(page, 'invalid-words').text()).toBe('Some words are not valid.')
    expect(core.getIdentity()).toBeUndefined()
    expect(numenCore.saveRecoveryWords).not.toHaveBeenCalled()
  })

  it('counts the words and asks nothing of the core for 11 of them', async () => {
    const { page, core } = await openSync()
    await tap(page, 'restore-from-words')

    await enterText(page.get('[data-testid="recovery-words"]'), COMPUTER_WORDS.slice(0, 11).join(' '))
    await flushPromises()
    await page.get('[data-testid="restore"]').trigger('click')
    await flushPromises()

    expect(find(page, 'sync-screen').text()).toContain('11 of 12 words')
    expect(core.calls.startRestore).toBe(0)
  })

  it('restores the identity of the computer, keeps its words and lists the synced vaults', async () => {
    const { page, core } = await openSync({
      plugin: { ListRemoteVaults: { vaults: [createRemoteVault('Test')] } },
    })
    await tap(page, 'restore-from-words')

    await enterText(page.get('[data-testid="recovery-words"]'), COMPUTER_WORDS.join(' '))
    await flushPromises()
    await tap(page, 'restore')
    await vi.waitFor(() => expect(core.getIdentity()).toBeDefined(), { timeout: 5000 })
    await vi.waitFor(async () => {
      await flushPromises()
      expect(findAll(page, 'remote-vault')).toHaveLength(1)
    }, { timeout: 5000 })

    expect(core.sent.restored).toStrictEqual([{ words: [...COMPUTER_WORDS], confirmUnmarked: true }])
    expect(numenCore.saveRecoveryWords).toHaveBeenCalledWith({ words: [...COMPUTER_WORDS], isSaved: true })
    expect(find(page, 'words-not-saved').exists()).toBe(false)
  })
})

describe('SyncPage connecting the vault of the phone', () => {
  it('lists the synced vaults of the account by name', async () => {
    const { page, plugin } = await openSync({
      hasIdentity: true,
      plugin: { ListRemoteVaults: { vaults: [createRemoteVault('Test'), createRemoteVault('Work')] } },
    })
    await sendStatus(plugin)

    expect(findAll(page, 'remote-vault').map((row) => row.attributes('data-vault-name'))).toStrictEqual([
      'Test',
      'Work',
    ])
  })

  it('connects the vault of the phone to the synced vault when no note differs', async () => {
    const { page, plugin } = await openSync({
      hasIdentity: true,
      plugin: { ListRemoteVaults: { vaults: [createRemoteVault('Test')] }, PreviewConnect: { differCount: 0 } },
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
      hasIdentity: true,
      plugin: { ListRemoteVaults: { vaults: [createRemoteVault('Test')] }, PreviewConnect: { differCount: 1 } },
    })
    await sendStatus(plugin)

    await page.get('[data-testid="remote-vault"][data-vault-name="Test"] [data-testid="connect-vault"]').trigger('click')
    await flushPromises()

    expect(find(page, 'sync-screen').text()).toContain('1 note differs from the vault in the cloud. Get it anyway?')
    expect(plugin.getRequests('ConnectVault')).toHaveLength(0)

    await tap(page, 'confirm-connect')

    expect(plugin.getRequests('ConnectVault').map((request) => request.body)).toStrictEqual([
      { vaultId: PHONE_VAULT_ID, mode: 'existing', remoteId: 'remote-Test' },
    ])
  })

  it('makes a new synced vault of the vault of the phone', async () => {
    const { page, plugin } = await openSync({ hasIdentity: true })
    await sendStatus(plugin)

    await tap(page, 'new-synced-vault')

    expect(plugin.getRequests('ConnectVault').map((request) => request.body)).toStrictEqual([
      { vaultId: PHONE_VAULT_ID, mode: 'new' },
    ])
  })

  it('says why the synced vaults could not be listed and lists them again on "Try again"', async () => {
    const { page, plugin } = await openSync({
      hasIdentity: true,
      plugin: { ListRemoteVaults: new PluginRefusal('unavailable', 'the server is away', 503) },
    })
    await sendStatus(plugin)

    expect(find(page, 'sync-screen').text()).toContain('The cloud vaults could not be listed: the server is away')
    const retry = page.findAll('ion-button, button').find((button) => button.text() === 'Try again')
    expect(retry).toBeDefined()
    await retry?.trigger('click')
    await flushPromises()

    expect(plugin.getRequests('ListRemoteVaults').length).toBeGreaterThan(1)
  })
})

describe('SyncPage with a connected vault', () => {
  it('shows the vault as synced and offers no other connection', async () => {
    const { page, plugin } = await openSync({ hasIdentity: true })

    await sendStatus(plugin, { state: 'connected', remoteId: 'remote-Test' })

    expect(find(page, 'vault-status').text()).toBe('Synced')
    expect(find(page, 'new-synced-vault').exists()).toBe(false)
    expect(findAll(page, 'connect-vault')).toHaveLength(0)
  })

  it('shows the vault as syncing while it syncs', async () => {
    const { page, plugin } = await openSync({ hasIdentity: true })

    await sendStatus(plugin, { state: 'connected', remoteId: 'remote-Test', syncing: true })

    expect(find(page, 'vault-status').text()).toBe('Syncing…')
  })
})
