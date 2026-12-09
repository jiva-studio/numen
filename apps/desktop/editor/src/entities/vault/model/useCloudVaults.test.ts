import { describe, expect, it, vi } from 'vitest'
import type { WindowClients } from '@/shared/api/clients'
import { createRemoteVaults } from '../api/remoteVaults'
import { useCloudVaults } from './useCloudVaults'

type RemoteVaultClient = WindowClients['remoteVaults']

const createClient = (
  listRemoteVaults: RemoteVaultClient['listRemoteVaults'],
): RemoteVaultClient => ({
  listRemoteVaults,
  suggestVaultPath: vi.fn<RemoteVaultClient['suggestVaultPath']>(),
  openRemoteVault: vi.fn<RemoteVaultClient['openRemoteVault']>(),
})

describe('useCloudVaults', () => {
  it('keeps the reason the provider gives for not listing the cloud vaults', async () => {
    const cloud = useCloudVaults(
      createRemoteVaults(
        createClient(async () => ({
          ok: false,
          error: { error: 'unavailable', message: 'This device was removed from the account.' },
        })),
      ),
    )

    await cloud.refresh()

    expect(cloud.all.value).toStrictEqual([])
    expect(cloud.problem.value).toBe('This device was removed from the account.')
  })

  it('clears the reason once the cloud vaults are listed', async () => {
    const listRemoteVaults = vi
      .fn<RemoteVaultClient['listRemoteVaults']>()
      .mockResolvedValueOnce({
        ok: false,
        error: { error: 'unavailable', message: 'Sign in again.' },
      })
      .mockResolvedValueOnce({
        ok: true,
        value: [{ remoteId: 'aa11', name: 'Recipes', sizeBytes: 2048, vaultId: '' }],
      })
    const cloud = useCloudVaults(createRemoteVaults(createClient(listRemoteVaults)))

    await cloud.refresh()
    await cloud.refresh()

    expect(cloud.problem.value).toBe('')
    expect(cloud.fresh.value.map((vault) => vault.name)).toStrictEqual(['Recipes'])
  })
})
