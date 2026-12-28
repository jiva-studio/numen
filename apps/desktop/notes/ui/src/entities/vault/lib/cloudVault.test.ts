import { describe, expect, it } from 'vitest'
import { findCloudRemoteId, getCloudRowId, selectNewCloudVaults } from './cloudVault'

const remote = (remoteId: string, vaultId: string) => ({
  remoteId,
  name: remoteId,
  sizeBytes: 1,
  vaultId,
})

describe('the cloud vaults on show', () => {
  it('leave out a vault that is connected to a vault of this device', () => {
    const shown = selectNewCloudVaults([remote('a', ''), remote('b', 'local-b')])

    expect(shown.map((one) => one.remoteId)).toStrictEqual(['a'])
  })

  it('give a row an id that no local vault has, and read the vault back from it', () => {
    expect(findCloudRemoteId(getCloudRowId('hare'))).toBe('hare')
    expect(findCloudRemoteId('3f2a-local-vault')).toBe('')
  })
})
