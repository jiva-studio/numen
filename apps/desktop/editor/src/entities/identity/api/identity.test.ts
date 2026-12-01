import { describe, expect, it } from 'vitest'
import { ChainOutdatedError, type AccountClient } from '@numen/core-client'
import { IDENTITY_WORDS } from '../words'
import { createAccountApi, RestoreRefusedError } from './identity'

const createApi = (get: AccountClient['get']) => createAccountApi({ get } as AccountClient)

describe('the identity read of a restore the core ended', () => {
  it('is worded for the person when the server holds an older chain than the kit', async () => {
    const api = createApi(() =>
      Promise.reject(new ChainOutdatedError('the server holds no chain')),
    )

    const error = await api.getIdentity().catch((caught: unknown) => caught)

    expect(error).toBeInstanceOf(RestoreRefusedError)
    expect((error as Error).message).toBe(IDENTITY_WORDS.chainOutdated)
  })

  it('passes another failure on as it is', async () => {
    const api = createApi(() => Promise.reject(new Error('offline')))

    await expect(api.getIdentity()).rejects.toThrow('offline')
  })
})
