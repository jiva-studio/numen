/**
 * What the notes say of a vault with no notes on the phone: Numen Sync is read through its real calls from a stand-in
 * for `fetch`, and the files through the real clients from a core held in memory.
 */
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { setPluginLocales } from '@numen/plugin-host'
import { createTranslator } from '@numen/ui'
import { createSyncApi } from '@/entities/synced-vault'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { PluginRefusal, createPluginFetch, waitForStream } from '@/shared/testing/pluginFetch'
import {
  SYNC_SERVICE,
  createStatusChange,
  createWireVault,
  type WireVault,
} from '@/shared/testing/syncWire'
import { createVaultStream } from '@/shared/testing/vaultStream'
import { EMPTY_VAULTS, NO_PLUGINS, agent, createStoryPhone } from '@/testing/home'
import HomeScreen from './HomeScreen.vue'

const PEAS = { path: 'Peas.md', title: 'Peas', folder: '', kind: 'text', isNote: true, isAbsent: false } as const

const NO_NOTES = 'No notes in this vault'
const DOWNLOADING = 'Downloading notes…'
const NOT_DOWNLOADED = 'not downloaded'

async function openEmptyVault(plugin = createPluginFetch()) {
  const phone = createStoryPhone({}, EMPTY_VAULTS)
  const vault = phone.getVault()
  const changes = createVaultStream()
  const listed: (typeof PEAS)[] = []
  const home = mount(HomeScreen, {
    attachTo: document.body,
    props: {
      vault,
      notes: phone.notes,
      files: { ...phone.files, listVaultFiles: () => Promise.resolve([...listed]) },
      menu: {
        vaults: phone.vaults,
        health: phone.health,
        usage: phone.usage,
        subscription: phone.subscription,
      },
      identity: phone.identity,
      watchVault: changes.watch,
      syncStatus: createSyncApi(
        createPluginCaller('http://127.0.0.1:1', 't0ken', plugin.fetch),
        SYNC_SERVICE,
        () => vault.id,
      ),
      agent,
      plugins: NO_PLUGINS,
      device: {
        timer: { start: () => 0, stop: () => undefined },
        keyboard: { getInset: () => 0, watch: () => () => undefined },
        storage: createMemoryStorage(),
      },
    },
  })
  await flushPromises()
  const readNotes = (): string => home.get('.notes-view').text()
  const tell = async (state: Partial<WireVault>, status: Parameters<typeof createStatusChange>[0] = {}) => {
    const stream = await waitForStream(plugin, Math.max(plugin.streams.length, 1))
    stream.send(createStatusChange({ ...status, vaults: [createWireVault({ id: vault.id, ...state })] }))
    await flushPromises()
  }
  return { vault, changes, listed, readNotes, tell }
}

enableAutoUnmount(afterEach)

beforeEach(() => {
  setPluginLocales(
    [
      {
        id: SYNC_SERVICE,
        locales: {
          en: '{"error.unreachable": "Check your internet connection.", "health.serverBusyWait": "Numen tries again in {minutes} minutes.", "health.signInFailed": "Could not sign in"}',
        },
      },
    ],
    createTranslator,
  )
})

afterEach(() => {
  setPluginLocales([], createTranslator)
})

describe('the notes of a vault with no notes on the phone', () => {
  it('say that a synced vault is downloading until its first notes appear', async () => {
    const home = await openEmptyVault()
    expect(home.readNotes()).not.toContain(NO_NOTES)

    await home.tell({ state: 'connected', phase: 'synced' })
    expect(home.readNotes()).toContain(DOWNLOADING)
    expect(home.readNotes()).not.toContain(NO_NOTES)

    home.listed.push(PEAS)
    home.changes.send({ paths: ['Peas.md'], renamed: [] })
    await flushPromises()
    expect(home.readNotes()).toContain('Peas')
    expect(home.readNotes()).not.toContain(DOWNLOADING)
  })

  it('say that a synced vault has none once the download ended', async () => {
    const home = await openEmptyVault()
    await home.tell({ state: 'connected', phase: 'syncing' })

    await home.tell({ state: 'connected', lastSyncedAt: '2026-12-30T09:40:00Z' })

    expect(home.readNotes()).toContain(NO_NOTES)
    expect(home.readNotes()).not.toContain(DOWNLOADING)
  })

  it('show the notes the download brought when it ends before the vault tells of them', async () => {
    const home = await openEmptyVault()
    await home.tell({ state: 'connected', phase: 'syncing' })
    home.listed.push(PEAS)

    await home.tell({ state: 'connected', lastSyncedAt: '2026-12-30T09:40:00Z' })

    expect(home.readNotes()).toContain('Peas')
    expect(home.readNotes()).not.toContain(NO_NOTES)
  })

  it('say that a vault that is not synced has none', async () => {
    const home = await openEmptyVault()

    await home.tell({ state: 'notConnected' })

    expect(home.readNotes()).toContain(NO_NOTES)
  })

  it('say that the vault has none on a phone whose Numen Sync does not answer', async () => {
    const home = await openEmptyVault(
      createPluginFetch({ WatchStatus: new PluginRefusal('unavailable', 'not running', 503) }),
    )

    expect(home.readNotes()).toContain(NO_NOTES)
  })

  it.each([
    ['the last attempt', { failure: 'error.unreachable' }, {}, 'Check your internet connection.'],
    [
      'a busy server',
      { failure: 'health.serverBusyWait', failureParams: { minutes: '2' } },
      {},
      'Numen tries again in 2 minutes.',
    ],
    ['a sync that is stopped', {}, { stopReason: 'health.signInFailed' }, 'Could not sign in'],
  ])('give the reason of %s when the first download fails', async (_from, vault, status, reason) => {
    const home = await openEmptyVault()

    await home.tell({ state: 'connected', ...vault }, status)

    expect(home.readNotes()).toContain(`${home.vault.name}” ${NOT_DOWNLOADED}`)
    expect(home.readNotes()).toContain(reason)
    expect(home.readNotes()).not.toContain(NO_NOTES)
  })
})
