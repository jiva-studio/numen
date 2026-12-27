import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import type { RemoteVault, Vault, VaultsClient } from '../api/vaults'
import GetVaultDialog from './GetVaultDialog.vue'
import { NO_TRANSFER } from '../../testing/vaultFixture'

const remote: RemoteVault[] = [
  { remoteId: 'aa11', name: 'Work', isConnected: false, sizeBytes: 1 },
  { remoteId: 'bb22', name: 'Recipes', isConnected: false, sizeBytes: 2 },
]
const free: Vault = {
  id: 'Plain',
  name: 'Plain',
  path: '/vaults/Plain',
  state: 'notConnected',
  lastSyncedAt: '',
  conflictCount: 0,
  remoteId: '',
  ...NO_TRANSFER,
  problem: '',
}

const createClient = () => ({
  listVaults: vi.fn<VaultsClient['listVaults']>(() => Promise.resolve({ vaults: [free] })),
  listRemoteVaults: vi.fn<VaultsClient['listRemoteVaults']>(() =>
    Promise.resolve({ vaults: remote }),
  ),
  getConnectPreview: vi.fn<VaultsClient['getConnectPreview']>(() =>
    Promise.resolve({ differCount: 0 }),
  ),
  resolveDeletions: vi.fn<VaultsClient['resolveDeletions']>(() => Promise.resolve()),
  connectVault: vi.fn<VaultsClient['connectVault']>(() => Promise.resolve()),
  stopSyncingVault: vi.fn<VaultsClient['stopSyncingVault']>(() => Promise.resolve()),
  deleteCloudVault: vi.fn<VaultsClient['deleteCloudVault']>(() => Promise.resolve()),
  getStatus: vi.fn<VaultsClient['getStatus']>(() =>
    Promise.resolve({
      hasIdentity: true,
      isSyncChosen: true,
      isReachable: true,
      stopReason: '',
      subscriptionChanges: 0,
      catalogChanges: 0,
    }),
  ),
})

afterEach(() => {
  document.body.innerHTML = ''
})

describe('GetVaultDialog with a cloud vault chosen beforehand', () => {
  it('connects nothing until the person confirms, then connects the chosen cloud vault', async () => {
    const client = createClient()
    const wrapper = mount(GetVaultDialog, {
      attachTo: document.body,
      props: { client, remoteId: 'bb22' },
    })
    await flushPromises()

    expect(client.connectVault).not.toHaveBeenCalled()
    expect(client.getConnectPreview).not.toHaveBeenCalled()

    const button = [...document.body.querySelectorAll('button')].find((one) =>
      one.textContent.includes('Get vault'),
    )
    button?.click()
    await flushPromises()

    expect(client.connectVault).toHaveBeenCalledExactlyOnceWith({
      vaultId: 'Plain',
      mode: 'existing',
      remoteId: 'bb22',
    })
    expect(wrapper.emitted('close')).toHaveLength(1)
  })
})
