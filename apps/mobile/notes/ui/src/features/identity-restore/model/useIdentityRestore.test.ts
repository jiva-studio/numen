/**
 * How the phone restores the identity of the computer from its recovery words: the core writes it at once, and the
 * phone reads it once.
 */
import { describe, expect, it } from 'vitest'
import { createIdentityApi } from '@/entities/identity'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import {
  COMPUTER_IDENTITY,
  COMPUTER_WORDS,
  createIdentityCore,
} from '@/shared/testing/identityCore'
import { useIdentityRestore } from './useIdentityRestore'

function createRestore(core: ReturnType<typeof createIdentityCore>) {
  const failures: ActionFailure[] = []
  const restore = useIdentityRestore(createIdentityApi(core.rpc), (failure) =>
    failures.push(failure),
  )
  return { restore, failures }
}

describe('useIdentityRestore', () => {
  it('restores the identity of the words and reads it once, with no wait', async () => {
    const core = createIdentityCore()
    const restore = useIdentityRestore(createIdentityApi(core.rpc))
    restore.text.value = COMPUTER_WORDS.join(' ')

    expect(await restore.restore()).toStrictEqual({ ...COMPUTER_IDENTITY, isBackedUp: true })
    expect(core.calls.startRestore).toBe(1)
    expect(core.calls.getIdentity).toBe(1)
    expect(restore.problem.value).toBe('')
    expect(restore.isBusy.value).toBe(false)
  })

  it('forgets the words once the identity is restored', async () => {
    const core = createIdentityCore()
    const restore = useIdentityRestore(createIdentityApi(core.rpc))
    restore.text.value = COMPUTER_WORDS.join(' ')

    await restore.restore()

    expect(restore.text.value).toBe('')
  })

  it('restores from a numbered list with the numbers attached to the words', async () => {
    const core = createIdentityCore()
    const restore = useIdentityRestore(createIdentityApi(core.rpc))
    restore.text.value = COMPUTER_WORDS.map((word, index) => `${index + 1}.${word}`).join('\n')

    expect(await restore.restore()).toStrictEqual({ ...COMPUTER_IDENTITY, isBackedUp: true })
    expect(core.sent.restored.map((sent) => sent.words)).toStrictEqual([[...COMPUTER_WORDS]])
  })

  it('says that some words are not valid and reads nothing', async () => {
    const core = createIdentityCore()
    const { restore, failures } = createRestore(core)
    restore.text.value = Array.from({ length: 12 }, () => 'zoo').join(' ')

    expect(await restore.restore()).toBeUndefined()
    expect(restore.problem.value).toBe('Some words are not valid.')
    expect(failures).toStrictEqual([])
    expect(core.calls.getIdentity).toBe(0)
    expect(restore.isBusy.value).toBe(false)
  })

  it.each([11, 13])('asks nothing of the core for %i words', async (count) => {
    const core = createIdentityCore()
    const restore = useIdentityRestore(createIdentityApi(core.rpc))
    restore.text.value = Array.from(
      { length: count },
      (_, index) => COMPUTER_WORDS[index % 12],
    ).join(' ')

    expect(await restore.restore()).toBeUndefined()
    expect(core.calls.startRestore).toBe(0)
  })

  it('reports a restore that failed, says nothing of the words and keeps them', async () => {
    const core = createIdentityCore({ failingCalls: { startRestore: 1 } })
    const { restore, failures } = createRestore(core)
    restore.text.value = COMPUTER_WORDS.join(' ')

    expect(await restore.restore()).toBeUndefined()
    expect(restore.problem.value).toBe('')
    expect(failures).toStrictEqual([
      { title: 'Identity not restored', reason: 'The key was not saved, check the screen lock' },
    ])
    expect(restore.text.value).toBe(COMPUTER_WORDS.join(' '))
  })

  it('says why the identity could not be read after the restore and keeps the words', async () => {
    const core = createIdentityCore({ failingCalls: { getIdentity: 1 } })
    const { restore, failures } = createRestore(core)
    restore.text.value = COMPUTER_WORDS.join(' ')

    expect(await restore.restore()).toBeUndefined()
    expect(restore.problem.value).toBe('')
    expect(failures.map((one) => one.title)).toStrictEqual(['Identity not read'])
    expect(restore.text.value).toBe(COMPUTER_WORDS.join(' '))
    expect(restore.isBusy.value).toBe(false)
  })

  it('holds no words and no problem before the person types', () => {
    const restore = useIdentityRestore(createIdentityApi(createIdentityCore().rpc))

    expect(restore.text.value).toBe('')
    expect(restore.problem.value).toBe('')
    expect(restore.isBusy.value).toBe(false)
  })

  it('forgets the words when the person cancels', () => {
    const restore = useIdentityRestore(createIdentityApi(createIdentityCore().rpc))
    restore.text.value = COMPUTER_WORDS.join(' ')

    restore.cancel()

    expect(restore.text.value).toBe('')
  })
})
