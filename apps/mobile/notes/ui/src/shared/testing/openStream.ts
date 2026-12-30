const encoder = new TextEncoder()

/** A message of a stream of the core as the wire carries it: its flags, its size and its JSON. */
export function createEnvelope(message: object, isEnd = false): Uint8Array<ArrayBuffer> {
  const body = encoder.encode(JSON.stringify(message))
  const envelope = new Uint8Array(5 + body.length)
  envelope[0] = isEnd ? 2 : 0
  new DataView(envelope.buffer).setUint32(1, body.length)
  envelope.set(body, 5)
  return envelope
}

/** A stream of the core that sends what `onOpen` gives to its `send` and stays open until `signal` aborts. */
export const answerOpenStream = (
  signal: AbortSignal,
  onOpen: (send: (message: object) => void) => void = () => undefined,
): Response =>
  new Response(
    new ReadableStream<Uint8Array<ArrayBuffer>>({
      start: (controller) => {
        onOpen((message) => controller.enqueue(createEnvelope(message)))
        signal.addEventListener('abort', () =>
          controller.error(new DOMException('The operation was aborted.', 'AbortError')),
        )
      },
    }),
    { headers: { 'content-type': 'application/connect+json' } },
  )
