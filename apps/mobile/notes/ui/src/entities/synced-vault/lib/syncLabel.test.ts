/**
 * The words the phone shows for the sync of its vault: the phases of the sync badge of the computer.
 */
import { describe, expect, it } from 'vitest'
import { createSyncApi, getSyncLabel } from '@/entities/synced-vault'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createPluginFetch, waitForStream } from '@/shared/testing/pluginFetch'
import {
  PHONE_VAULT_ID,
  SYNC_SERVICE,
  createStatusChange,
  createWireVault,
} from '@/shared/testing/syncWire'

async function getLabelsOf(vault: Parameters<typeof createWireVault>[0]) {
  const plugin = createPluginFetch()
  const abort = new AbortController()
  const watching = createSyncApi(
    createPluginCaller('http://127.0.0.1:1', 't0ken', plugin.fetch),
    SYNC_SERVICE,
    () => PHONE_VAULT_ID,
  ).watchStatus(abort.signal)
  const first = watching.next()
  const vaults = [createWireVault({ state: 'connected', remoteId: 'remote-Test', ...vault })]
  ;(await waitForStream(plugin)).send(createStatusChange({ vaults }))
  const answer = await first
  abort.abort()
  const shown = answer.done === true ? undefined : answer.value.vault
  if (shown === undefined) throw new Error('the stream sent no vault of the phone')
  return { label: getSyncLabel(shown), timed: getSyncLabel(shown, true) }
}

describe('getSyncLabel', () => {
  it.each([
    ['notSyncing', 'Not syncing'],
    ['waiting', 'Connecting…'],
    ['updatingKey', 'Updating Sync key'],
    ['paused', 'Paused'],
    ['conflict', 'Needs attention'],
    ['syncing', 'Syncing…'],
  ] as const)('says the phase %s as "%s", with no time', async (phase, label) => {
    const vault = { phase, lastSyncedAt: '2026-12-21T09:40:00' }

    expect(await getLabelsOf(vault)).toStrictEqual({ label, timed: label })
  })

  it('says when a synced vault last synced where a time is asked for', async () => {
    const vault = { phase: 'synced', lastSyncedAt: '2026-12-21T09:40:00' } as const

    expect(await getLabelsOf(vault)).toStrictEqual({ label: 'Synced', timed: 'Synced at 09:40' })
  })

  it('says "Synced" of a synced vault with no time of its last sync', async () => {
    expect(await getLabelsOf({ phase: 'synced' })).toStrictEqual({
      label: 'Synced',
      timed: 'Synced',
    })
  })
})
