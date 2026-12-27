import { describe, expect, it, vi } from 'vitest'
import { shallowRef } from 'vue'
import type { StatusChange, Vault } from '../api/vaults'
import { NO_TRANSFER } from '../../testing/vaultFixture'
import { createSyncedFlags } from './syncedFlags'

const vault = (id: string, state: Vault['state']): Vault => ({
  id,
  name: id,
  path: `/${id}`,
  state,
  lastSyncedAt: '',
  remoteId: `remote-${id}`,
  conflictCount: 0,
  ...NO_TRANSFER,
  problem: '',
})

const answer = (hasIdentity: boolean, vaults: readonly Vault[] = []): StatusChange => ({
  status: {
    hasIdentity,
    isSyncChosen: hasIdentity,
    isReachable: hasIdentity,
    stopReason: '',
    subscriptionChanges: 0,
    catalogChanges: 0,
  },
  phase: 'synced',
  vaults,
})

const setup = (first: StatusChange | undefined, vaultIds = ['sea', 'hill', 'lake']) => {
  const change = shallowRef<StatusChange | undefined>(first)
  const setFlag = vi.fn<(vaultId: string, key: string, value: boolean) => void>()
  const onIdentityChange = vi.fn<() => void>()
  let vaultsChanged = (): void => undefined
  const ids = { current: vaultIds }
  const synced = createSyncedFlags({
    store: { change },
    flags: { setFlag },
    getVaultIds: () => ids.current,
    onVaultsChange: (listener) => {
      vaultsChanged = listener
      return () => undefined
    },
    onIdentityChange,
  })
  return { change, setFlag, onIdentityChange, synced, ids, changeVaults: () => vaultsChanged() }
}

const getSyncFlagCalls = (setFlag: ReturnType<typeof setup>['setFlag']) =>
  setFlag.mock.calls.filter((one) => one[1] === 'isSynced')

describe('the isSynced flag of the vaults', () => {
  it('is true for a connected vault and false for any other vault of the window', () => {
    const { setFlag } = setup(
      answer(true, [vault('sea', 'connected'), vault('hill', 'notConnected')]),
    )

    expect(getSyncFlagCalls(setFlag)).toStrictEqual([
      ['sea', 'isSynced', true],
      ['hill', 'isSynced', false],
      ['lake', 'isSynced', false],
    ])
  })

  it('is set on no vault before the status arrives', () => {
    const { setFlag } = setup(undefined)

    expect(setFlag).not.toHaveBeenCalled()
  })

  it('is set again only on the vault whose value changes', () => {
    const { change, setFlag } = setup(answer(true, [vault('sea', 'connected')]))
    setFlag.mockClear()

    change.value = answer(true, [vault('sea', 'connected'), vault('hill', 'connected')])

    expect(setFlag.mock.calls).toStrictEqual([['hill', 'isSynced', true]])
  })

  it('is set on a vault the window opens later', () => {
    const { setFlag, ids, changeVaults } = setup(answer(true, [vault('pond', 'connected')]))
    setFlag.mockClear()

    ids.current = ['sea', 'hill', 'lake', 'pond']
    changeVaults()

    expect(setFlag.mock.calls).toStrictEqual([
      ['pond', 'hasIdentity', true],
      ['pond', 'isSynced', true],
    ])
  })

  it('stops following the status once stopped', () => {
    const { change, setFlag, synced } = setup(answer(true))
    synced.stop()
    setFlag.mockClear()

    change.value = answer(true, [vault('sea', 'connected')])

    expect(setFlag).not.toHaveBeenCalled()
  })
})

describe('the change of the identity of this device', () => {
  it('calls onIdentityChange once with the first status of the identity of the device', () => {
    const { change, onIdentityChange } = setup(answer(true))

    change.value = answer(true, [vault('sea', 'connected')])

    expect(onIdentityChange).toHaveBeenCalledTimes(1)
  })

  it('calls onIdentityChange when the identity is deleted, and again when one is made', () => {
    const { change, onIdentityChange, setFlag } = setup(answer(true))
    onIdentityChange.mockClear()

    change.value = answer(false)
    expect(onIdentityChange).toHaveBeenCalledTimes(1)
    expect(setFlag).toHaveBeenCalledWith('sea', 'hasIdentity', false)

    change.value = answer(true)
    expect(onIdentityChange).toHaveBeenCalledTimes(2)
  })
})
