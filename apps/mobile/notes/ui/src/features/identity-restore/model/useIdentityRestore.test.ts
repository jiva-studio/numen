/**
 * How the phone restores the identity of the computer from its recovery words: the core writes it at once, and the
 * phone reads it once.
 */
import { describe, expect, it, vi } from 'vitest'
import { WIRE_ERROR_CODE } from '@numen/core-client'
import { createLostConnection } from '@numen/core-client/testing'
import { createIdentityApi } from '@/entities/identity'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import {
  COMPUTER_IDENTITY,
  COMPUTER_WORDS,
  createScriptedIdentityRpc,
  createWireIdentity,
  type IdentityAnswer,
} from '@/shared/testing/identityWire'
import { useIdentityRestore } from './useIdentityRestore'

function openRestore() {
  const startRestore = vi.fn<IdentityAnswer<'startRestore'>>(() => ({}))
  const getIdentity = vi.fn<IdentityAnswer<'getIdentity'>>(() => ({
    identity: createWireIdentity(COMPUTER_IDENTITY),
  }))
  const failures: ActionFailure[] = []
  const restore = useIdentityRestore(
    createIdentityApi(createScriptedIdentityRpc({ startRestore, getIdentity })),
    (failure) => failures.push(failure),
  )
  return { startRestore, getIdentity, restore, failures }
}

describe('useIdentityRestore', () => {
  it('restores the identity of the words and reads it once, with no wait', async () => {
    const { startRestore, getIdentity, restore, failures } = openRestore()
    restore.text.value = COMPUTER_WORDS.join(' ')

    expect(await restore.restore()).toStrictEqual({ ...COMPUTER_IDENTITY, isBackedUp: true })
    expect(startRestore.mock.calls.map(([sent]) => sent.words)).toStrictEqual([[...COMPUTER_WORDS]])
    expect(getIdentity).toHaveBeenCalledTimes(1)
    expect(restore.problem.value).toBe('')
    expect(failures).toStrictEqual([])
    expect(restore.isBusy.value).toBe(false)
  })

  it('forgets the words once the identity is restored', async () => {
    const { restore } = openRestore()
    restore.text.value = COMPUTER_WORDS.join(' ')

    await restore.restore()

    expect(restore.text.value).toBe('')
  })

  it('restores from a numbered list with the numbers attached to the words', async () => {
    const { startRestore, restore } = openRestore()
    restore.text.value = COMPUTER_WORDS.map((word, index) => `${index + 1}.${word}`).join('\n')

    await restore.restore()

    expect(startRestore.mock.calls.map(([sent]) => sent.words)).toStrictEqual([[...COMPUTER_WORDS]])
  })

  it('says that some words are not valid and reads nothing', async () => {
    const { startRestore, getIdentity, restore, failures } = openRestore()
    startRestore.mockReturnValue({
      error: WIRE_ERROR_CODE.INVALID_WORDS,
      detail: 'word 1 is not valid',
    })
    restore.text.value = Array.from({ length: 12 }, () => 'zoo').join(' ')

    expect(await restore.restore()).toBeUndefined()
    expect(restore.problem.value).toBe('Some words are not valid.')
    expect(failures).toStrictEqual([])
    expect(getIdentity).not.toHaveBeenCalled()
    expect(restore.isBusy.value).toBe(false)
  })

  it.each([11, 13])('asks nothing of the core for %i words', async (count) => {
    const { startRestore, restore } = openRestore()
    restore.text.value = Array.from(
      { length: count },
      (_, index) => COMPUTER_WORDS[index % 12],
    ).join(' ')

    expect(await restore.restore()).toBeUndefined()
    expect(startRestore).not.toHaveBeenCalled()
  })

  it('reports a restore that failed, says nothing of the words and keeps them', async () => {
    const { startRestore, restore, failures } = openRestore()
    startRestore.mockReturnValue({ error: WIRE_ERROR_CODE.KEY_STORE_FAILED })
    restore.text.value = COMPUTER_WORDS.join(' ')

    expect(await restore.restore()).toBeUndefined()
    expect(restore.problem.value).toBe('')
    expect(failures).toStrictEqual([
      { title: 'Identity not restored', reason: 'The key was not saved, check the screen lock' },
    ])
    expect(restore.text.value).toBe(COMPUTER_WORDS.join(' '))
  })

  it('says why the identity could not be read after the restore and keeps the words', async () => {
    const { getIdentity, restore, failures } = openRestore()
    getIdentity.mockImplementation(() => {
      throw createLostConnection('the core stopped')
    })
    restore.text.value = COMPUTER_WORDS.join(' ')

    expect(await restore.restore()).toBeUndefined()
    expect(restore.problem.value).toBe('')
    expect(failures.map((one) => one.title)).toStrictEqual(['Identity not read'])
    expect(restore.text.value).toBe(COMPUTER_WORDS.join(' '))
    expect(restore.isBusy.value).toBe(false)
  })

  it('holds no words and no problem before the person types', () => {
    const { restore } = openRestore()

    expect(restore.text.value).toBe('')
    expect(restore.problem.value).toBe('')
    expect(restore.isBusy.value).toBe(false)
  })

  it('forgets the words when the person cancels', () => {
    const { restore } = openRestore()
    restore.text.value = COMPUTER_WORDS.join(' ')

    restore.cancel()

    expect(restore.text.value).toBe('')
  })
})
