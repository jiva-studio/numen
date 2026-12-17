/**
 * A stand-in for the stream of the changes of the vault: the test sends each change and ends the stream, and sees
 * every time the page opened it and the signal it opened it with.
 */
import type { VaultChangeEvent } from '@numen/plugin-host'

interface OpenedStream {
  readonly signal: AbortSignal
  send(event: VaultChangeEvent): void
  end(): void
  fail(error: Error): void
}

export function createVaultStream() {
  const opened: OpenedStream[] = []

  async function* watch(signal: AbortSignal): AsyncGenerator<VaultChangeEvent> {
    const waiting: VaultChangeEvent[] = []
    const state: { isEnded: boolean; failure?: Error } = { isEnded: false }
    let wake: () => void = () => undefined
    opened.push({
      signal,
      send: (event) => {
        waiting.push(event)
        wake()
      },
      fail: (error) => {
        state.failure = error
        wake()
      },
      end: () => {
        state.isEnded = true
        wake()
      },
    })
    signal.addEventListener('abort', () => wake())
    for (;;) {
      const next = waiting.shift()
      if (next !== undefined) {
        yield next
        continue
      }
      if (signal.aborted) throw new DOMException('The operation was aborted.', 'AbortError')
      if (state.failure !== undefined) throw state.failure
      if (state.isEnded) return
      await new Promise<void>((resolve) => {
        wake = resolve
      })
    }
  }

  const getLast = (): OpenedStream => {
    const last = opened.at(-1)
    if (last === undefined) throw new Error('the page opened no stream of the changes of the vault')
    return last
  }

  return {
    watch,
    opened,
    /** Sends a change on the stream opened last. */
    send: (event: VaultChangeEvent) => getLast().send(event),
    /** Ends the stream opened last, as the core does when it stops following the vault. */
    end: () => getLast().end(),
    /** Fails the stream opened last, as a lost connection to the core does. */
    fail: (error: Error) => getLast().fail(error),
  }
}
