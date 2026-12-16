/**
 * What a call of a plugin service sends to the core and what the page makes of the answer: JSON for a call, Server-Sent
 * Events for a stream.
 */
import { describe, expect, it } from 'vitest'
import { createPluginFetch, PluginRefusal, waitForStream } from '@/shared/testing/pluginFetch'
import { createPluginCaller } from './pluginService'

const BASE = 'http://127.0.0.1:41234'
const SERVICE = 'test.plugin.service'

const readAll = async <T, R>(stream: AsyncGenerator<T, R>): Promise<{ items: T[]; result: R }> => {
  const items: T[] = []
  for (;;) {
    const next = await stream.next()
    if (next.done === true) return { items, result: next.value }
    items.push(next.value)
  }
}

describe('createPluginCaller.call', () => {
  it('posts the request as JSON to the method of the service with the token of the core', async () => {
    const plugin = createPluginFetch({ PreviewConnect: { differCount: 0 } })
    const caller = createPluginCaller(BASE, 't0ken', plugin.fetch)

    const answer = await caller.call(SERVICE, 'PreviewConnect', { vaultId: 'v1', remoteId: 'r1' })

    expect(answer).toStrictEqual({ ok: true, value: { differCount: 0 } })
    const [request] = plugin.requests
    expect(request?.url).toBe(`${BASE}/${SERVICE}/PreviewConnect`)
    expect(request?.headers.get('Authorization')).toBe('Bearer t0ken')
    expect(request?.headers.get('Content-Type')).toBe('application/json')
    expect(request?.body).toStrictEqual({ vaultId: 'v1', remoteId: 'r1' })
  })

  it('asks the core not to start the plugin only when the call says so', async () => {
    const plugin = createPluginFetch({ ListRemoteVaults: { vaults: [] } })
    const caller = createPluginCaller(BASE, 't0ken', plugin.fetch)

    await caller.call(SERVICE, 'ListRemoteVaults', {})
    await caller.call(SERVICE, 'ListRemoteVaults', {}, { startsPlugin: false })

    expect(plugin.requests.map((request) => request.headers.get('Numen-Start-Plugin'))).toStrictEqual([
      null,
      'never',
    ])
  })

  it('returns the code and the message of a refusal', async () => {
    const plugin = createPluginFetch({
      ListRemoteVaults: new PluginRefusal('requirement_unmet', 'Numen Sync needs an identity', 412),
    })
    const caller = createPluginCaller(BASE, 't0ken', plugin.fetch)

    expect(await caller.call(SERVICE, 'ListRemoteVaults', {})).toStrictEqual({
      ok: false,
      error: { code: 'requirement_unmet', message: 'Numen Sync needs an identity' },
    })
  })

  it('returns unavailable when the core cannot be reached', async () => {
    const caller = createPluginCaller(BASE, 't0ken', (async () => {
      throw new TypeError('Failed to fetch')
    }) as typeof fetch)

    const answer = await caller.call(SERVICE, 'ListRemoteVaults', {})

    expect(answer.ok).toBe(false)
    expect(answer.ok ? undefined : answer.error.code).toBe('unavailable')
  })
})

describe('createPluginCaller.stream', () => {
  it('yields each event of the stream and ends with no failure', async () => {
    const plugin = createPluginFetch()
    const caller = createPluginCaller(BASE, 't0ken', plugin.fetch)

    const reading = readAll(caller.stream(SERVICE, 'WatchStatus', {}, new AbortController().signal))
    const stream = await waitForStream(plugin)
    stream.send({ n: 1 })
    stream.send({ n: 2 })
    stream.end()

    expect(await reading).toStrictEqual({ items: [{ n: 1 }, { n: 2 }], result: null })
    expect(stream.request.url).toBe(`${BASE}/${SERVICE}/WatchStatus`)
    expect(stream.request.headers.get('Accept')).toBe('text/event-stream')
    expect(stream.request.headers.get('Authorization')).toBe('Bearer t0ken')
  })

  it('returns the failure of an error event', async () => {
    const plugin = createPluginFetch()
    const caller = createPluginCaller(BASE, 't0ken', plugin.fetch)

    const reading = readAll(caller.stream(SERVICE, 'WatchStatus', {}, new AbortController().signal))
    const stream = await waitForStream(plugin)
    stream.send({ n: 1 })
    stream.fail('unavailable', 'the server is away')

    expect(await reading).toStrictEqual({
      items: [{ n: 1 }],
      result: { code: 'unavailable', message: 'the server is away' },
    })
  })

  it('returns the refusal of a stream the core does not open', async () => {
    const plugin = createPluginFetch({
      WatchStatus: new PluginRefusal('requirement_unmet', 'Numen Sync needs an identity', 412),
    })
    const caller = createPluginCaller(BASE, 't0ken', plugin.fetch)

    expect(await readAll(caller.stream(SERVICE, 'WatchStatus', {}, new AbortController().signal))).toStrictEqual({
      items: [],
      result: { code: 'requirement_unmet', message: 'Numen Sync needs an identity' },
    })
  })

  it('ends with no failure when the page aborts it', async () => {
    const plugin = createPluginFetch()
    const caller = createPluginCaller(BASE, 't0ken', plugin.fetch)
    const abort = new AbortController()

    const reading = readAll(caller.stream(SERVICE, 'WatchStatus', {}, abort.signal))
    const stream = await waitForStream(plugin)
    stream.send({ n: 1 })
    await new Promise((resolve) => setTimeout(resolve, 0))
    abort.abort()

    expect(await reading).toStrictEqual({ items: [{ n: 1 }], result: null })
  })
})
