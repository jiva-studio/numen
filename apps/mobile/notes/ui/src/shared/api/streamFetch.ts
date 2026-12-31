/**
 * The `fetch` every request of the page to the core goes through. A web view opens at most `STREAMS_PER_PORT`
 * connections to one port, and a stream holds one for as long as it is open. A stream is sent to a port the core opens
 * for streams, a further one for each `STREAMS_PER_PORT` streams, and every other request to the port of the core.
 */
const STREAMS_PER_PORT = 6

const OPEN_PORT_PATH = '/phone/OpenStreamPort'

/** A port for streams, asked of the core at the first stream sent to it. */
interface StreamPort {
  readonly index: number
  streamCount: number
  opening: Promise<number> | undefined
}

function isStreamRequest(init: RequestInit): boolean {
  const headers = new Headers(init.headers)
  return (
    headers.get('Accept') === 'text/event-stream' ||
    (headers.get('Content-Type') ?? '').startsWith('application/connect+')
  )
}

/** The bytes of `body`, read as they are asked for. `onEnd` is called when they end, fail or are cancelled. */
function followBody(
  body: ReadableStream<Uint8Array<ArrayBuffer>>,
  onEnd: () => void,
): ReadableStream<Uint8Array<ArrayBuffer>> {
  const reader = body.getReader()
  return new ReadableStream(
    {
      async pull(controller) {
        try {
          const chunk = await reader.read()
          if (!chunk.done) {
            controller.enqueue(chunk.value)
            return
          }
          onEnd()
          controller.close()
        } catch (error) {
          onEnd()
          controller.error(error)
        }
      },
      cancel(reason) {
        onEnd()
        return reader.cancel(reason)
      },
    },
    { highWaterMark: 0 },
  )
}

function createPortOpener(origin: string, token: string): (index: number) => Promise<number> {
  return async (index) => {
    const response = await fetch(`${origin}${OPEN_PORT_PATH}`, {
      method: 'POST',
      headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' },
      body: JSON.stringify({ index }),
    })
    const answer = response.ok ? ((await response.json()) as { port?: unknown }) : {}
    if (typeof answer.port === 'number') return answer.port
    throw new Error(`the core opened no port for streams: HTTP ${response.status}`)
  }
}

function createStreamPorts(open: (index: number) => Promise<number>) {
  const ports: StreamPort[] = []

  // The core opens a port only after the ones before it.
  async function openAfter(previous: StreamPort | undefined, index: number): Promise<number> {
    if (previous) await getNumber(previous)
    return open(index)
  }

  function getNumber(port: StreamPort): Promise<number> {
    port.opening ??= openAfter(ports[port.index - 1], port.index).catch((error: unknown) => {
      port.opening = undefined
      throw error
    })
    return port.opening
  }

  return {
    getNumber,
    /** Takes a place for one stream; the caller gives it back by lowering `streamCount`. */
    takePlace: (): StreamPort => {
      let port = ports.find((one) => one.streamCount < STREAMS_PER_PORT)
      if (port === undefined) {
        port = { index: ports.length, streamCount: 0, opening: undefined }
        ports.push(port)
      }
      port.streamCount += 1
      return port
    },
  }
}

/** Creates the `fetch` of the requests to the core at `origin`, which opens a port for streams to `token` alone. */
export function createStreamFetch(origin: string, token: string): typeof fetch {
  const ports = createStreamPorts(createPortOpener(origin, token))

  async function sendStream(address: string, init: RequestInit): Promise<Response> {
    const port = ports.takePlace()
    let isOpen = true
    const release = (): void => {
      if (!isOpen) return
      isOpen = false
      port.streamCount -= 1
      init.signal?.removeEventListener('abort', release)
    }
    init.signal?.addEventListener('abort', release)
    try {
      const url = new URL(address)
      url.port = String(await ports.getNumber(port))
      const response = await fetch(url.href, init)
      if (response.ok && response.body) {
        return new Response(followBody(response.body, release), response)
      }
      release()
      return response
    } catch (error) {
      release()
      throw error
    }
  }

  return (input, init) =>
    init === undefined || input instanceof Request || !isStreamRequest(init)
      ? fetch(input, init)
      : sendStream(String(input), init)
}
