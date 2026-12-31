/**
 * Where the requests of the page go: a call to the port of the core, a stream to a port the core opened for streams.
 * The core here answers a port by its index, and a stream that stays open until the test ends it.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createPluginFetch, type OpenStream } from '@/shared/testing/pluginFetch'
import { createStreamFetch } from './streamFetch'

const CORE = 'http://127.0.0.1:41234'
const EVENTS = { method: 'POST', headers: { Accept: 'text/event-stream' }, body: '{}' }

function createCore(openPort = (index: number): unknown => ({ port: 50000 + index })) {
  const core = createPluginFetch({
    OpenStreamPort: (body: unknown) => openPort((body as { index: number }).index),
    GetSettings: {},
  })
  vi.stubGlobal('fetch', core.fetch)
  const send = createStreamFetch(CORE, 't0ken')
  return {
    core,
    send,
    openStreams: (count: number, init: RequestInit = EVENTS) =>
      Promise.all(Array.from({ length: count }, () => send(`${CORE}/test.service/Watch`, init))),
    getStreamPorts: () => core.streams.map(({ request }) => new URL(request.url).port),
  }
}

const getStream = (streams: readonly OpenStream[], index: number): OpenStream => {
  const stream = streams[index]
  if (stream === undefined) throw new Error(`the page opened no stream ${index}`)
  return stream
}

const repeat = (port: string, count: number): string[] => Array.from({ length: count }, () => port)

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('createStreamFetch', () => {
  it('sends a call to the port of the core', async () => {
    const { core, send } = createCore()

    await send(`${CORE}/numen.v1.SettingsService/GetSettings`, { method: 'POST', body: '{}' })

    expect(core.requests.map((request) => request.url)).toStrictEqual([
      `${CORE}/numen.v1.SettingsService/GetSettings`,
    ])
  })

  it('sends six streams to a port and the next ones to a further port', async () => {
    const { core, openStreams, getStreamPorts } = createCore()

    await openStreams(13)

    expect(getStreamPorts().sort()).toStrictEqual([
      ...repeat('50000', 6),
      ...repeat('50001', 6),
      '50002',
    ])
    const opened = core.getRequests('OpenStreamPort')
    expect(opened.map((request) => request.body)).toStrictEqual([
      { index: 0 },
      { index: 1 },
      { index: 2 },
    ])
    expect(opened.map((request) => request.headers.get('Authorization'))).toStrictEqual(
      repeat('Bearer t0ken', 3),
    )
  })

  it('sends a stream of the core protocol to a port for streams with its headers', async () => {
    const { core, send } = createCore()

    await send(`${CORE}/numen.v1.VaultService/WatchVaultChanges`, {
      method: 'POST',
      headers: new Headers({
        'Content-Type': 'application/connect+json',
        Authorization: 'Bearer t0ken',
      }),
    })

    const request = core.getRequests('WatchVaultChanges')[0]
    expect(request?.url).toBe('http://127.0.0.1:50000/numen.v1.VaultService/WatchVaultChanges')
    expect(request?.headers.get('Authorization')).toBe('Bearer t0ken')
  })

  it('gives the place of a stream that ended to the next stream', async () => {
    const { core, openStreams, getStreamPorts } = createCore()
    const [first] = await openStreams(6)

    getStream(core.streams, 0).send({ text: 'Anemone' })
    getStream(core.streams, 0).close()
    expect(await first?.text()).toBe('data: {"text":"Anemone"}\n\n')
    await openStreams(1)

    expect(getStreamPorts()).toStrictEqual(repeat('50000', 7))
  })

  it('gives the place of a cancelled stream to the next stream', async () => {
    const { core, openStreams, getStreamPorts } = createCore()
    const [first] = await openStreams(6)

    await first?.body?.cancel()
    await openStreams(1)

    expect(getStream(core.streams, 0).isCancelled()).toBe(true)
    expect(getStreamPorts()).toStrictEqual(repeat('50000', 7))
  })

  it('gives the place of an aborted stream to the next stream', async () => {
    const { openStreams, getStreamPorts } = createCore()
    const stop = new AbortController()
    const [aborted] = await openStreams(1, { ...EVENTS, signal: stop.signal })
    await openStreams(5)

    stop.abort()
    await expect(aborted?.text()).rejects.toThrow('aborted')
    await openStreams(2)

    expect(getStreamPorts()).toStrictEqual([...repeat('50000', 7), '50001'])
  })

  it('fails a stream when the core opens no port and asks again for the next stream', async () => {
    let answer: unknown = {}
    const { openStreams, getStreamPorts } = createCore(() => answer)

    await expect(openStreams(1)).rejects.toThrow('the core opened no port for streams')
    answer = { port: 50000 }
    await openStreams(6)

    expect(getStreamPorts()).toStrictEqual(repeat('50000', 6))
  })
})
