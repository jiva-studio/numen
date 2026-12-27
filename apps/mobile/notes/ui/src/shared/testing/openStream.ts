/** A stream of the core that sends nothing and stays open until `signal` aborts. */
export const answerOpenStream = (signal: AbortSignal): Response =>
  new Response(
    new ReadableStream<Uint8Array>({
      start: (controller) => {
        signal.addEventListener('abort', () =>
          controller.error(new DOMException('The operation was aborted.', 'AbortError')),
        )
      },
    }),
    { headers: { 'content-type': 'application/connect+json' } },
  )
