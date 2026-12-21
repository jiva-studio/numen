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
      'isBackedUp',
    ])
    expect(await api.getIdentity()).toStrictEqual({ ok: true, value: identity })
    expect(core.sent.created).toStrictEqual([[...RECOVERY_WORDS]])
  })

  it('starts a restore with the words, the confirmation to restore without a chain mark and the leave to replace an identity without backup', async () => {
    const core = createIdentityCore()
    const api = createIdentityApi(core.rpc)

    expect(await api.startRestore(COMPUTER_WORDS)).toStrictEqual({ ok: true, value: undefined })
    expect(core.sent.restored).toStrictEqual([
      { words: [...COMPUTER_WORDS], confirmUnmarked: true, replaceUnsavedIdentity: true },
    ])
    expect(await api.getIdentity()).toStrictEqual({
      ok: true,
      value: { ...COMPUTER_IDENTITY, isBackedUp: true },
    })
  })

  it('restores the identity of the computer in place of an identity of the phone without backup', async () => {
    const core = createIdentityCore()
    const api = createIdentityApi(core.rpc)
    await api.createIdentity(RECOVERY_WORDS)

    expect(await api.startRestore(COMPUTER_WORDS)).toStrictEqual({ ok: true, value: undefined })

    expect(await api.getIdentity()).toStrictEqual({
      ok: true,
      value: { ...COMPUTER_IDENTITY, isBackedUp: true },
    })
    expect(core.getKeptWords()).toBeUndefined()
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

describe('createIdentityApi backup', () => {
  it('reads a new identity as not backed up while the core keeps its words', async () => {
    const core = createIdentityCore()
    const api = createIdentityApi(core.rpc)
    await api.createIdentity(RECOVERY_WORDS)

    const found = await api.getIdentity()

    expect(found.ok && found.value?.isBackedUp).toBe(false)
  })

  it('reads the words the core keeps', async () => {
    const core = createIdentityCore()
    const api = createIdentityApi(core.rpc)
    await api.createIdentity(RECOVERY_WORDS)

    expect(await api.backup.getWords()).toStrictEqual({ ok: true, value: [...RECOVERY_WORDS] })
  })

  it('makes the backup with three right words, and then the core keeps no word', async () => {
    const core = createIdentityCore()
    const api = createIdentityApi(core.rpc)
    await api.createIdentity(RECOVERY_WORDS)

    const confirmed = await api.backup.confirmWords([
      { position: 3, word: 'thank' },
      { position: 7, word: 'worth' },
      { position: 11, word: 'orbit' },
    ])

    expect(confirmed).toStrictEqual({ ok: true, value: undefined })
    const found = await api.getIdentity()
    expect(found.ok && found.value?.isBackedUp).toBe(true)
    expect(await api.backup.getWords()).toStrictEqual({
      ok: false,
      error: 'This device keeps no recovery words.',
    })
  })

  it('keeps the words and makes no backup when a word is wrong', async () => {
    const core = createIdentityCore()
    const api = createIdentityApi(core.rpc)
    await api.createIdentity(RECOVERY_WORDS)

    const confirmed = await api.backup.confirmWords([
      { position: 3, word: 'thank' },
      { position: 7, word: 'wave' },
      { position: 11, word: 'orbit' },
    ])

    expect(confirmed).toStrictEqual({ ok: false, error: 'Some words are not valid.' })
    expect(core.getKeptWords()).toStrictEqual([...RECOVERY_WORDS])
  })
})
