/**
 * The health items of the plugins, read through the real health client from a core held in memory that sends the
 * items it holds and keeps the stream open until the window stops it.
 */
import { describe, expect, it } from 'vitest'
import { effectScope, ref } from 'vue'
import { flushPromises } from '@vue/test-utils'
import { createCoreTransport } from '@numen/core-client/testing'
import { createMobileClients } from '@/shared/api/clients'
import { createPluginHealthApi } from '../api/health'
import { usePluginHealth } from './usePluginHealth'

const LIMIT = {
  pluginId: 'org.example.compute',
  key: 'chat-limit',
  text: 'Example chat limit reached until 1 January 2027',
}

function createHealthCore() {
  const streams: AbortSignal[] = []
  const transport = createCoreTransport({
    pluginHealth: {
      watchHealth: async function* (_request, context) {
        streams.push(context.signal)
        yield { items: [LIMIT] }
        await new Promise((resolve) => context.signal.addEventListener('abort', resolve))
      },
    },
  })
  return { api: createPluginHealthApi(createMobileClients(transport).pluginHealth), streams }
}

describe('the health items of the plugins', () => {
  it('are followed while shown and no longer once hidden', async () => {
    const core = createHealthCore()
    const isShown = ref(false)
    const scope = effectScope()
    const health = scope.run(() => usePluginHealth(core.api, isShown))
    await flushPromises()
    expect(core.streams).toHaveLength(0)

    isShown.value = true
    await flushPromises()
    expect(health?.lines.value).toStrictEqual([{ id: 'org.example.compute/chat-limit', text: LIMIT.text }])

    isShown.value = false
    await flushPromises()
    expect(core.streams.map((signal) => signal.aborted)).toStrictEqual([true])
    scope.stop()
  })

  it('stop being followed when the screen goes', async () => {
    const core = createHealthCore()
    const scope = effectScope()
    scope.run(() => usePluginHealth(core.api, ref(true)))
    await flushPromises()

    scope.stop()
    await flushPromises()

    expect(core.streams.map((signal) => signal.aborted)).toStrictEqual([true])
  })
})
