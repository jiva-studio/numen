/** The usage of the allowance, read through the real client from a plugin service held in memory. */
import { describe, expect, it } from 'vitest'
import { effectScope, ref, type Ref } from 'vue'
import { flushPromises } from '@vue/test-utils'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createPluginFetch, PluginRefusal } from '@/shared/testing/pluginFetch'
import { createUsageApi } from '../api/usage'
import type { Usage } from '../lib/usage'
import { useUsage } from './useUsage'

const HALF: Usage = { percent: 50, resetsAt: '2027-01-13T12:00:00Z' }
const FULL: Usage = { percent: 100, resetsAt: '2027-01-13T12:00:00Z' }

const readAs = (fetcher: typeof fetch, isShown: Ref<boolean>) => {
  const api = createUsageApi(
    createPluginCaller('http://127.0.0.1:41234', 't0ken', fetcher),
    'test.compute.service',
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

  it('is no longer known after a read that failed', async () => {
    const answers: unknown[] = [HALF, new PluginRefusal('unavailable', 'the server is away', 503)]
    const isShown = ref(true)
    const usage = readAs(createPluginFetch({ GetUsage: () => answers.shift() }).fetch, isShown)
    await flushPromises()
    expect(usage.value).toStrictEqual(HALF)

    isShown.value = false
    await flushPromises()
    isShown.value = true
    await flushPromises()

    expect(usage.value).toBeUndefined()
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
