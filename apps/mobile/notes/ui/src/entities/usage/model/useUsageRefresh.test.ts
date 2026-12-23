/**
 * The read of the usage while the app is on the screen: at its start, on each return to it and every five minutes. The
 * real client reads from a plugin service held in memory; the timer, the visibility of the page and the identity are
 * stood in for, and the server answers a read when the test says so.
 */
import { afterEach, describe, expect, it } from 'vitest'
import { effectScope, shallowRef, type EffectScope } from 'vue'
import { flushPromises } from '@vue/test-utils'
import type { Timer } from '@numen/mobile-ui'
import { asValue } from '@numen/result'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { createPluginFetch, PluginRefusal } from '@/shared/testing/pluginFetch'
import { createUsageApi, type UsageApi } from '../api/usage'
import type { Usage } from '../lib/usage'
import { useUsageRefresh } from './useUsageRefresh'

const FIVE_MINUTES = 5 * 60 * 1000
const HALF: Usage = { percent: 50, resetsAt: '2027-01-13T12:00:00Z' }
const FULL: Usage = { percent: 100, resetsAt: '2027-01-13T12:00:00Z' }
const SERVER_AWAY = new PluginRefusal('unavailable', 'the server is away', 503)
const GARDENER = '3F2A 91C0 7D4E 1B88 5A60 C2F7 0E39 84D1'
const BAKER = '5B8E 20D4 0000 1111 2222 3333 4444 5555'

const scopes: EffectScope[] = []

function setVisibility(state: DocumentVisibilityState): void {
  Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => state })
  document.dispatchEvent(new Event('visibilitychange'))
}

afterEach(() => {
  for (const scope of scopes.splice(0)) scope.stop()
  setVisibility('visible')
})

function createStoppedTimer() {
  const tasks = new Map<number, { run: () => void; delay: number }>()
  let handles = 0
  const timer: Timer = {
    start: (run, delay) => {
      handles += 1
      tasks.set(handles, { run, delay })
      return handles
    },
    stop: (handle) => {
      tasks.delete(handle)
    },
  }
  return {
    timer,
    getDelays: () => [...tasks.values()].map((task) => task.delay),
    runNext: async (): Promise<void> => {
      const [entry] = tasks
      if (!entry) throw new Error('no timer runs')
      tasks.delete(entry[0])
      entry[1].run()
      await flushPromises()
    },
  }
}

function createPhone(options: { account?: string | undefined } = { account: GARDENER }) {
  const phone: { account: string | undefined; onIdentityRead: () => void } = {
    account: options.account,
    onIdentityRead: () => undefined,
  }
  const waiting: ((response: Response) => void)[] = []
  let reads = 0
  let hiddenReads = 0
  const api = createUsageApi(
    createPluginCaller('http://127.0.0.1:41234', 't0ken', () => {
      reads += 1
      if (document.visibilityState === 'hidden') hiddenReads += 1
      return new Promise((resolve) => waiting.push(resolve))
    }),
    'test.compute.service',
    {
      storage: createMemoryStorage(),
      identity: {
        getIdentity: () => {
          phone.onIdentityRead()
          return Promise.resolve(
            asValue(
              phone.account === undefined ? undefined : { accountFingerprint: phone.account },
            ),
          )
        },
      },
      getNow: () => Date.parse('2026-12-23T12:00:00Z'),
    },
  )
  const clock = createStoppedTimer()
  const started = shallowRef<UsageApi | undefined>()
  const start = async (): Promise<void> => {
    const scope = effectScope()
    scopes.push(scope)
    scope.run(() => useUsageRefresh(() => started.value, clock.timer))
    started.value = api
    await flushPromises()
  }
  let answers = 0
  const answer = async (value: unknown): Promise<void> => {
    const response = await createPluginFetch({ GetUsage: value }).fetch('http://test/GetUsage')
    const resolve = waiting.shift()
    if (!resolve) throw new Error('no read waits for an answer')
    answers += 1
    resolve(response)
    await flushPromises()
  }
  return Object.assign(phone, {
    api,
    clock,
    start,
    answer,
    countReads: () => reads,
    countAnswers: () => answers,
    countHiddenReads: () => hiddenReads,
  })
}

describe('useUsageRefresh', () => {
  it('reads the usage at the start of the app and every five minutes after an answer', async () => {
    const phone = createPhone()
    await phone.start()
    expect(phone.countReads()).toBe(1)
    await phone.answer(HALF)
    expect(phone.api.usage.value).toStrictEqual(HALF)
    expect(phone.clock.getDelays()).toStrictEqual([FIVE_MINUTES])

    await phone.clock.runNext()
    expect(phone.countReads()).toBe(2)
    await phone.answer(FULL)
    expect(phone.api.usage.value).toStrictEqual(FULL)
    expect(phone.clock.getDelays()).toStrictEqual([FIVE_MINUTES])
  })

  it('runs no timer while the app is hidden and reads again on the return', async () => {
    const phone = createPhone()
    await phone.start()
    await phone.answer(HALF)

    setVisibility('hidden')
    await flushPromises()
    expect(phone.clock.getDelays()).toStrictEqual([])
    expect(phone.countReads()).toBe(1)

    setVisibility('visible')
    await flushPromises()
    expect(phone.countReads()).toBe(2)
    await phone.answer(FULL)
    expect(phone.clock.getDelays()).toStrictEqual([FIVE_MINUTES])
  })

  it('starts no timer when the answer arrives while the app is hidden', async () => {
    const phone = createPhone()
    await phone.start()
    setVisibility('hidden')
    await phone.answer(HALF)

    expect(phone.clock.getDelays()).toStrictEqual([])
  })

  it('waits for the next moment after a failed read and keeps the usage', async () => {
    const phone = createPhone()
    await phone.start()
    await phone.answer(HALF)
    await phone.clock.runNext()
    await phone.answer(SERVER_AWAY)

    expect(phone.countReads()).toBe(2)
    expect(phone.api.usage.value).toStrictEqual(HALF)
    expect(phone.clock.getDelays()).toStrictEqual([FIVE_MINUTES])
  })

  it('starts no second read while one waits for its answer', async () => {
    const phone = createPhone()
    await phone.start()

    setVisibility('hidden')
    setVisibility('visible')
    await flushPromises()
    const opening = phone.api.getUsage()
    await flushPromises()
    expect(phone.countReads()).toBe(1)

    await phone.answer(HALF)
    expect(await opening).toStrictEqual({ ok: true, value: HALF })
    expect(phone.clock.getDelays()).toStrictEqual([FIVE_MINUTES])
  })

  it('starts no read while the read of an opened place waits for its answer', async () => {
    const phone = createPhone()
    await phone.start()
    await phone.answer(HALF)
    const opening = phone.api.getUsage()
    await flushPromises()
    expect(phone.countReads()).toBe(2)

    await phone.clock.runNext()

    expect(phone.countReads()).toBe(2)
    await phone.answer(FULL)
    expect(await opening).toStrictEqual({ ok: true, value: FULL })
  })

  it('reads nothing on a phone without an identity, and starts once the phone has one', async () => {
    const phone = createPhone({})
    await phone.start()
    setVisibility('hidden')
    setVisibility('visible')
    await flushPromises()
    await phone.clock.runNext()
    expect(phone.countReads()).toBe(0)

    phone.account = GARDENER
    phone.api.reloadForIdentity()
    await flushPromises()

    expect(phone.countReads()).toBe(1)
  })

  it('reads for the new identity while the read for the last one waits for its answer', async () => {
    const phone = createPhone()
    await phone.start()

    phone.account = BAKER
    phone.api.reloadForIdentity()
    await flushPromises()
    expect(phone.countReads()).toBe(2)

    await phone.answer(HALF)
    expect(phone.api.usage.value).toBeUndefined()
    await phone.answer(FULL)
    expect(phone.api.usage.value).toStrictEqual(FULL)
  })

  it('reads for an identity that changed while the app is hidden only on the return', async () => {
    const phone = createPhone()
    await phone.start()
    await phone.answer(HALF)

    setVisibility('hidden')
    phone.account = BAKER
    phone.api.reloadForIdentity()
    await flushPromises()
    expect(phone.api.usage.value).toBeUndefined()
    expect(phone.countReads()).toBe(1)

    setVisibility('visible')
    await flushPromises()
    expect(phone.countReads()).toBe(2)
  })

  it.each([1, 2])('reads nothing when identity read %i ends in a hidden app', async (hiding) => {
    const phone = createPhone()
    let identityReads = 0
    phone.onIdentityRead = () => {
      identityReads += 1
      if (identityReads === hiding) setVisibility('hidden')
    }

    await phone.start()

    expect(phone.countHiddenReads()).toBe(0)
  })

  it('reads for the new identity when it changes while the last one is read', async () => {
    const phone = createPhone()
    phone.onIdentityRead = () => {
      phone.onIdentityRead = () => undefined
      queueMicrotask(() => {
        phone.account = BAKER
        phone.api.reloadForIdentity()
      })
    }

    await phone.start()
    while (phone.countAnswers() < phone.countReads()) await phone.answer(FULL)

    expect(phone.api.usage.value).toStrictEqual(FULL)
  })

  it('stops with the scope that called it', async () => {
    const phone = createPhone()
    await phone.start()
    await phone.answer(HALF)

    for (const scope of scopes.splice(0)) scope.stop()
    setVisibility('visible')
    await flushPromises()

    expect(phone.clock.getDelays()).toStrictEqual([])
    expect(phone.countReads()).toBe(1)
  })
})
