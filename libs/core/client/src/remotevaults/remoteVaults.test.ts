import { describe, expect, it } from 'vitest'
import { create } from '@bufbuild/protobuf'
import { Code, ConnectError } from '@connectrpc/connect'
import {
  ErrorCode as ProtoErrorCode,
  OpenRemoteVaultResponseSchema,
  RemoveVaultCopyResponseSchema,
  RemoteVaultSchema,
  RemoteVaultServiceListRemoteVaultsResponseSchema,
  SuggestVaultPathResponseSchema,
} from '@numen/protocol'
import { createRemoteVaultClient, type RemoteVaultCalls } from './remoteVaults'

const createCalls = (overrides: Partial<RemoteVaultCalls> = {}): RemoteVaultCalls => ({
  listRemoteVaults: () =>
    Promise.resolve(
      create(RemoteVaultServiceListRemoteVaultsResponseSchema, {
        vaults: [
          create(RemoteVaultSchema, {
            remoteId: 'r-1',
            name: 'Notes',
            sizeBytes: 2048n,
            vaultId: 'v-1',
          }),
          create(RemoteVaultSchema, { remoteId: 'r-2', name: 'Books' }),
        ],
      }),
    ),
  suggestVaultPath: () =>
    Promise.resolve(
      create(SuggestVaultPathResponseSchema, {
        folder: '/docs',
        path: '/docs/Notes 2',
        isTaken: true,
      }),
    ),
  openRemoteVault: () => Promise.resolve(create(OpenRemoteVaultResponseSchema, { vaultId: 'v-9' })),
  removeVaultCopy: () => Promise.resolve(create(RemoveVaultCopyResponseSchema, {})),
  ...overrides,
})

describe('createRemoteVaultClient', () => {
  it('lists the remote vaults with their sizes and the vaults they are connected to', async () => {
    const result = await createRemoteVaultClient(createCalls()).listRemoteVaults()

    expect(result).toEqual({
      ok: true,
      value: [
        { remoteId: 'r-1', name: 'Notes', sizeBytes: 2048, vaultId: 'v-1' },
        { remoteId: 'r-2', name: 'Books', sizeBytes: 0, vaultId: '' },
      ],
    })
  })

  it('reads the suggested folder, path and whether the name is taken', async () => {
    const sent: unknown[] = []
    const client = createRemoteVaultClient(
      createCalls({
        suggestVaultPath: (request) => {
          sent.push(request)
          return Promise.resolve(
            create(SuggestVaultPathResponseSchema, {
              folder: '/docs',
              path: '/docs/Notes 2',
              isTaken: true,
            }),
          )
        },
      }),
    )

    const result = await client.suggestVaultPath('Notes')

    expect(sent).toEqual([{ name: 'Notes', folder: '' }])
    expect(result).toEqual({
      ok: true,
      value: { folder: '/docs', path: '/docs/Notes 2', isTaken: true },
    })
  })

  it('asks for the name in the chosen folder', async () => {
    const sent: unknown[] = []
    const client = createRemoteVaultClient(
      createCalls({
        suggestVaultPath: (request) => {
          sent.push(request)
          return Promise.resolve(
            create(SuggestVaultPathResponseSchema, {
              folder: '/music',
              path: '/music/Notes 2',
              isTaken: true,
            }),
          )
        },
      }),
    )

    const result = await client.suggestVaultPath('Notes', '/music')

    expect(sent).toEqual([{ name: 'Notes', folder: '/music' }])
    expect(result).toEqual({
      ok: true,
      value: { folder: '/music', path: '/music/Notes 2', isTaken: true },
    })
  })

  it('sends the remote vault with the path and returns the vault id', async () => {
    const sent: unknown[] = []
    const client = createRemoteVaultClient(
      createCalls({
        openRemoteVault: (request) => {
          sent.push(request)
          return Promise.resolve(create(OpenRemoteVaultResponseSchema, { vaultId: 'v-9' }))
        },
      }),
    )

    const result = await client.openRemoteVault('r-1', '/docs/Notes')

    expect(sent).toEqual([{ remoteId: 'r-1', path: '/docs/Notes' }])
    expect(result).toEqual({ ok: true, value: 'v-9' })
  })

  it('returns a path the core refuses as an invalid path with its message', async () => {
    const client = createRemoteVaultClient(
      createCalls({
        openRemoteVault: () =>
          Promise.resolve(
            create(OpenRemoteVaultResponseSchema, {
              error: ProtoErrorCode.INVALID,
              detail: '/docs/Notes is not empty',
            }),
          ),
      }),
    )

    const result = await client.openRemoteVault('r-1', '/docs/Notes')

    expect(result).toEqual({
      ok: false,
      error: {
        error: 'invalidPath',
        message: '/docs/Notes is not empty',
        code: ProtoErrorCode.INVALID,
      },
    })
  })

  it('returns a provider that cannot answer as unavailable and any other failure as failed', async () => {
    const unavailable = createRemoteVaultClient(
      createCalls({
        openRemoteVault: () =>
          Promise.resolve(
            create(OpenRemoteVaultResponseSchema, {
              error: ProtoErrorCode.UNAVAILABLE,
              detail: 'Sign in to open the vault',
            }),
          ),
      }),
    )
    const broken = createRemoteVaultClient(
      createCalls({
        openRemoteVault: () => Promise.reject(new ConnectError('boom', Code.Internal)),
      }),
    )

    expect(await unavailable.openRemoteVault('r-1', '/p')).toEqual({
      ok: false,
      error: {
        error: 'unavailable',
        message: 'Sign in to open the vault',
        code: ProtoErrorCode.UNAVAILABLE,
      },
    })
    expect(await broken.openRemoteVault('r-1', '/p')).toEqual({
      ok: false,
      error: { error: 'failed', message: 'internal error' },
    })
  })

  it('keeps carried transport messages and hides raw internal transport text', async () => {
    const invalid = createRemoteVaultClient(
      createCalls({
        suggestVaultPath: () =>
          Promise.reject(new ConnectError('folder name is empty', Code.InvalidArgument)),
      }),
    )
    const internal = createRemoteVaultClient(
      createCalls({
        listRemoteVaults: () =>
          Promise.reject(new ConnectError('sql: database is closed', Code.Internal)),
      }),
    )

    expect(await invalid.suggestVaultPath('')).toEqual({
      ok: false,
      error: { error: 'invalidPath', message: 'folder name is empty' },
    })
    expect(await internal.listRemoteVaults()).toEqual({
      ok: false,
      error: { error: 'failed', message: 'internal error' },
    })
  })

  it('returns an unmapped error code as failed', async () => {
    const unknownCode = 999 as ProtoErrorCode
    const client = createRemoteVaultClient(
      createCalls({
        openRemoteVault: () =>
          Promise.resolve(
            create(OpenRemoteVaultResponseSchema, {
              error: unknownCode,
              detail: 'unexpected',
              vaultId: 'v-9',
            }),
          ),
      }),
    )

    expect(await client.openRemoteVault('r-1', '/docs/Notes')).toEqual({
      ok: false,
      error: { error: 'failed', message: 'unexpected', code: unknownCode },
    })
  })

  it('removes the copy of a vault and answers a refusal with its reason', async () => {
    const sent: unknown[] = []
    const removed = createRemoteVaultClient(
      createCalls({
        removeVaultCopy: (request) => {
          sent.push(request)
          return Promise.resolve(create(RemoveVaultCopyResponseSchema, {}))
        },
      }),
    )
    const refused = createRemoteVaultClient(
      createCalls({
        removeVaultCopy: () =>
          Promise.resolve(
            create(RemoveVaultCopyResponseSchema, {
              error: ProtoErrorCode.UNAVAILABLE,
              detail: 'Changes of this vault have not reached the cloud yet.',
            }),
          ),
      }),
    )

    expect(await removed.removeVaultCopy('v-1')).toEqual({ ok: true, value: undefined })
    expect(sent).toEqual([expect.objectContaining({ vaultId: 'v-1' })])
    expect(await refused.removeVaultCopy('v-1')).toEqual({
      ok: false,
      error: {
        error: 'unavailable',
        message: 'Changes of this vault have not reached the cloud yet.',
        code: ProtoErrorCode.UNAVAILABLE,
      },
    })
  })
})
