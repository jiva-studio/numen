/**
 * What the menu of a vault offers and does, over the real calls to the core, Numen Sync and Numen Account; each
 * test sets their answers.
 */
import { describe, expect, it, vi } from 'vitest'
import { NOTE_ERROR_CODE } from '@numen/core-client'
import { createIdentityApi } from '@/entities/identity'
import { createSyncApi, createVaultSync } from '@/entities/synced-vault'
import { createVaultApi, type Vault } from '@/entities/vault'
import { createPluginCaller } from '@/shared/api/pluginService'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { createWireIdentity } from '@/shared/testing/identityWire'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { createPluginFetch, PluginRefusal } from '@/shared/testing/pluginFetch'
import { SYNC_SERVICE, createWireVault, type WireVault } from '@/shared/testing/syncWire'
import {
  BOOKS,
  FIRST,
  GARDEN,
  createScriptedVaultClients,
  type VaultAnswer,
} from '@/shared/testing/vaultsWire'
import { createStorySubscription } from '@/testing/subscription'
import { useVaultActions } from './useVaultActions'
import { useVaultSwitch } from './useVaultSwitch'

const NO_NETWORK = new PluginRefusal('unavailable', 'no network', 503)

interface PhoneSetup {
  readonly state?: WireVault['state']
  readonly plan?: 'none' | 'active' | 'readOnly'
  readonly hasIdentity?: boolean
  readonly vaults?: readonly { id: string; name: string; path: string }[]
  readonly copyId?: string
  readonly answers?: Parameters<typeof createPluginFetch>[0]
}

async function openMenu(setup: PhoneSetup = {}) {
  const { state = 'notConnected', plan = 'active', hasIdentity = true } = setup
  const shown: { vault: typeof FIRST | typeof GARDEN } = { vault: FIRST }
  const core = {
    getVaultState: vi.fn<VaultAnswer<'getVaultState'>>(() => shown.vault),
    listVaults: vi.fn<VaultAnswer<'listVaults'>>(() => ({
      vaults: [...(setup.vaults ?? [FIRST, GARDEN])],
    })),
    openVault: vi.fn<VaultAnswer<'openVault'>>(({ id }) => {
      shown.vault = id === GARDEN.id ? GARDEN : FIRST
      return {}
    }),
    renameVault: vi.fn<VaultAnswer<'renameVault'>>(() => ({})),
    removeVault: vi.fn<VaultAnswer<'removeVault'>>(() => ({})),
    removeVaultCopy: vi.fn<VaultAnswer<'removeVaultCopy'>>(() => ({})),
    listRemoteVaults: vi.fn<VaultAnswer<'listRemoteVaults'>>(() => ({ vaults: [BOOKS] })),
    getIdentity: vi.fn<VaultAnswer<'getIdentity'>>(() =>
      hasIdentity ? { identity: createWireIdentity() } : {},
    ),
  }
  const clients = createScriptedVaultClients(core)
  const plugin = createPluginFetch({
    ListVaults: { vaults: [createWireVault({ id: FIRST.id, state, remoteId: 'remote-first' })] },
    ConnectVault: {},
    StopSyncingVault: {},
    ...setup.answers,
  })
  const plugins = createPluginCaller('http://127.0.0.1:41234', 't0ken', plugin.fetch)
  const identity = createIdentityApi(clients.identity)
  const vaults = createVaultApi(clients, '/data')
  const subscription = createStorySubscription(identity, plan)
  await subscription.read()
  const opened: Vault[] = []
  const renamed: Vault[] = []
  const failures: ActionFailure[] = []
  const actions = useVaultActions({
    vaults,
    sync: createVaultSync(
      createSyncApi(plugins, SYNC_SERVICE, () => FIRST.id),
      createMemoryStorage({ [`numen.vault-copy.${FIRST.id}`]: setup.copyId ?? '' }),
    ),
    subscription,
    switcher: useVaultSwitch(vaults, identity, (vault) => opened.push(vault)),
    getPhone: () => ({
      hasIdentity,
      vaultCount: (setup.vaults ?? [FIRST, GARDEN]).length,
      awayIds: [BOOKS.remoteId],
    }),
    onRenamed: (vault) => renamed.push(vault),
    onFailure: (failure) => failures.push(failure),
  })
  await actions.open(FIRST)
  return { actions, core, plugin, opened, renamed, failures }
}

const readItems = ({ actions }: Awaited<ReturnType<typeof openMenu>>) =>
  actions.items.value.map(({ text }) => text)

describe('the menu of a vault', () => {
  it.each<[string, PhoneSetup, readonly string[]]>([
    [
      'a vault that syncs',
      { state: 'connected' },
      ['Rename', 'Turn off sync', 'Remove from this phone'],
    ],
    ['a vault that does not sync', {}, ['Rename', 'Turn on sync', 'Delete vault']],
    ['a phone without an identity', { hasIdentity: false }, ['Rename', 'Delete vault']],
    ['an identity without a plan', { plan: 'none' }, ['Rename', 'Delete vault']],
    ['an expired plan', { plan: 'readOnly' }, ['Rename', 'Delete vault']],
    [
      'a vault that syncs with an expired plan',
      { plan: 'readOnly', state: 'connected' },
      ['Rename', 'Turn off sync', 'Remove from this phone'],
    ],
    ['the only vault of the phone', { vaults: [FIRST] }, ['Rename', 'Turn on sync']],
    ['a vault another person shares', { state: 'received' }, ['Rename', 'Remove from this phone']],
    ['a vault whose sync cannot be read', { answers: { ListVaults: NO_NETWORK } }, ['Rename']],
  ])('offers what can be done with %s', async (_name, setup, items) => {
    expect(readItems(await openMenu(setup))).toStrictEqual(items)
  })

  it.each<[string, PhoneSetup, string]>([
    [
      'stays in the cloud',
      { state: 'connected' },
      'The vault is removed from this phone. It stays in the cloud and on your other devices.',
    ],
    [
      'is only on the phone',
      {},
      'The vault and all its notes are deleted. They are only on this phone and cannot be restored.',
    ],
    [
      'has a copy in the cloud from before its sync was turned off',
      { copyId: BOOKS.remoteId },
      'The vault is deleted from this phone. Its copy in the cloud stays, without the changes made since sync was turned off.',
    ],
  ])('says before the removal that the vault %s', async (_name, setup, hint) => {
    const { actions } = await openMenu(setup)

    expect(actions.removal.value.hint).toBe(hint)
  })
})

describe('an action of the menu', () => {
  it('renames the vault', async () => {
    const { actions, core, renamed, failures } = await openMenu()

    await actions.acts.rename('Allotment')

    expect(core.renameVault.mock.calls.map(([{ id, name }]) => ({ id, name }))).toStrictEqual([
      { id: FIRST.id, name: 'Allotment' },
    ])
    expect(renamed).toStrictEqual([{ id: FIRST.id, name: 'Allotment' }])
    expect(failures).toStrictEqual([])
  })

  it('reports a name another vault has', async () => {
    const { actions, core, renamed, failures } = await openMenu()
    core.renameVault.mockReturnValue({ error: NOTE_ERROR_CODE.ALREADY_EXISTS })

    await actions.acts.rename('Garden')

    expect(renamed).toStrictEqual([])
    expect(failures).toStrictEqual([
      { title: 'Vault “numen” not renamed', reason: 'Another vault has this name' },
    ])
  })

  it.each([
    ['connected', 'StopSyncingVault'],
    ['notConnected', 'ConnectVault'],
  ] as const)('switches the sync of a vault that is %s', async (state, method) => {
    const { actions, plugin, failures } = await openMenu({ state })

    await actions.acts.switchSync()

    expect(plugin.getRequests(method)).toHaveLength(1)
    expect(failures).toStrictEqual([])
  })

  it.each([
    ['connected', 'Sync not turned off'],
    ['notConnected', 'Sync not turned on'],
  ] as const)('reports that the sync of a vault %s was not switched', async (state, title) => {
    const { actions, failures } = await openMenu({
      state,
      answers: { ConnectVault: NO_NETWORK, StopSyncingVault: NO_NETWORK },
    })

    await actions.acts.switchSync()

    expect(failures).toStrictEqual([{ title, reason: 'No network' }])
  })

  it('deletes a vault that does not sync with its folder, after another one is opened', async () => {
    const { actions, core, opened, failures } = await openMenu()

    await actions.acts.remove()

    expect(core.openVault).toHaveBeenCalledBefore(core.removeVault)
    expect(core.removeVault.mock.calls.map(([sent]) => sent)).toMatchObject([
      { id: FIRST.id, isFolderTrashed: true },
    ])
    expect(core.removeVaultCopy).not.toHaveBeenCalled()
    expect(opened).toStrictEqual([{ id: GARDEN.id, name: GARDEN.name }])
    expect(failures).toStrictEqual([])
  })

  it('removes a vault that syncs as a copy of the synced one', async () => {
    const { actions, core } = await openMenu({ state: 'connected' })

    await actions.acts.remove()

    expect(core.removeVaultCopy.mock.calls.map(([{ vaultId }]) => vaultId)).toStrictEqual([
      FIRST.id,
    ])
    expect(core.removeVault).not.toHaveBeenCalled()
  })

  it('opens the vault again and says why when it could not be deleted', async () => {
    const { actions, core, opened, failures } = await openMenu()
    core.removeVault.mockReturnValue({ error: NOTE_ERROR_CODE.UNREADABLE })

    await actions.acts.remove()

    expect(core.openVault.mock.calls.map(([{ id }]) => id)).toStrictEqual([GARDEN.id, FIRST.id])
    expect(opened).toStrictEqual([])
    expect(failures).toStrictEqual([
      { title: 'Vault “numen” not removed', reason: 'The folder cannot be read' },
    ])
  })
})
