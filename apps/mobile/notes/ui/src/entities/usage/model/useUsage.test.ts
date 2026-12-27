/**
 * The usage of the allowance, read through the real client from a plugin service held in memory and kept in a storage
 * held in memory. A start of the app is a new client over the same storage; the identity and the clock are stood in for.
 * A place records every usage it drew while it was open, and the server answers a read when the test says so.
 */
import { describe, expect, it } from 'vitest'
import { effectScope, nextTick, ref, watch, type Ref } from 'vue'
import { flushPromises } from '@vue/test-utils'
import { asValue } from '@numen/result'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { createPluginFetch, PluginRefusal } from '@/shared/testing/pluginFetch'
import { createUsageApi, type UsageApi } from '../api/usage'
import type { Usage } from '../lib/usage'
import { useUsage } from './useUsage'

const HALF: Usage = { percent: 50, resetsAt: '2027-01-13T12:00:00Z' }
const FULL: Usage = { percent: 100, resetsAt: '2027-01-13T12:00:00Z' }
const RESET = Date.parse(HALF.resetsAt)
const TODAY = Date.parse('2026-12-23T12:00:00Z')

const GARDENER = '3F2A 91C0 7D4E 1B88 5A60 C2F7 0E39 84D1'
const BAKER = '5B8E 20D4 0000 1111 2222 3333 4444 5555'

const SERVER_AWAY = new PluginRefusal('unavailable', 'the server is away', 503)
const NO_IDENTITY = new PluginRefusal('failed_precondition', 'This device has no identity.', 412)

function createPlace(api: UsageApi) {
  const isShown = ref(false)
  const drawn: (Usage | undefined)[] = []
  const usage = effectScope().run(() => {
    const read = useUsage(api, isShown)
    watch(
      [isShown, read.usage],
      ([isOpen, shown]) => {
        if (isOpen) drawn.push(shown)
      },
      { flush: 'post' },
    )
    return read.usage
  })
  if (!usage) throw new Error('the scope is not active')
  return {
    usage,
    drawn,
    open: async (): Promise<void> => {
      isShown.value = true
      await nextTick()
    },
    close: async (): Promise<void> => {
      isShown.value = false
      await flushPromises()
    },
  }
}

function createPhone() {
  const storage = createMemoryStorage()
  const waiting: ((response: Response) => void)[] = []
  const phone: { account: string | undefined; now: number } = { account: GARDENER, now: TODAY }

  const createApi = (): UsageApi =>
    createUsageApi(
      createPluginCaller(
        'http://127.0.0.1:41234',
        't0ken',
        () => new Promise((resolve) => waiting.push(resolve)),
      ),
      'test.compute.service',
      {
        storage,
        identity: {
          getIdentity: () =>
            Promise.resolve(
              asValue(
                phone.account === undefined ? undefined : { accountFingerprint: phone.account },
              ),
            ),
        },
        getNow: () => phone.now,
      },
    )

  async function answerLastRead(value: unknown): Promise<void> {
    const response = await createPluginFetch({ GetUsage: value }).fetch('http://test/GetUsage')
    const resolve = waiting.pop()
    if (!resolve) throw new Error('no read waits for an answer')
    resolve(response)
    await flushPromises()
  }

  async function restart() {
    const place = createPlace(createApi())
    await flushPromises()
    return place
  }

  async function showUsage(usage: Usage) {
    const place = await restart()
    await place.open()
    await answerLastRead(usage)
    return place
  }

  return Object.assign(phone, {
    storage,
    createApi,
    answerLastRead,
    restart,
    showUsage,
    countWaitingReads: () => waiting.length,
  })
}

const readAs = (fetcher: typeof fetch, isShown: Ref<boolean>) => {
  const api = createUsageApi(
    createPluginCaller('http://127.0.0.1:41234', 't0ken', fetcher),
    'test.compute.service',
    {
      storage: createMemoryStorage(),
      identity: { getIdentity: () => Promise.resolve(asValue({ accountFingerprint: GARDENER })) },
      getNow: () => TODAY,
    },
  )
  const read = effectScope().run(() => useUsage(api, isShown))
  if (!read) throw new Error('the scope is not active')
  return read.usage
}

describe('the usage of the allowance', () => {
  it('is read each time it is shown and at no other time', async () => {
    const plugin = createPluginFetch({ GetUsage: HALF })
    const isShown = ref(false)
    const usage = readAs(plugin.fetch, isShown)
    await flushPromises()
    expect(plugin.requests).toHaveLength(0)

    isShown.value = true
    await flushPromises()
    expect(usage.value).toStrictEqual(HALF)
    expect(plugin.requests.map((one) => one.url)).toStrictEqual([
      'http://127.0.0.1:41234/test.compute.service/GetUsage',
    ])

    isShown.value = false
    await flushPromises()
    expect(plugin.requests).toHaveLength(1)
    isShown.value = true
    await flushPromises()
    expect(plugin.requests).toHaveLength(2)
  })

  it('is not known after an answer without a usage', async () => {
    const usage = readAs(createPluginFetch({ GetUsage: {} }).fetch, ref(true))
    await flushPromises()

    expect(usage.value).toBeUndefined()
  })

  it('ignores the late answer of an earlier read', async () => {
    const answers: ((usage: Usage) => void)[] = []
    const isShown = ref(true)
    const usage = readAs(
      () =>
        new Promise((resolve) => answers.push((one) => resolve(new Response(JSON.stringify(one))))),
      isShown,
    )
    await flushPromises()
    isShown.value = false
    await flushPromises()
    isShown.value = true
    await flushPromises()

    answers[1]?.(FULL)
    await flushPromises()
    answers[0]?.(HALF)
    await flushPromises()

    expect(usage.value).toStrictEqual(FULL)
  })
})

describe('the kept usage of the allowance', () => {
  it('is shown at once on the next opening and after a restart, before the server answered', async () => {
    const phone = createPhone()
    const place = await phone.showUsage(HALF)
    await place.close()

    await place.open()
    expect(place.usage.value).toStrictEqual(HALF)

    const restarted = await phone.restart()
    await restarted.open()
    expect(restarted.usage.value).toStrictEqual(HALF)
  })

  it('asks the server for nothing after a restart until it is shown', async () => {
    const phone = createPhone()
    await phone.showUsage(HALF)

    const restarted = await phone.restart()
    expect(phone.countWaitingReads()).toBe(0)

    await restarted.open()
    await flushPromises()
    expect(phone.countWaitingReads()).toBe(1)
    expect(restarted.usage.value).toStrictEqual(HALF)
  })

  it('gives way to a new answer with no gap, and the new one is kept', async () => {
    const phone = createPhone()
    await phone.showUsage(HALF)

    const restarted = await phone.restart()
    await restarted.open()
    await phone.answerLastRead(FULL)
    expect(restarted.usage.value).toStrictEqual(FULL)
    expect(restarted.drawn).not.toContain(undefined)

    const again = await phone.restart()
    await again.open()
    expect(again.usage.value).toStrictEqual(FULL)
  })

  it('is one for every place that shows it', async () => {
    const phone = createPhone()
    const api = phone.createApi()
    const vaults = createPlace(api)
    const subscription = createPlace(api)
    await vaults.open()
    await phone.answerLastRead(HALF)

    await subscription.open()
    expect(subscription.usage.value).toStrictEqual(HALF)
    await phone.answerLastRead(FULL)

    expect(vaults.usage.value).toStrictEqual(FULL)
  })

  it.each([
    ['the server is away', SERVER_AWAY],
    ['the answer holds no usage', {}],
  ])('stays after a later read that failed because %s', async (_reason, failure) => {
    const phone = createPhone()
    const place = await phone.showUsage(HALF)
    await place.close()

    await place.open()
    await phone.answerLastRead(failure)
    expect(place.usage.value).toStrictEqual(HALF)

    const restarted = await phone.restart()
    await restarted.open()
    expect(restarted.usage.value).toStrictEqual(HALF)
  })

  it('is shown until the allowance resets and not from then on', async () => {
    const phone = createPhone()
    await phone.showUsage(HALF)
    phone.now = RESET - 1
    const place = await phone.restart()
    await place.open()
    expect(place.usage.value).toStrictEqual(HALF)
    await place.close()
    place.drawn.length = 0

    phone.now = RESET
    await place.open()
    await flushPromises()
    expect(place.drawn).not.toContainEqual(HALF)

    const restarted = await phone.restart()
    await restarted.open()
    await flushPromises()
    expect(restarted.drawn).not.toContainEqual(HALF)
  })

  it('is removed by the answer that the phone has no identity', async () => {
    const phone = createPhone()
    await phone.showUsage(HALF)
    const place = await phone.restart()
    await place.open()
    expect(place.usage.value).toStrictEqual(HALF)

    phone.account = undefined
    await phone.answerLastRead(NO_IDENTITY)
    expect(place.usage.value).toBeUndefined()

    phone.account = GARDENER
    const restarted = await phone.restart()
    await restarted.open()
    await flushPromises()
    expect(restarted.drawn).not.toContainEqual(HALF)
  })

  it('is not shown after a restart with another identity', async () => {
    const phone = createPhone()
    await phone.showUsage(HALF)
    const place = await phone.restart()
    await place.open()
    expect(place.usage.value).toStrictEqual(HALF)

    phone.account = BAKER
    const restarted = await phone.restart()
    await restarted.open()
    await phone.answerLastRead(SERVER_AWAY)

    expect(restarted.drawn).not.toContainEqual(HALF)
  })

  it('is hidden when the api reloads for another identity', async () => {
    const phone = createPhone()
    const api = phone.createApi()
    const place = createPlace(api)
    await place.open()
    await phone.answerLastRead(HALF)
    expect(place.usage.value).toStrictEqual(HALF)

    phone.account = BAKER
    api.reloadForIdentity()
    expect(place.usage.value).toBeUndefined()
    await flushPromises()

    expect(place.usage.value).toBeUndefined()
  })

  it('is not taken from an answer that arrives after the identity changed', async () => {
    const phone = createPhone()
    const place = await phone.restart()
    await place.open()
    await flushPromises()

    phone.account = BAKER
    await phone.answerLastRead(HALF)
    expect(place.drawn).not.toContainEqual(HALF)

    const restarted = await phone.restart()
    await restarted.open()
    await flushPromises()
    expect(restarted.drawn).not.toContainEqual(HALF)
  })

  it.each(['', 'half', 'null', '42', '[]', '{}'])(
    'is ignored when the storage holds %o in its place',
    async (unreadable) => {
      const phone = createPhone()
      await phone.showUsage(HALF)
      expect(phone.storage.items.size).toBeGreaterThan(0)
      for (const key of phone.storage.items.keys()) phone.storage.setItem(key, unreadable)

      const restarted = await phone.restart()
      await restarted.open()
      await flushPromises()
      expect(restarted.usage.value).toBeUndefined()
      await phone.answerLastRead(FULL)

      expect(restarted.usage.value).toStrictEqual(FULL)
    },
  )
})
