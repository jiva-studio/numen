/** The text of one health item, read through the real health client from a core held in memory. */
import { describe, expect, it } from 'vitest'
import { createCoreTransport } from '@numen/core-client/testing'
import { createPluginHealthApi } from './health'

const LIMIT = {
  pluginId: 'org.example.compute',
  key: 'limit',
  text: 'Monthly limit reached until 1 January 2027',
}

function createHealthCore(items: readonly (typeof LIMIT)[]) {
  const streams: AbortSignal[] = []
  const transport = createCoreTransport({
    pluginHealth: {
      watchHealth: async function* (_request, context) {
        streams.push(context.signal)
        yield { items: [...items] }
        await new Promise((resolve) => context.signal.addEventListener('abort', resolve))
      },
    },
  })
  return { api: createPluginHealthApi(transport), streams }
}

describe('the text of a health item', () => {
  it('is the text the plugin reports under the key, and the stream it was read from is closed', async () => {
    const others = [
      { pluginId: 'org.example.speech', key: 'limit', text: 'Another plugin' },
      { pluginId: 'org.example.compute', key: 'model', text: 'Another key' },
    ]
    const core = createHealthCore([...others, LIMIT])

    const text = await core.api.readHealthText('org.example.compute', 'limit')

    expect(text).toBe(LIMIT.text)
    expect(core.streams.map((signal) => signal.aborted)).toStrictEqual([true])
  })

  it('is undefined when the plugin reports nothing under the key', async () => {
    const core = createHealthCore([{ ...LIMIT, pluginId: 'org.example.speech' }])

    expect(await core.api.readHealthText('org.example.compute', 'limit')).toBeUndefined()
  })
})
