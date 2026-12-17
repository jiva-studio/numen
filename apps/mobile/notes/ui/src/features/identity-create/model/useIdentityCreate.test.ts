/**
 * How the phone makes a new identity: the core makes the 12 recovery words, and the identity is created from them once.
 */
import { describe, expect, it } from 'vitest'
import { createIdentityApi } from '@/entities/identity'
import { RECOVERY_WORDS, createIdentityCore } from '@/shared/testing/identityCore'
import { useIdentityCreate } from './useIdentityCreate'

const NOT_RESPONDING = 'Numen is not responding; retrying'
const NOT_SAVED = 'The identity could not be saved. Check the screen lock of the phone.'

function createIdentity(options: Parameters<typeof createIdentityCore>[0] = {}) {
  const core = createIdentityCore(options)
  return { core, create: useIdentityCreate(createIdentityApi(core.rpc)) }
}

describe('useIdentityCreate', () => {
  it('holds no words and no problem before the words are made', () => {
    const { create } = createIdentity()

    expect(create.words.value).toStrictEqual([])
    expect(create.problem.value).toBe('')
    expect(create.isBusy.value).toBe(false)
  })

  it('creates nothing before the words are made', async () => {
    const { core, create } = createIdentity()

    expect(await create.finish()).toBeUndefined()
    expect(core.calls.createIdentity).toBe(0)
    expect(create.problem.value).toBe('')
  })

  it('makes the 12 recovery words', async () => {
    const { create } = createIdentity()

    expect(await create.start()).toBe(true)

    expect(create.words.value).toStrictEqual(RECOVERY_WORDS)
    expect(create.problem.value).toBe('')
  })

  it('says why the words were not made, and makes them on the next try', async () => {
    const { create } = createIdentity({ failingCalls: { generateRecoveryWords: 1 } })

    expect(await create.start()).toBe(false)
    expect(create.words.value).toStrictEqual([])
    expect(create.problem.value).toBe(NOT_RESPONDING)

    expect(await create.start()).toBe(true)
    expect(create.words.value).toStrictEqual(RECOVERY_WORDS)
    expect(create.problem.value).toBe('')
  })

  it('creates the identity of the words once and gives it again on every later call', async () => {
    const { core, create } = createIdentity()
    await create.start()

    const created = await create.finish()

    expect(created).toBeDefined()
    expect(core.sent.created).toStrictEqual([[...RECOVERY_WORDS]])
    expect(create.isBusy.value).toBe(false)
    expect(await create.finish()).toBe(created)
    expect(core.calls.createIdentity).toBe(1)
  })

  it('is busy while the identity is created and creates it once for two taps', async () => {
    const { core, create } = createIdentity()
    await create.start()

    const first = create.finish()
    expect(create.isBusy.value).toBe(true)
    const second = create.finish()

    expect(await second).toBeUndefined()
    expect(await first).toBeDefined()
    expect(core.calls.createIdentity).toBe(1)
    expect(create.isBusy.value).toBe(false)
  })

  it('says why the identity was not created, keeps the words, and creates it on the next try', async () => {
    const { core, create } = createIdentity({ failingCalls: { createIdentity: 1 } })
    await create.start()

    expect(await create.finish()).toBeUndefined()
    expect(create.problem.value).toBe(NOT_SAVED)
    expect(create.words.value).toStrictEqual(RECOVERY_WORDS)
    expect(create.isBusy.value).toBe(false)

    expect(await create.finish()).toBeDefined()
    expect(create.problem.value).toBe('')
    expect(core.calls.createIdentity).toBe(2)
  })

  it('forgets the words and the problem on clear', async () => {
    const { create } = createIdentity({ failingCalls: { createIdentity: 1 } })
    await create.start()
    await create.finish()

    create.clear()

    expect(create.words.value).toStrictEqual([])
    expect(create.problem.value).toBe('')
  })

  it('creates another identity after clear', async () => {
    const { core, create } = createIdentity()
    await create.start()
    await create.finish()

    create.clear()
    await create.start()

    expect(await create.finish()).toBeDefined()
    expect(core.calls.createIdentity).toBe(2)
  })
})
