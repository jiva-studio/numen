import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApi } from './api'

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
    afterEach(() => vi.useRealTimers())

    const createAnswers = (answers: (() => Response)[]) => {
      let asked = 0
      const fetch = (async () => answers[Math.min(asked++, answers.length - 1)]!()) as typeof globalThis.fetch
      return { fetch, getAsked: () => asked }
    }
    const busy = () => Response.json({ code: 'unavailable', message: 'busy' }, { status: 503 })

    it('retries after a second and returns the response', async () => {
      vi.useFakeTimers()
      const answers = createAnswers([busy, () => Response.json({ text: 'ab' })])
      const api = createApi('s', { origin: 'http://host', fetch: answers.fetch })

      const result = api.call('Echo', {})
      await vi.advanceTimersByTimeAsync(1000)

      expect(await result).toEqual({ ok: true, value: { text: 'ab' } })
      expect(answers.getAsked()).toBe(2)
    })

    it('returns the failure after three retries', async () => {
      vi.useFakeTimers()
      const answers = createAnswers([busy])
      const api = createApi('s', { origin: 'http://host', fetch: answers.fetch })

      const result = api.call('Echo', {})
      await vi.advanceTimersByTimeAsync(3000)

      expect(await result).toEqual({ ok: false, error: { code: 'unavailable', message: 'busy' } })
      expect(answers.getAsked()).toBe(4)
    })

    it('returns an unavailable failure when the request does not complete', async () => {
      vi.useFakeTimers()
      const api = createApi('s', {
        origin: 'http://host',
        fetch: async () => {
          throw new Error('offline')
        },
      })

      const result = api.call('Echo', {})
      await vi.advanceTimersByTimeAsync(3000)

      expect(await result).toEqual({
        ok: false,
        error: { code: 'unavailable', message: 'offline' },
      })
    })

    it('does not retry after another failure', async () => {
      const answers = createAnswers([
        () => Response.json({ code: 'not_found', message: 'no such text' }, { status: 404 }),
      ])
      const api = createApi('s', { origin: 'http://host', fetch: answers.fetch })

      expect(await api.call('Echo', {})).toEqual({
        ok: false,
        error: { code: 'not_found', message: 'no such text' },
      })
      expect(answers.getAsked()).toBe(1)
    })

    it('does not retry once the caller aborted', async () => {
      const abort = new AbortController()
      let asked = 0
      const api = createApi('s', {
        origin: 'http://host',
        fetch: async () => {
          asked++
          abort.abort()
          throw new Error('aborted')
        },
      })

      expect(await api.call('Echo', {}, { signal: abort.signal })).toEqual({
        ok: false,
        error: { code: 'unavailable', message: 'aborted' },
      })
      expect(asked).toBe(1)
    })

    it('does not retry when the caller aborted during the wait', async () => {
      vi.useFakeTimers()
      const abort = new AbortController()
      const answers = createAnswers([busy])
      const api = createApi('s', { origin: 'http://host', fetch: answers.fetch })

      const result = api.call('Echo', {}, { signal: abort.signal })
      await vi.advanceTimersByTimeAsync(500)
      abort.abort()
      await vi.advanceTimersByTimeAsync(500)

      expect(await result).toEqual({ ok: false, error: { code: 'unavailable', message: 'busy' } })
      expect(answers.getAsked()).toBe(1)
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
