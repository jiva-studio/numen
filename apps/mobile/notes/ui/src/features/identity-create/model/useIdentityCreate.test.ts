/**
 * How the phone makes a new identity: the core makes the 12 recovery words, and the identity is created from them once.
 */
import { describe, expect, it, vi } from 'vitest'
import { WIRE_ERROR_CODE } from '@numen/core-client'
import { createLostConnection } from '@numen/core-client/testing'
import { createIdentityApi } from '@/entities/identity'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import {
  NEW_IDENTITY,
  RECOVERY_WORDS,
  createScriptedIdentityRpc,
  createWireIdentity,
  type IdentityAnswer,
} from '@/shared/testing/identityWire'
import { useIdentityCreate } from './useIdentityCreate'

const TITLE = 'Identity not created'
const CREATED = { ...NEW_IDENTITY, isBackedUp: false }

function openCreate() {
  const generateRecoveryWords = vi.fn<IdentityAnswer<'generateRecoveryWords'>>(() => ({
    words: [...RECOVERY_WORDS],
  }))
  const createIdentity = vi.fn<IdentityAnswer<'createIdentity'>>(() => ({
    identity: createWireIdentity({ isBackedUp: false }),
  }))
  const failures: ActionFailure[] = []
  const create = useIdentityCreate(
    createIdentityApi(createScriptedIdentityRpc({ generateRecoveryWords, createIdentity })),
    (failure) => failures.push(failure),
  )
  return { generateRecoveryWords, createIdentity, create, failures }
}

describe('useIdentityCreate', () => {
  it('holds no words before the words are made', () => {
    const { create } = openCreate()

    expect(create.words.value).toStrictEqual([])
    expect(create.isBusy.value).toBe(false)
  })

  it('creates nothing before the words are made', async () => {
    const { createIdentity, create } = openCreate()

    expect(await create.finish()).toBeUndefined()
    expect(createIdentity).not.toHaveBeenCalled()
  })

  it('makes the 12 recovery words', async () => {
    const { create, failures } = openCreate()

    expect(await create.start()).toBe(true)

    expect(create.words.value).toStrictEqual(RECOVERY_WORDS)
    expect(failures).toStrictEqual([])
  })

  it('says why the words were not made, and makes them on the next try', async () => {
    const { generateRecoveryWords, create, failures } = openCreate()
    generateRecoveryWords.mockImplementationOnce(() => {
      throw createLostConnection('the core stopped')
    })

    expect(await create.start()).toBe(false)
    expect(create.words.value).toStrictEqual([])
    expect(failures).toStrictEqual([{ title: TITLE, reason: 'Numen is not responding' }])

    expect(await create.start()).toBe(true)
    expect(create.words.value).toStrictEqual(RECOVERY_WORDS)
    expect(failures).toHaveLength(1)
  })

  it('creates the identity of the words once and gives it again on every later call', async () => {
    const { createIdentity, create } = openCreate()
    await create.start()

    const created = await create.finish()

    expect(created).toStrictEqual(CREATED)
    expect(createIdentity.mock.calls.map(([sent]) => sent.words)).toStrictEqual([[...RECOVERY_WORDS]])
    expect(create.isBusy.value).toBe(false)
    expect(await create.finish()).toBe(created)
    expect(createIdentity).toHaveBeenCalledTimes(1)
  })

  it('is busy while the identity is created and creates it once for two taps', async () => {
    const { createIdentity, create } = openCreate()
    await create.start()

    const first = create.finish()
    expect(create.isBusy.value).toBe(true)
    const second = create.finish()

    expect(await second).toBeUndefined()
    expect(await first).toStrictEqual(CREATED)
    expect(createIdentity).toHaveBeenCalledTimes(1)
    expect(create.isBusy.value).toBe(false)
  })

  it('says why the identity was not created, keeps the words, and creates it on the next try', async () => {
    const { createIdentity, create, failures } = openCreate()
    createIdentity.mockReturnValueOnce({ error: WIRE_ERROR_CODE.KEY_STORE_FAILED })
    await create.start()

    expect(await create.finish()).toBeUndefined()
    expect(failures).toStrictEqual([
      { title: TITLE, reason: 'The key was not saved, check the screen lock' },
    ])
    expect(create.words.value).toStrictEqual(RECOVERY_WORDS)
    expect(create.isBusy.value).toBe(false)

    expect(await create.finish()).toStrictEqual(CREATED)
    expect(createIdentity).toHaveBeenCalledTimes(2)
  })

  it('forgets the words on clear', async () => {
    const { create } = openCreate()
    await create.start()

    create.clear()

    expect(create.words.value).toStrictEqual([])
  })

  it('asks the core for another identity after clear', async () => {
    const { createIdentity, create } = openCreate()
    await create.start()
    await create.finish()

    create.clear()
    await create.start()
    await create.finish()

    expect(createIdentity).toHaveBeenCalledTimes(2)
  })
})
