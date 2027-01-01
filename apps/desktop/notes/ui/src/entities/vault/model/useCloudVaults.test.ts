import { WIRE_ERROR_CODE } from '@numen/core-client'
import { setPluginLocales } from '@numen/plugin-host'
import { createTranslator } from '@numen/ui'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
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
  removeVaultCopy: vi.fn<RemoteVaultClient['removeVaultCopy']>(),
})

const REFUSED = {
  ok: false,
  error: {
    error: 'unavailable',
    message: 'not possible right now',
    reason: { text: 'error.deviceRemoved', params: { name: 'Laptop' } },
  },
} as const

beforeEach(() => {
  setPluginLocales(
    [
      {
        id: 'org.example.cloud',
        capabilities: ['vault.provider'],
        locales: { en: '{"error.deviceRemoved":"{name} was removed from the account."}' },
      },
    ],
    createTranslator,
  )
})

afterEach(() => setPluginLocales([], createTranslator))

describe('createRemoteVaults', () => {
  it('answers a refused listing as a failure with the reason of the provider', async () => {
    const remote = createRemoteVaults(createClient(async () => REFUSED))

    expect(await remote.list()).toStrictEqual({
      ok: false,
      error: 'Laptop was removed from the account.',
      isRefused: true,
    })
  })

  it('answers a refused opening with the reason of the provider', async () => {
    const client = {
      ...createClient(async () => ({ ok: true, value: [] })),
      openRemoteVault: vi.fn<RemoteVaultClient['openRemoteVault']>(async () => REFUSED),
    }

    expect(await createRemoteVaults(client).open('r-1', '/vaults/Sea')).toStrictEqual({
      ok: false,
      error: 'Laptop was removed from the account.',
    })
  })

  it.each([
    [WIRE_ERROR_CODE.VAULT_OVERLAPS, 'folder is inside a vault already added, or contains one'],
    [WIRE_ERROR_CODE.UNAVAILABLE, 'service unavailable'],
  ])('answers a refused opening with the text of the code %s', async (code, text) => {
    const client = {
      ...createClient(async () => ({ ok: true, value: [] })),
      openRemoteVault: vi.fn<RemoteVaultClient['openRemoteVault']>(async () => ({
        ok: false,
        error: { error: 'failed', message: 'the core refused the path', code },
      })),
    }

    expect(await createRemoteVaults(client).open('r-1', '/vaults/Sea')).toStrictEqual({
      ok: false,
      error: text,
    })
  })

  it('reports a dropped request as a failure', async () => {
    const remote = createRemoteVaults(
      createClient(async () => {
        throw new Error('connection reset')
      }),
    )

    expect(await remote.list()).toMatchObject({ ok: false })
  })
})

describe('useCloudVaults', () => {
  it('discards a delayed reply when the account or server changes during a refresh', async () => {
    let scope = 'first'
    const list = vi.fn<RemoteVaultClient['listRemoteVaults']>().mockImplementation(async () => {
      scope = 'other'
      return {
        ok: true,
        value: [{ remoteId: 'aa11', name: 'Books', sizeBytes: 2048, vaultId: '' }],
      }
    })
    const cloud = useCloudVaults(createRemoteVaults(createClient(list)), async () => scope)

    await cloud.refresh()
    expect(cloud.all.value).toStrictEqual([])
  })

  it('keeps the last list through a dropped refresh and removes it on a successful empty reply', async () => {
    const list = vi
      .fn<RemoteVaultClient['listRemoteVaults']>()
      .mockResolvedValueOnce({
        ok: true,
        value: [
          { remoteId: 'aa11', name: 'Books', sizeBytes: 2048, vaultId: '' },
          { remoteId: 'bb22', name: 'Garden', sizeBytes: 4096, vaultId: 'local-2' },
        ],
      })
      .mockRejectedValueOnce(new Error('connection reset'))
      .mockResolvedValueOnce({ ok: true, value: [] })
    const cloud = useCloudVaults(createRemoteVaults(createClient(list)))

    await cloud.refresh()
    await cloud.refresh()
    expect(cloud.fresh.value.map((vault) => vault.name)).toStrictEqual(['Books'])
    await cloud.refresh()
    expect(cloud.all.value).toStrictEqual([])
  })

  it('keeps the reason the provider gives for not listing the cloud vaults', async () => {
    const list = vi
      .fn<RemoteVaultClient['listRemoteVaults']>()
      .mockResolvedValueOnce({
        ok: true,
        value: [{ remoteId: 'aa11', name: 'Books', sizeBytes: 2048, vaultId: '' }],
      })
      .mockResolvedValueOnce(REFUSED)
    const cloud = useCloudVaults(createRemoteVaults(createClient(list)))

    await cloud.refresh()
    await cloud.refresh()

    expect(cloud.all.value).toStrictEqual([])
    expect(cloud.problem.value).toBe('Laptop was removed from the account.')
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

describe('useCloudVaults refresh during a running refresh', () => {
  it('lists once more after the running refresh, and shows the later list', async () => {
    let answerFirst: () => void = () => undefined
    const listRemoteVaults = vi
      .fn<RemoteVaultClient['listRemoteVaults']>()
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            answerFirst = () => resolve({ ok: true, value: [] })
          }),
      )
      .mockResolvedValue({
        ok: true,
        value: [{ remoteId: 'bb22', name: 'Garden', sizeBytes: 4096, vaultId: '' }],
      })
    const cloud = useCloudVaults(createRemoteVaults(createClient(listRemoteVaults)))

    const running = cloud.refresh()
    await cloud.refresh()
    await cloud.refresh()
    answerFirst()
    await running

    expect(listRemoteVaults).toHaveBeenCalledTimes(2)
    expect(cloud.fresh.value.map((vault) => vault.name)).toStrictEqual(['Garden'])
  })
})
