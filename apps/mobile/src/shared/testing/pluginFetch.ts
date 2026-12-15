/**
 * A stand-in for `fetch` that answers the calls of a plugin service the way the core forwards them: JSON in and out,
 * a failure as `{ code, message }` with an error status, and a stream as Server-Sent Events that stay open until the
 * test ends them or the caller aborts.
 */

/** One request the page sent. */
export interface PluginRequest {
  readonly url: string
  readonly method: string
  readonly headers: Headers
  readonly body: unknown
}

/** A stream the page opened. */
export interface OpenStream {
  readonly request: PluginRequest
  readonly signal: AbortSignal | null
  send(data: unknown): void
  fail(code: string, message: string): void
  end(): void
}

type Answer = unknown | ((body: unknown) => unknown)

/** An answer that fails with the code and the message, as the plugin or the core writes it. */
export class PluginRefusal {
  constructor(
    readonly code: string,
    readonly message: string,
    readonly status = 400,
  ) {}
}

const encoder = new TextEncoder()

const getMethod = (url: string): string => url.split('/').pop() ?? ''

/**
 * Answers each plugin method from `answers`, by its name. A method that is not listed answers `not_found`. A request
 * that accepts `text/event-stream` opens a stream, kept in `streams`, unless its answer is a PluginRefusal.
 */
export function createPluginFetch(answers: Readonly<Record<string, Answer>> = {}) {
  const requests: PluginRequest[] = []
  const streams: OpenStream[] = []

  const fetchPlugin = async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const url = input instanceof Request ? input.url : String(input)
    const headers = new Headers(init?.headers)
    const text = typeof init?.body === 'string' ? init.body : ''
    const request: PluginRequest = {
      url,
      method: getMethod(url),
      headers,
      body: text === '' ? undefined : (JSON.parse(text) as unknown),
    }
    requests.push(request)
    const signal = init?.signal ?? null
    if (signal?.aborted) throw new DOMException('The operation was aborted.', 'AbortError')

    const answer = answers[request.method]
    const value: unknown = typeof answer === 'function' ? (answer as (body: unknown) => unknown)(request.body) : answer
    if (value instanceof PluginRefusal) {
      return new Response(JSON.stringify({ code: value.code, message: value.message }), {
        status: value.status,
        headers: { 'content-type': 'application/json' },
      })
    }
    if (headers.get('Accept') === 'text/event-stream') {
      let controller!: ReadableStreamDefaultController<Uint8Array>
      let isClosed = false
      const close = (): void => {
        if (isClosed) return
        isClosed = true
        controller.close()
      }
      const body = new ReadableStream<Uint8Array>({
        start: (opened) => {
          controller = opened
        },
        cancel: () => {
          isClosed = true
        },
      })
      const write = (chunk: string): void => {
        if (!isClosed) controller.enqueue(encoder.encode(chunk))
      }
      signal?.addEventListener('abort', () => {
        if (isClosed) return
        isClosed = true
        controller.error(new DOMException('The operation was aborted.', 'AbortError'))
      })
      streams.push({
        request,
        signal,
        send: (data) => write(`data: ${JSON.stringify(data)}\n\n`),
        fail: (code, message) => {
          write(`event: error\ndata: ${JSON.stringify({ code, message })}\n\n`)
          close()
        },
        end: () => {
          write('event: end\ndata: {}\n\n')
          close()
        },
      })
      return new Response(body, { headers: { 'content-type': 'text/event-stream' } })
    }
    if (answer === undefined) {
      return new Response(JSON.stringify({ code: 'not_found', message: `no method ${request.method}` }), {
        status: 404,
        headers: { 'content-type': 'application/json' },
      })
    }
    return new Response(JSON.stringify(value ?? {}), { headers: { 'content-type': 'application/json' } })
  }

  return {
    fetch: fetchPlugin as typeof fetch,
    requests,
    streams,
    /** The requests of one method, in the order they were sent. */
    getRequests: (method: string): readonly PluginRequest[] =>
      requests.filter((request) => request.method === method),
  }
}

/** Waits until the page opened `count` streams and returns the last of them. */
export async function waitForStream(
  plugin: ReturnType<typeof createPluginFetch>,
  count = 1,
): Promise<OpenStream> {
  for (let attempt = 0; attempt < 50 && plugin.streams.length < count; attempt++) {
    await new Promise((resolve) => setTimeout(resolve, 0))
  }
  const stream = plugin.streams[count - 1]
  if (stream === undefined) throw new Error(`the page opened ${plugin.streams.length} streams, want ${count}`)
  return stream
}
