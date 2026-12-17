/**
 * What the identity calls of the phone send to the core and what they make of its answers.
 */
import { describe, expect, it } from 'vitest'
import {
  COMPUTER_IDENTITY,
  COMPUTER_WORDS,
  RECOVERY_WORDS,
  createIdentityCore,
} from '@/shared/testing/identityCore'
import { createIdentityApi } from '@/entities/identity'

describe('createIdentityApi', () => {
  it('reads no identity on a new phone', async () => {
    const core = createIdentityCore()

    expect(await createIdentityApi(core.rpc).getIdentity()).toStrictEqual({
      ok: true,
      value: undefined,
    })
  })

  it('makes 12 recovery words and keeps nothing', async () => {
    const core = createIdentityCore()
    const api = createIdentityApi(core.rpc)

    expect(await api.generateWords()).toStrictEqual({ ok: true, value: [...RECOVERY_WORDS] })
    expect(core.getIdentity()).toBeUndefined()
  })

  it('creates the identity of the words and reads it back with its two fingerprints', async () => {
    const core = createIdentityCore()
    const api = createIdentityApi(core.rpc)

    const created = await api.createIdentity(RECOVERY_WORDS)

    expect(created.ok).toBe(true)
    const identity = created.ok ? created.value : undefined
    expect(Object.keys(identity ?? {}).sort()).toStrictEqual([
      'accountFingerprint',
      'deviceFingerprint',
    ])
    expect(await api.getIdentity()).toStrictEqual({ ok: true, value: identity })
    expect(core.sent.created).toStrictEqual([[...RECOVERY_WORDS]])
  })

  it('starts a restore with the words and the confirmation to restore without a chain mark', async () => {
    const core = createIdentityCore()
    const api = createIdentityApi(core.rpc)

    expect(await api.startRestore(COMPUTER_WORDS)).toStrictEqual({ ok: true, value: undefined })
    expect(core.sent.restored).toStrictEqual([
      { words: [...COMPUTER_WORDS], confirmUnmarked: true },
    ])
    expect(await api.getIdentity()).toStrictEqual({ ok: true, value: { ...COMPUTER_IDENTITY } })
  })

  it('says that some words are not valid when the core refuses the words of a restore', async () => {
    const core = createIdentityCore()
    const wrong = Array.from({ length: 12 }, () => 'zoo')

    expect(await createIdentityApi(core.rpc).startRestore(wrong)).toStrictEqual({
      ok: false,
      error: 'Some words are not valid.',
    })
  })

  it('says that nothing was restored when the server refused the restore', async () => {
    const core = createIdentityCore({ isChainOutdated: true })
    const api = createIdentityApi(core.rpc)
    await api.startRestore(COMPUTER_WORDS)

    expect(await api.getIdentity()).toStrictEqual({
      ok: false,
      error:
        'The server has an older state of this account than your recovery kit, or none. Nothing was restored. Check the server and try again.',
    })
  })
})
