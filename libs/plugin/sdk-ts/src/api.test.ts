import { describe, expect, it, vi } from 'vitest'
import { createApi, NOT_STARTED } from './api'

const createFetch =
  (respond: (url: string, init: RequestInit) => Response): typeof fetch =>
  async (url, init) =>
    respond(String(url), init ?? {})

const stream = (text: string): Response =>
  new Response(
    new ReadableStream({ start: (c) => (c.enqueue(new TextEncoder().encode(text)), c.close()) }),
    {
      headers: { 'Content-Type': 'text/event-stream' },
    },
  )

describe('createApi', () => {
  it('posts JSON to the service and the method and returns the response', async () => {
    let captured: { url: string; body: string } | undefined
    const api = createApi('org.example.echo', {
      origin: 'http://host',
      fetch: createFetch((url, init) => {
        captured = { url, body: String(init.body) }
        return Response.json({ text: 'ab' })
      }),
    })

    const result = await api.call<{ text: string }, { text: string }>('Echo', { text: 'a' })

    expect(captured).toEqual({ url: 'http://host/org.example.echo/Echo', body: '{"text":"a"}' })
    expect(result).toEqual({ ok: true, value: { text: 'ab' } })
  })

  it('asks the host not to start the backend for a call that must not start it', async () => {
    const headers: (string | null)[] = []
    const api = createApi('org.example.echo', {
      origin: 'http://host',
      fetch: createFetch((_url, init) => {
        headers.push(new Headers(init.headers).get('Numen-Start-Plugin'))
        return Response.json({ code: NOT_STARTED, message: 'not running' }, { status: 503 })
      }),
    })

    const quiet = await api.call('Echo', {}, { startsPlugin: false })
    await api.call('Echo', {})

    expect(headers).toEqual(['never', null])
    expect(quiet).toEqual({ ok: false, error: { code: NOT_STARTED, message: 'not running' } })
  })

  it('returns the code and the message of a failing method', async () => {
    const api = createApi('s', {
      origin: 'http://host',
      fetch: createFetch(() =>
        Response.json({ code: 'not_found', message: 'no such text' }, { status: 404 }),
      ),
    })

    expect(await api.call('Echo', {})).toEqual({
      ok: false,
      error: { code: 'not_found', message: 'no such text' },
    })
  })

  describe('a method that answers unavailable', () => {
    const createScene = (answers: (() => Response)[]) => {
      let asked = 0
      const waited: number[] = []
      const fetch = (async () =>
        answers[Math.min(asked++, answers.length - 1)]!()) as typeof globalThis.fetch
      const wait = async (ms: number) => {
        waited.push(ms)
      }
      const api = createApi('s', { origin: 'http://host', fetch, wait })
      return { api, getAsked: () => asked, waited }
    }
    const busy = () => Response.json({ code: 'unavailable', message: 'busy' }, { status: 503 })

    it('retries after a second and returns the response', async () => {
      const scene = createScene([busy, () => Response.json({ text: 'ab' })])

      expect(await scene.api.call('Echo', {})).toEqual({ ok: true, value: { text: 'ab' } })
      expect(scene.getAsked()).toBe(2)
      expect(scene.waited).toEqual([1000])
    })

    it('returns the failure after three retries', async () => {
      const scene = createScene([busy])

      expect(await scene.api.call('Echo', {})).toEqual({
        ok: false,
        error: { code: 'unavailable', message: 'busy' },
      })
      expect(scene.getAsked()).toBe(4)
      expect(scene.waited).toEqual([1000, 1000, 1000])
    })

    it('waits a second in real time by default', async () => {
      vi.useFakeTimers()
      try {
        const answers = [busy, () => Response.json({ text: 'ab' })]
        let asked = 0
        const api = createApi('s', {
          origin: 'http://host',
          fetch: (async () => answers[asked++]!()) as typeof globalThis.fetch,
        })

        const result = api.call('Echo', {})
        await vi.advanceTimersByTimeAsync(999)
        expect(asked).toBe(1)
        await vi.advanceTimersByTimeAsync(1)

        expect(await result).toEqual({ ok: true, value: { text: 'ab' } })
      } finally {
        vi.useRealTimers()
      }
    })

    it('returns an unavailable failure without asking again when the request does not complete', async () => {
      let asked = 0
      const api = createApi('s', {
        origin: 'http://host',
        fetch: async () => {
          asked++
          throw new Error('offline')
        },
        wait: async () => undefined,
      })

      expect(await api.call('Echo', {})).toEqual({
        ok: false,
        error: { code: 'unavailable', message: 'offline' },
      })
      expect(asked).toBe(1)
    })

    it('does not retry after another failure', async () => {
      const scene = createScene([
        () => Response.json({ code: 'not_found', message: 'no such text' }, { status: 404 }),
      ])

      expect(await scene.api.call('Echo', {})).toEqual({
        ok: false,
        error: { code: 'not_found', message: 'no such text' },
      })
      expect(scene.getAsked()).toBe(1)
      expect(scene.waited).toEqual([])
    })

    it('does not retry once the caller aborted', async () => {
      const abort = new AbortController()
      let asked = 0
      const api = createApi('s', {
        origin: 'http://host',
        fetch: async () => {
          asked++
          abort.abort()
          return busy()
        },
        wait: async () => undefined,
      })

      expect(await api.call('Echo', {}, { signal: abort.signal })).toEqual({
        ok: false,
        error: { code: 'unavailable', message: 'busy' },
      })
      expect(asked).toBe(1)
    })

    it('does not retry when the caller aborted during the wait', async () => {
      const abort = new AbortController()
      let asked = 0
      const api = createApi('s', {
        origin: 'http://host',
        fetch: (async () => {
          asked++
          return busy()
        }) as typeof globalThis.fetch,
        wait: async () => abort.abort(),
      })

      expect(await api.call('Echo', {}, { signal: abort.signal })).toEqual({
        ok: false,
        error: { code: 'unavailable', message: 'busy' },
      })
      expect(asked).toBe(1)
    })
  })

  it('yields each response of a stream and ends on the end event', async () => {
    const api = createApi('s', {
      origin: 'http://host',
      fetch: createFetch(() =>
        stream('data: {"n":1}\n\ndata: {"n":2}\n\nevent: end\ndata: {}\n\n'),
      ),
    })

    const captured: unknown[] = []
    const iterator = api.stream('Count', {})
    let step = await iterator.next()
    while (!step.done) {
      captured.push(step.value)
      step = await iterator.next()
    }

    expect(captured).toEqual([{ n: 1 }, { n: 2 }])
    expect(step.value).toBeNull()
  })

  it('returns the failure that ends a stream', async () => {
    const api = createApi('s', {
      origin: 'http://host',
      fetch: createFetch(() =>
        stream(
          'data: {"n":1}\n\nevent: error\ndata: {"code":"unavailable","message":"stopped"}\n\n',
        ),
      ),
    })

    const iterator = api.stream('Count', {})
    await iterator.next()
    const last = await iterator.next()

    expect(last).toEqual({ done: true, value: { code: 'unavailable', message: 'stopped' } })
  })
})
