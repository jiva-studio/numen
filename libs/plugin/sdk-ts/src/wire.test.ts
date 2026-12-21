import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApi } from './api'
import { getOrigin } from './transport'
import { setWire } from './wire'

interface Sent {
  readonly url: string
  readonly authorization: string | null
}

const createRecordingFetch = (sent: Sent[]): typeof fetch =>
  (async (url: RequestInfo | URL, init?: RequestInit) => {
    sent.push({
      url: String(url),
      authorization: new Headers(init?.headers).get('Authorization'),
    })
    return Response.json({ tags: {} })
  }) as typeof fetch

afterEach(() => {
  setWire(null)
  vi.unstubAllGlobals()
})

describe('the wire a window names', () => {
  it('sends the calls of a plugin to the core the window names, with its credential', async () => {
    const sent: Sent[] = []
    setWire({ origin: 'http://127.0.0.1:41000', token: 'phone-token' })

    await createApi('org.example.tags', { fetch: createRecordingFetch(sent) }).call('GetTagMap', {})

    expect(sent).toEqual([
      {
        url: 'http://127.0.0.1:41000/org.example.tags/GetTagMap',
        authorization: 'Bearer phone-token',
      },
    ])
  })

  it('sends no credential over a wire that has none', async () => {
    const sent: Sent[] = []
    setWire({ origin: 'http://core.test' })

    await createApi('org.example.tags', { fetch: createRecordingFetch(sent) }).call('GetTagMap', {})

    expect(sent).toEqual([
      { url: 'http://core.test/org.example.tags/GetTagMap', authorization: null },
    ])
  })

  it('sends the calls through the fetch of a window that answers them itself', async () => {
    const sent: Sent[] = []
    setWire({ origin: 'http://core.test', token: 'phone-token', fetch: createRecordingFetch(sent) })

    const result = await createApi('org.example.tags').call('GetTagMap', {})

    expect(result).toEqual({ ok: true, value: { tags: {} } })
    expect(sent).toEqual([
      { url: 'http://core.test/org.example.tags/GetTagMap', authorization: 'Bearer phone-token' },
    ])
  })

  it('goes back to the origin of the page once the window drops its wire', async () => {
    vi.stubGlobal('window', { location: { origin: 'https://page.test' } })
    const sent: Sent[] = []
    setWire({ origin: 'http://core.test', token: 'phone-token' })
    setWire(null)

    await createApi('org.example.tags', { fetch: createRecordingFetch(sent) }).call('GetTagMap', {})

    expect(getOrigin()).toBe('https://page.test')
    expect(sent).toEqual([
      { url: 'https://page.test/org.example.tags/GetTagMap', authorization: null },
    ])
  })
})
