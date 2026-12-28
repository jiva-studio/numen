/**
 * The health items of the plugins, read through the real health client from a core held in memory that sends the
 * items it holds and keeps the stream open until the window stops it.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import { flushPromises } from '@vue/test-utils'
import { createCoreTransport } from '@numen/core-client/testing'
import { setPluginLocales } from '@numen/plugin-host'
import { createTranslator, getLanguage, setLanguage } from '@numen/ui'
import { createPluginHealthApi } from '../api/health'
import { usePluginHealth } from './usePluginHealth'

const LIMIT = {
  pluginId: 'org.example.compute',
  key: 'limit',
  text: 'Monthly limit reached until 1 January 2027',
}

const setComputeTexts = () =>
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
    { createTranslator, getLanguage },
  )

function createHealthCore(item: typeof LIMIT & { params?: Record<string, string> } = LIMIT) {
  const streams: AbortSignal[] = []
  const transport = createCoreTransport({
    pluginHealth: {
      watchHealth: async function* (_request, context) {
        streams.push(context.signal)
        yield { items: [item] }
        await new Promise((resolve) => context.signal.addEventListener('abort', resolve))
      },
    },
  })
  return { api: createPluginHealthApi(transport), streams }
}

afterEach(() => {
  vi.useRealTimers()
  setLanguage('en')
  setPluginLocales([], { createTranslator, getLanguage })
})

describe('the health items of the plugins', () => {
  it('are followed over one stream until the last scope is disposed', async () => {
    const core = createHealthCore()
    const home = effectScope()
    const settings = effectScope()
    const health = home.run(() => usePluginHealth(core.api))
    settings.run(() => usePluginHealth(core.api))
    await flushPromises()
    expect(health?.lines.value).toStrictEqual([
      { id: 'org.example.compute/limit', key: 'limit', text: LIMIT.text, severity: 'error' },
    ])

    settings.stop()
    await flushPromises()
    expect(core.streams.map((signal) => signal.aborted)).toStrictEqual([false])

    home.stop()
    await flushPromises()
    expect(core.streams.map((signal) => signal.aborted)).toStrictEqual([true])
  })

  it('change with the language when the plugin reports a key', async () => {
    setComputeTexts()
    const core = createHealthCore({ ...LIMIT, text: 'health.limit', params: { count: '3' } })
    const scope = effectScope()
    const health = scope.run(() => usePluginHealth(core.api))
    const listTexts = () => health?.lines.value.map((line) => line.text)
    await flushPromises()
    expect(listTexts()).toStrictEqual(['3 hours are used'])

    setLanguage('ru')

    expect(listTexts()).toStrictEqual(['Использовано часов: 3'])
    scope.stop()
  })

  it('are followed again after the core ends the stream', async () => {
    vi.useFakeTimers()
    let opened = 0
    const api = createPluginHealthApi(
      createCoreTransport({
        pluginHealth: {
          watchHealth: async function* () {
            opened += 1
            yield { items: opened === 1 ? [LIMIT] : [] }
          },
        },
      }),
    )
    const scope = effectScope()
    const health = scope.run(() => usePluginHealth(api))
    await vi.advanceTimersByTimeAsync(100)
    expect(health?.lines.value).toHaveLength(1)

    await vi.advanceTimersByTimeAsync(1000)
    expect(health?.lines.value).toHaveLength(0)
    scope.stop()
  })
})
