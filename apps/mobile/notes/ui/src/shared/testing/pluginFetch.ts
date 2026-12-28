/**
 * A stand-in for `fetch` that answers the calls of a plugin service the way the core forwards them: JSON in and out,
 * a failure as `{ code, message, params }` with an error status, and a stream as Server-Sent Events that stay open until the
 * test ends them or the caller aborts.
 */

/** One request the page sent. */
export interface PluginRequest {
  readonly url: string
  readonly verb: string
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
  /** Writes text as the core flushes it, which may hold a part of an event or several events. */
  write(text: string): void
  writeBytes(bytes: Uint8Array): void
  /** Closes the stream without an end event, as a core that stopped does. */
  close(): void
  /** Whether the page cancelled the stream. */
  isCancelled(): boolean
}

type Answer = unknown | ((body: unknown) => unknown)

/** An answer that fails with the code and the message, as the plugin or the core writes it. */
export class PluginRefusal {
  constructor(
    readonly code: string,
    readonly message: string,
    readonly status = 400,
    readonly params?: Readonly<Record<string, string>>,
  ) {}
}

const encoder = new TextEncoder()

const getMethod = (url: string): string => url.split('/').pop() ?? ''

const createJsonResponse = (value: unknown, status = 200): Response =>
  new Response(JSON.stringify(value), { status, headers: { 'content-type': 'application/json' } })

const createAbortError = (): DOMException =>
  new DOMException('The operation was aborted.', 'AbortError')

function readRequest(input: RequestInfo | URL, init?: RequestInit): PluginRequest {
  const url = input instanceof Request ? input.url : String(input)
  const text = typeof init?.body === 'string' ? init.body : ''
  return {
    url,
    verb: init?.method ?? 'GET',
    method: getMethod(url),
    headers: new Headers(init?.headers),
    body: text === '' ? undefined : (JSON.parse(text) as unknown),
  }
}

function openStream(
  request: PluginRequest,
  signal: AbortSignal | null,
): { stream: OpenStream; response: Response } {
  let controller!: ReadableStreamDefaultController<Uint8Array>
  let isClosed = false
  let isCancelled = false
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
      isCancelled = true
    },
  })
  const writeBytes = (bytes: Uint8Array): void => {
    if (!isClosed) controller.enqueue(bytes)
  }
  const write = (chunk: string): void => writeBytes(encoder.encode(chunk))
  signal?.addEventListener('abort', () => {
    if (isClosed) return
    isClosed = true
    controller.error(createAbortError())
  })
  const stream: OpenStream = {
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
    write,
    writeBytes,
    close,
    isCancelled: () => isCancelled,
  }
  return {
    stream,
    response: new Response(body, { headers: { 'content-type': 'text/event-stream' } }),
  }
}

/**
 * Answers each plugin method from `answers`, by its name. A method that is not listed answers `not_found`. A request
 * that accepts `text/event-stream` opens a stream, kept in `streams`, unless its answer is a PluginRefusal. A call of
 * a method in `unansweredMethods` gets no answer.
 */
export function createPluginFetch(
  answers: Readonly<Record<string, Answer>> = {},
  unansweredMethods: readonly string[] = [],
) {
  const requests: PluginRequest[] = []
  const streams: OpenStream[] = []

  const getResponse = (request: PluginRequest, signal: AbortSignal | null): Response => {
    const answer = answers[request.method]
    const value: unknown =
      typeof answer === 'function' ? (answer as (body: unknown) => unknown)(request.body) : answer
    if (value instanceof PluginRefusal) {
      return createJsonResponse(
        { code: value.code, message: value.message, params: value.params },
        value.status,
      )
    }
    if (request.headers.get('Accept') === 'text/event-stream') {
      const { stream, response } = openStream(request, signal)
      streams.push(stream)
      return response
    }
    if (answer === undefined) {
      return createJsonResponse({ code: 'not_found', message: `no method ${request.method}` }, 404)
    }
    return createJsonResponse(value ?? {})
  }

  const fetchPlugin: typeof fetch = (input, init) => {
    const request = readRequest(input, init)
    requests.push(request)
    const signal = init?.signal ?? null
    if (signal?.aborted === true) return Promise.reject(createAbortError())
    if (unansweredMethods.includes(request.method)) return new Promise(() => undefined)
    return Promise.resolve(getResponse(request, signal))
  }

  return {
    fetch: fetchPlugin,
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
  const stream = plugin.streams.at(count - 1)
  if (stream === undefined)
    throw new Error(`the page opened ${plugin.streams.length} streams, want ${count}`)
  return stream
}
