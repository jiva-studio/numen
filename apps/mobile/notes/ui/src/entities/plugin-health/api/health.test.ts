/** The text of one health item, read through the real health client from a core held in memory. */
import { afterEach, describe, expect, it } from 'vitest'
import { createCoreTransport } from '@numen/core-client/testing'
import { setPluginLocales } from '@numen/plugin-host'
import { createTranslator, setLanguage } from '@numen/ui'
import { createPluginHealthApi } from './health'

const LIMIT = {
  pluginId: 'org.example.compute',
  key: 'limit',
  text: 'Monthly limit reached until 1 January 2027',
}

const HEALTH_OK = 1

function createHealthCore(
  items: readonly (typeof LIMIT & { params?: Record<string, string>; severity?: number })[],
) {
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

afterEach(() => {
  setLanguage('en')
  setPluginLocales([], createTranslator)
})

describe('the text of a health item', () => {
  it('passes a confirmed clear to announcements and keeps it out of the problems list', async () => {
    const core = createHealthCore([
      { ...LIMIT, severity: HEALTH_OK, text: '' },
      { ...LIMIT, key: 'network' },
    ])
    const stop = core.api.followHealthLines()
    try {
      await expect
        .poll(() => core.api.known.value.map((line) => line.key))
        .toStrictEqual(['network'])
      expect(core.api.cleared.value).toStrictEqual(['org.example.compute/limit'])
    } finally {
      stop()
    }
  })

  it('is the sentence of the key in the current language', async () => {
    setPluginLocales(
      [
        {
          id: LIMIT.pluginId,
          locales: {
            en: '{"health.limit": "{count} hours are used"}',
            ru: '{"health.limit": "Использовано часов: {count}"}',
          },
        },
      ],
      createTranslator,
    )
    setLanguage('ru')
    const core = createHealthCore([{ ...LIMIT, text: 'health.limit', params: { count: '3' } }])

    expect(await core.api.readHealthText('org.example.compute', 'limit')).toBe(
      'Использовано часов: 3',
    )
  })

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
