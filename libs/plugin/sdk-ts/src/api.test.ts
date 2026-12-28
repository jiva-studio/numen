import { describe, expect, it, vi } from 'vitest'
import { createApi, createErrorText, NOT_SERVED, NOT_STARTED, UNAVAILABLE } from './api'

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

describe('createErrorText', () => {
  const english = { 'error.nameTaken': 'the name is taken' }
  const getErrorText = createErrorText(
    (key: keyof typeof english, params) => `${english[key]}: ${params?.['name']}`,
    english,
  )

  it('returns the text of a message that is a key', () => {
    const error = { code: 'already_exists', message: 'error.nameTaken', params: { name: 'Sea' } }

    expect(getErrorText(error)).toBe('the name is taken: Sea')
  })

  it.each([
    ['not_found', 'not found'],
    ['failed_precondition', 'not possible right now'],
    [UNAVAILABLE, 'Numen is busy; try again'],
    [NOT_SERVED, 'service unavailable'],
    ['internal', 'internal error'],
  ])('returns the text of the code %s for a message that is not a key', (code, text) => {
    expect(getErrorText({ code, message: 'open /vault/Sea.md: permission denied' })).toBe(text)
  })

  it('returns an internal error for a message that is not a key and has no code', () => {
    expect(getErrorText({ message: 'database is locked' })).toBe('internal error')
  })

  it('returns an empty text for an empty message', () => {
    expect(getErrorText({ code: 'internal', message: '' })).toBe('')
  })
})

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

  it('returns NOT_SERVED for a 404 without a JSON error', async () => {
    const api = createApi('s', {
      origin: 'http://host',
      fetch: createFetch(() => new Response('404 page not found', { status: 404 })),
    })

    expect(await api.call('Read', {})).toMatchObject({ ok: false, error: { code: NOT_SERVED } })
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

  it('returns the params of a failing method', async () => {
    const failure = { code: 'not_found', message: 'error.noNote', params: { path: 'a.md' } }
    const api = createApi('s', {
      origin: 'http://host',
      fetch: createFetch(() => Response.json(failure, { status: 404 })),
    })

    expect(await api.call('Echo', {})).toEqual({ ok: false, error: failure })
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

  it('returns the params of the failure that ends a stream', async () => {
    const failure = { code: 'not_found', message: 'error.noNote', params: { path: 'a.md' } }
    const api = createApi('s', {
      origin: 'http://host',
      fetch: createFetch(() => stream(`event: error\ndata: ${JSON.stringify(failure)}\n\n`)),
    })

    expect(await api.stream('Count', {}).next()).toEqual({ done: true, value: failure })
  })

  it('returns unavailable without retrying when call aborts while reading the body', async () => {
    const abort = new AbortController()
    let asked = 0
    const api = createApi('s', {
      origin: 'http://host',
      fetch: (async () => {
        asked++
        return {
          ok: true,
          status: 200,
          json: async () => {
            abort.abort()
            throw new DOMException('The operation was aborted.', 'AbortError')
          },
        } as unknown as Response
      }) as typeof globalThis.fetch,
      wait: async () => undefined,
    })

    const result = await api.call('Echo', {}, { signal: abort.signal })

    expect(result).toEqual({
      ok: false,
      error: { code: UNAVAILABLE, message: 'The operation was aborted.' },
    })
    expect(asked).toBe(1)
  })

  it('returns unavailable without retrying when call receives malformed JSON', async () => {
    let asked = 0
    const api = createApi('s', {
      origin: 'http://host',
      fetch: (async () => {
        asked++
        return new Response('{bad json', {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        })
      }) as typeof globalThis.fetch,
      wait: async () => undefined,
    })

    const result = await api.call('Echo', {})

    expect(result.ok).toBe(false)
    if (!result.ok) {
      expect(result.error.code).toBe(UNAVAILABLE)
      expect(result.error.message.length).toBeGreaterThan(0)
    }
    expect(asked).toBe(1)
  })

  it('ends a stream cleanly when aborted while reading', async () => {
    const abort = new AbortController()
    let reads = 0
    const body = new ReadableStream<Uint8Array>({
      pull(controller) {
        if (reads++ === 0) {
          controller.enqueue(new TextEncoder().encode('data: {"n":1}\n\n'))
          return
        }
        abort.abort()
        controller.error(new DOMException('The operation was aborted.', 'AbortError'))
      },
    })
    const api = createApi('s', {
      origin: 'http://host',
      fetch: createFetch(
        () => new Response(body, { headers: { 'Content-Type': 'text/event-stream' } }),
      ),
    })

    const iterator = api.stream('Count', {}, { signal: abort.signal })
    expect(await iterator.next()).toEqual({ done: false, value: { n: 1 } })
    expect(await iterator.next()).toEqual({ done: true, value: null })
  })

  it('ends a stream cleanly when aborted before receiving a response', async () => {
    const abort = new AbortController()
    const api = createApi('s', {
      origin: 'http://host',
      fetch: async () => {
        abort.abort()
        throw new DOMException('The operation was aborted.', 'AbortError')
      },
    })

    const iterator = api.stream('Count', {}, { signal: abort.signal })
    expect(await iterator.next()).toEqual({ done: true, value: null })
  })

  it('returns unavailable when a stream breaks with a network error', async () => {
    let reads = 0
    const body = new ReadableStream<Uint8Array>({
      pull(controller) {
        if (reads++ === 0) {
          controller.enqueue(new TextEncoder().encode('data: {"n":1}\n\n'))
          return
        }
        controller.error(new Error('connection reset'))
      },
    })
    const api = createApi('s', {
      origin: 'http://host',
      fetch: createFetch(
        () => new Response(body, { headers: { 'Content-Type': 'text/event-stream' } }),
      ),
    })

    const iterator = api.stream('Count', {})
    expect(await iterator.next()).toEqual({ done: false, value: { n: 1 } })
    expect(await iterator.next()).toEqual({
      done: true,
      value: { code: UNAVAILABLE, message: 'connection reset' },
    })
  })

  it('returns unavailable when a stream data event contains malformed JSON', async () => {
    const api = createApi('s', {
      origin: 'http://host',
      fetch: createFetch(() => stream('data: {"n":1}\n\ndata: {bad json\n\n')),
    })

    const iterator = api.stream('Count', {})
    expect(await iterator.next()).toEqual({ done: false, value: { n: 1 } })
    const last = await iterator.next()
    expect(last.done).toBe(true)
    if (last.done) {
      expect(last.value?.code).toBe(UNAVAILABLE)
      expect(last.value?.message.length).toBeGreaterThan(0)
    }
  })

  it('returns unavailable when a stream error event contains malformed JSON', async () => {
    const api = createApi('s', {
      origin: 'http://host',
      fetch: createFetch(() => stream('event: error\ndata: {bad json\n\n')),
    })

    const iterator = api.stream('Count', {})
    const last = await iterator.next()
    expect(last.done).toBe(true)
    if (last.done) {
      expect(last.value?.code).toBe(UNAVAILABLE)
      expect(last.value?.message.length).toBeGreaterThan(0)
    }
  })

  it('returns unavailable when a stream error event omits code or message', async () => {
    const api = createApi('s', {
      origin: 'http://host',
      fetch: createFetch(() => stream('event: error\ndata: {}\n\n')),
    })

    const iterator = api.stream('Count', {})
    const last = await iterator.next()
    expect(last).toEqual({
      done: true,
      value: { code: UNAVAILABLE, message: 'Invalid error event' },
    })
  })
})
