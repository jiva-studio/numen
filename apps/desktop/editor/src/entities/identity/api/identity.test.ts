import { describe, expect, it } from 'vitest'
import { ChainOutdatedError, type AccountClient } from '@numen/core-client'
import { IDENTITY_WORDS } from '../words'
import { createAccountApi, RestoreChainOutdatedError } from './identity'

const createApi = (get: AccountClient['get']) => createAccountApi({ get } as AccountClient)

describe('the identity read of a restore the core ended', () => {
  it('is worded for the person when the server holds an older chain than the kit', async () => {
    const api = createApi(() =>
      Promise.reject(new ChainOutdatedError('the server holds no chain')),
    )

    const error = await api.getRestoredIdentity().catch((caught: unknown) => caught)

    expect(error).toBeInstanceOf(RestoreChainOutdatedError)
    expect((error as Error).message).toBe(IDENTITY_WORDS.chainOutdated)
  })

  it('stays the error of the core where no restore runs', async () => {
    const outdated = new ChainOutdatedError('the server holds no chain')
    const api = createApi(() => Promise.reject(outdated))

    await expect(api.getIdentity()).rejects.toBe(outdated)
  })

  it('passes another failure on as it is', async () => {
    const api = createApi(() => Promise.reject(new Error('offline')))

    await expect(api.getRestoredIdentity()).rejects.toThrow('offline')
  })
})
