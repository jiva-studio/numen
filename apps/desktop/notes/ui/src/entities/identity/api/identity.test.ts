import { describe, expect, it } from 'vitest'
import type { AccountClient, IdentityClient } from '@numen/core-client'
import { IDENTITY_WORDS } from '../words'
import { createIdentityApi, RestoreChainOutdatedError } from './identity'

const createApi = (get: AccountClient['get']) =>
  createIdentityApi({ account: { get } } as IdentityClient).account

describe('the identity read of a restore the core ended', () => {
  it('is worded for the person when the server holds an older chain than the kit', async () => {
    const api = createApi(() =>
      Promise.resolve({
        ok: false,
        error: { error: 'chainOutdated', message: 'the server holds no chain' },
      }),
    )

    const error = await api.getRestoredIdentity().catch((caught: unknown) => caught)

    expect(error).toBeInstanceOf(RestoreChainOutdatedError)
    expect((error as Error).message).toBe(IDENTITY_WORDS.chainOutdated)
  })

  it('stays a plain error where no restore runs', async () => {
    const api = createApi(() =>
      Promise.resolve({
        ok: false,
        error: { error: 'chainOutdated', message: 'the server holds no chain' },
      }),
    )

    const error = await api.getIdentity().catch((caught: unknown) => caught)

    expect(error).toBeInstanceOf(Error)
    expect(error).not.toBeInstanceOf(RestoreChainOutdatedError)
    expect((error as Error).message).toBe('the server holds no chain')
  })

  it('throws the refusal message when another refusal occurs during restore', async () => {
    const api = createApi(() =>
      Promise.resolve({
        ok: false,
        error: { error: 'keyStoreFailed', message: 'keychain locked' },
      }),
    )

    await expect(api.getRestoredIdentity()).rejects.toThrow('keychain locked')
  })

  it('passes another failure on as it is', async () => {
    const api = createApi(() => Promise.reject(new Error('offline')))

    await expect(api.getRestoredIdentity()).rejects.toThrow('offline')
  })
})
