/**
 * What the identity calls of the phone send to the core and what they make of its answers.
 */
import { describe, expect, it, vi } from 'vitest'
import { WIRE_ERROR_CODE } from '@numen/core-client'
import {
  COMPUTER_WORDS,
  LINK_MODE,
  LINK_PHASE,
  LINK_ROLE,
  LINK_TEXT,
  NEW_IDENTITY,
  RECOVERY_WORDS,
  createScriptedIdentityRpc,
  createWireIdentity,
  type IdentityAnswer,
  type IdentityAnswers,
} from '@/shared/testing/identityWire'
import { createIdentityApi } from '@/entities/identity'

const createApi = (answers: IdentityAnswers) => createIdentityApi(createScriptedIdentityRpc(answers))

describe('createIdentityApi', () => {
  it('reads no identity on a new phone', async () => {
    expect(await createApi({ getIdentity: () => ({}) }).getIdentity()).toStrictEqual({
      ok: true,
      value: undefined,
    })
  })

  it.each([true, false])('reads the fingerprints of the identity and its backup: %s', async (isBackedUp) => {
    const api = createApi({ getIdentity: () => ({ identity: createWireIdentity({ isBackedUp }) }) })

    expect(await api.getIdentity()).toStrictEqual({ ok: true, value: { ...NEW_IDENTITY, isBackedUp } })
  })

  it('reads the 12 recovery words the core makes', async () => {
    const api = createApi({ generateRecoveryWords: () => ({ words: [...RECOVERY_WORDS] }) })

    expect(await api.generateWords()).toStrictEqual({ ok: true, value: [...RECOVERY_WORDS] })
  })

  it('creates the identity of the words and gives its two fingerprints', async () => {
    const createIdentity = vi.fn<IdentityAnswer<'createIdentity'>>(() => ({
      identity: createWireIdentity({ isBackedUp: false }),
    }))

    expect(await createApi({ createIdentity }).createIdentity(RECOVERY_WORDS)).toStrictEqual({
      ok: true,
      value: { ...NEW_IDENTITY, isBackedUp: false },
    })
    expect(createIdentity.mock.calls.map(([sent]) => sent.words)).toStrictEqual([[...RECOVERY_WORDS]])
  })

  it('says that the phone has an identity when the core keeps it in place of a second one', async () => {
    const api = createApi({ createIdentity: () => ({ error: WIRE_ERROR_CODE.ALREADY_EXISTS }) })

    expect(await api.createIdentity(RECOVERY_WORDS)).toStrictEqual({
      ok: false,
      error: 'This device already has an identity.',
    })
  })

  it('starts a restore with the words, the confirmation to restore without a chain mark and the leave to replace an identity without backup', async () => {
    const startRestore = vi.fn<IdentityAnswer<'startRestore'>>(() => ({}))

    expect(await createApi({ startRestore }).startRestore(COMPUTER_WORDS)).toStrictEqual({
      ok: true,
      value: undefined,
    })
    expect(
      startRestore.mock.calls.map(([{ words, confirmUnmarked, replaceUnsavedIdentity }]) => ({
        words,
        confirmUnmarked,
        replaceUnsavedIdentity,
      })),
    ).toStrictEqual([
      { words: [...COMPUTER_WORDS], confirmUnmarked: true, replaceUnsavedIdentity: true },
    ])
  })

  it('reports invalid words apart from a failed restore', async () => {
    const invalid = createApi({
      startRestore: () => ({ error: WIRE_ERROR_CODE.INVALID_WORDS, detail: 'word 1 is not valid' }),
    })
    const failed = createApi({
      startRestore: () => ({ error: WIRE_ERROR_CODE.ALREADY_EXISTS }),
    })

    expect(await invalid.startRestore(COMPUTER_WORDS)).toStrictEqual({
      ok: true,
      value: 'invalidWords',
    })
    expect(await failed.startRestore(COMPUTER_WORDS)).toStrictEqual({
      ok: false,
      error: 'This device already has an identity.',
    })
  })
})

describe('createIdentityApi backup', () => {
  const ANSWERS = [
    { position: 3, word: 'thank' },
    { position: 7, word: 'worth' },
    { position: 11, word: 'orbit' },
  ]

  it('reads the words the core keeps', async () => {
    const api = createApi({ getRecoveryWords: () => ({ words: [...RECOVERY_WORDS] }) })

    expect(await api.backup.getWords()).toStrictEqual({ ok: true, value: [...RECOVERY_WORDS] })
  })

  it('says that the phone keeps no words once the backup is made', async () => {
    const api = createApi({ getRecoveryWords: () => ({ error: WIRE_ERROR_CODE.NOT_FOUND }) })

    expect(await api.backup.getWords()).toStrictEqual({
      ok: false,
      error: 'This device keeps no recovery words.',
    })
  })

  it('makes the backup with three words and their positions', async () => {
    const confirmRecoveryWords = vi.fn<IdentityAnswer<'confirmRecoveryWords'>>(() => ({}))

    expect(await createApi({ confirmRecoveryWords }).backup.confirmWords(ANSWERS)).toStrictEqual({
      ok: true,
      value: undefined,
    })
    expect(
      confirmRecoveryWords.mock.calls.map(([{ answers }]) =>
        answers.map(({ position, word }) => ({ position, word })),
      ),
    ).toStrictEqual([ANSWERS])
  })

  it('says that a word is wrong when the core makes no backup', async () => {
    const api = createApi({
      confirmRecoveryWords: () => ({ error: WIRE_ERROR_CODE.INVALID_WORDS, detail: 'word 7' }),
    })

    expect(await api.backup.confirmWords(ANSWERS)).toStrictEqual({
      ok: false,
      error: 'Some words are not valid.',
    })
  })
})

describe('createIdentityApi link', () => {
  const link = { phase: LINK_PHASE.waitingForChannel }

  it('starts the link of a new device as the host that shows its code', async () => {
    const startLink = vi.fn<IdentityAnswer<'startLink'>>(() => ({ link }))

    await createApi({ startLink }).link.showCode()

    expect(startLink.mock.calls[0]?.[0]).toMatchObject({ role: LINK_ROLE.host, mode: LINK_MODE.show })
  })

  it('starts to join as the device that scanned the text, without the spaces around it', async () => {
    const startLink = vi.fn<IdentityAnswer<'startLink'>>(() => ({ link }))

    await createApi({ startLink }).link.readCode(` ${LINK_TEXT}\n`)

    expect(startLink.mock.calls[0]?.[0]).toMatchObject({
      role: LINK_ROLE.joiner,
      mode: LINK_MODE.scan,
      scannedText: LINK_TEXT,
    })
  })
})

describe('createIdentityApi onChange', () => {
  it('runs after the identity is created, restored and deleted', async () => {
    const onChange = vi.fn<() => void>()
    const api = createIdentityApi(
      createScriptedIdentityRpc({
        createIdentity: () => ({ identity: createWireIdentity() }),
        startRestore: () => ({}),
        deleteIdentity: () => ({}),
      }),
      onChange,
    )

    await api.createIdentity(RECOVERY_WORDS)
    expect(onChange).toHaveBeenCalledTimes(1)
    await api.startRestore(COMPUTER_WORDS)
    expect(onChange).toHaveBeenCalledTimes(2)
    await api.delete()
    expect(onChange).toHaveBeenCalledTimes(3)
  })

  it('runs once the phone joined the identity of another device', async () => {
    const onChange = vi.fn<() => void>()
    const confirmJoin = vi.fn<IdentityAnswer<'confirmJoin'>>(() => ({}))
    const api = createIdentityApi(
      createScriptedIdentityRpc({
        startLink: () => ({ link: { phase: LINK_PHASE.waitingForAccept } }),
        getLink: () => ({ link: { phase: LINK_PHASE.confirmAccount } }),
        confirmJoin,
      }),
      onChange,
    )
    await api.link.readCode(LINK_TEXT)
    await api.link.getLink()
    expect(onChange).not.toHaveBeenCalled()

    await api.link.confirmJoin(true)

    expect(confirmJoin.mock.calls.map(([sent]) => sent.approve)).toStrictEqual([true])
    expect(onChange).toHaveBeenCalledTimes(1)
  })
})
