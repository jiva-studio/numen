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

async function getLabelOf(change: ReturnType<typeof createStatusChange>): Promise<string> {
  const plugin = createPluginFetch()
  const abort = new AbortController()
  const watching = createSyncApi(
    createPluginCaller('http://127.0.0.1:1', 't0ken', plugin.fetch),
    SYNC_SERVICE,
    () => PHONE_VAULT_ID,
  ).watchStatus(abort.signal)
  const first = watching.next()
  ;(await waitForStream(plugin)).send(change)
  const answer = await first
  abort.abort()
  if (answer.done === true) throw new Error(`the stream ended with ${String(answer.value)}`)
  return getSyncLabel(answer.value)
}

const connected = (overrides: Parameters<typeof createWireVault>[0] = {}) =>
  createWireVault({ state: 'connected', remoteId: 'remote-Test', ...overrides })

describe('getSyncLabel', () => {
  it.each([
    ['Synced', createStatusChange({ vaults: [connected()] })],
    ['Syncing…', createStatusChange({ vaults: [connected({ syncing: true })] })],
    ['Connecting…', createStatusChange({ isReachable: false, vaults: [connected()] })],
    ['Needs attention', createStatusChange({ vaults: [connected({ conflictCount: 2 })] })],
    [
      'Needs attention',
      createStatusChange({ vaults: [connected({ problem: 'the folder is gone' })] }),
    ],
    ['Paused', createStatusChange({ vaults: [connected({ pausedDeletions: { id: 'pause-1' } })] })],
    [
      'Not syncing',
      createStatusChange({
        items: [{ key: 'not-syncing', text: 'Sync needs a subscription' }],
        vaults: [connected()],
      }),
    ],
  ])('shows "%s"', async (label, change) => {
    expect(await getLabelOf(change)).toBe(label)
  })

  it('shows "Synced" while the phone lists no vault', async () => {
    expect(await getLabelOf(createStatusChange({ vaults: [] }))).toBe('Synced')
  })
})
