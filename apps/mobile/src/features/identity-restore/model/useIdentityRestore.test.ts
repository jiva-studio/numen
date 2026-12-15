/**
 * How the phone restores the identity of the computer from its recovery words and waits until the sync server
 * answered.
 */
import { describe, expect, it } from 'vitest'
import { createIdentityApi } from '@/entities/identity'
import { COMPUTER_IDENTITY, COMPUTER_WORDS, createIdentityCore } from '@/shared/testing/identityCore'
import { useIdentityRestore } from './useIdentityRestore'

const RESTORE_WAITING =
  'The sync server has not answered yet. The restore is kept on this device and finishes when the server answers. You can wait, or restore again.'
const CHAIN_OUTDATED =
  'The server has an older state of this account than your recovery kit, or none. Nothing was restored. Check the server and try again.'

function createWait() {
  const waited: number[] = []
  const wait = async (ms: number, signal: AbortSignal): Promise<void> => {
    waited.push(ms)
    signal.throwIfAborted()
  }
  return { waited, wait }
}

/** A wait that ends only when the restore is cancelled. */
function createEndlessWait() {
  let started = 0
  const wait = (_ms: number, signal: AbortSignal): Promise<void> =>
    new Promise((_resolve, reject) => {
      started += 1
      signal.addEventListener('abort', () => reject(signal.reason), { once: true })
    })
  return { wait, getStarted: () => started }
}

describe('useIdentityRestore', () => {
  it('restores the identity of the words and waits a second between the reads of the identity', async () => {
    const core = createIdentityCore({ readsUntilRestored: 3 })
    const { waited, wait } = createWait()
    const restore = useIdentityRestore(createIdentityApi(core.rpc), wait)
    restore.text.value = COMPUTER_WORDS.join(' ')

    expect(await restore.restore()).toStrictEqual({ ...COMPUTER_IDENTITY })
    expect(core.calls.startRestore).toBe(1)
    expect(core.calls.getIdentity).toBe(3)
    expect(waited).toStrictEqual([1000, 1000, 1000])
    expect(restore.problem.value).toBe('')
    expect(restore.isBusy.value).toBe(false)
  })

  it('forgets the words once the identity is restored', async () => {
    const core = createIdentityCore()
    const restore = useIdentityRestore(createIdentityApi(core.rpc), createWait().wait)
    restore.text.value = COMPUTER_WORDS.join(' ')

    await restore.restore()

    expect(restore.text.value).toBe('')
  })

  it('restores from a numbered list of the words', async () => {
    const core = createIdentityCore()
    const restore = useIdentityRestore(createIdentityApi(core.rpc), createWait().wait)
    restore.text.value = COMPUTER_WORDS.map((word, index) => `${index + 1}. ${word}`).join('\n')

    expect(await restore.restore()).toStrictEqual({ ...COMPUTER_IDENTITY })
    expect(core.sent.restored.map((sent) => sent.words)).toStrictEqual([[...COMPUTER_WORDS]])
  })

  it('says that some words are not valid and waits for nothing', async () => {
    const core = createIdentityCore()
    const { waited, wait } = createWait()
    const restore = useIdentityRestore(createIdentityApi(core.rpc), wait)
    restore.text.value = Array.from({ length: 12 }, () => 'zoo').join(' ')

    expect(await restore.restore()).toBeUndefined()
    expect(restore.problem.value).toBe('Some words are not valid.')
    expect(core.calls.getIdentity).toBe(0)
    expect(waited).toStrictEqual([])
    expect(restore.isBusy.value).toBe(false)
  })

  it.each([11, 13])('asks nothing of the core for %i words', async (count) => {
    const core = createIdentityCore()
    const restore = useIdentityRestore(createIdentityApi(core.rpc), createWait().wait)
    restore.text.value = Array.from({ length: count }, (_, index) => COMPUTER_WORDS[index % 12]).join(' ')

    expect(await restore.restore()).toBeUndefined()
    expect(core.calls.startRestore).toBe(0)
  })

  it('stops waiting after a minute and says that the restore finishes when the server answers', async () => {
    const core = createIdentityCore({ readsUntilRestored: Infinity })
    const { waited, wait } = createWait()
    const restore = useIdentityRestore(createIdentityApi(core.rpc), wait)
    restore.text.value = COMPUTER_WORDS.join(' ')

    expect(await restore.restore()).toBeUndefined()
    expect(restore.problem.value).toBe(RESTORE_WAITING)
    expect(waited.reduce((sum, ms) => sum + ms, 0)).toBe(60_000)
    expect(restore.isBusy.value).toBe(false)
  })

  it('says that nothing was restored when the server refused the restore', async () => {
    const core = createIdentityCore({ isChainOutdated: true })
    const restore = useIdentityRestore(createIdentityApi(core.rpc), createWait().wait)
    restore.text.value = COMPUTER_WORDS.join(' ')

    expect(await restore.restore()).toBeUndefined()
    expect(restore.problem.value).toBe(CHAIN_OUTDATED)
    expect(core.calls.getIdentity).toBe(1)
  })

  it('stops reading the identity and forgets the words when the person cancels', async () => {
    const core = createIdentityCore({ readsUntilRestored: Infinity })
    const { wait, getStarted } = createEndlessWait()
    const restore = useIdentityRestore(createIdentityApi(core.rpc), wait)
    restore.text.value = COMPUTER_WORDS.join(' ')

    const restoring = restore.restore()
    for (let attempt = 0; attempt < 50 && getStarted() === 0; attempt++) {
      await new Promise((resolve) => setTimeout(resolve, 0))
    }
    restore.cancel()

    expect(await restoring).toBeUndefined()
    expect(core.calls.getIdentity).toBe(0)
    expect(restore.text.value).toBe('')
    expect(restore.problem.value).toBe('')
    expect(restore.isBusy.value).toBe(false)
  })
})
