/** The text of a recording opened on the phone, over the calls of the core held in memory. */
import { afterEach, describe, expect, it } from 'vitest'
import { effectScope, ref } from 'vue'
import { flushPromises } from '@vue/test-utils'
import { browserTimer, type Timer } from '@numen/mobile-ui'
import { asFailure, asValue } from '@numen/result'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import type { FileTextApi } from '../api/fileText'
import { useFileText } from './useFileText'

const scopes: ReturnType<typeof effectScope>[] = []

const NO_CONNECTION = 'no connection can transcribe speech'

function createDeferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>((answer) => {
    resolve = answer
  })
  return { promise, resolve }
}

async function openRecording(
  api: Partial<FileTextApi>,
  timer: Timer = browserTimer,
  path = ref('Talks/Kirtan.m4a'),
  vaultId = ref('notebook'),
) {
  const failures: ActionFailure[] = []
  const scope = effectScope()
  scopes.push(scope)
  const calls: FileTextApi = {
    readTranscript: async () => asValue(null),
    async *watchTranscription() {
      yield asValue(false)
    },
    transcribe: async () => asValue(null),
    ...api,
  }
  const page = scope.run(() =>
    useFileText(calls, timer, { vaultId, path }, (failure) => failures.push(failure)),
  )
  if (page === undefined) throw new Error('the scope ran nothing')
  await flushPromises()
  return { page, path, failures }
}

afterEach(() => {
  for (const scope of scopes.splice(0)) scope.stop()
})

describe('useFileText', () => {
  it('follows an active transcription before it writes the first segment', async () => {
    const { page } = await openRecording({
      async *watchTranscription() {
        yield asValue(true)
      },
    })

    expect(page.state.value).toStrictEqual({ kind: 'pending' })
  })

  it('stops the subscription when another vault opens the same path', async () => {
    const vaultId = ref('notebook')
    const streams: Array<{ vault: string; signal: AbortSignal }> = []
    const { page } = await openRecording(
      {
        async *watchTranscription(vault, _path, signal) {
          streams.push({ vault, signal })
          yield asValue(true)
          await new Promise((resolve) => signal.addEventListener('abort', resolve))
        },
      },
      browserTimer,
      ref('Talks/Kirtan.m4a'),
      vaultId,
    )
    expect(page.state.value).toStrictEqual({ kind: 'pending' })
    vaultId.value = 'family'
    await flushPromises()

    expect(streams.map((stream) => stream.vault)).toStrictEqual(['notebook', 'family'])
    expect(streams[0]?.signal.aborted).toBe(true)
    expect(streams[1]?.signal.aborted).toBe(false)
  })

  it('shows the saved text during a lost connection and reads it again on recovery', async () => {
    const recovery = createDeferred<void>()
    let isWhole = false
    const { page } = await openRecording({
      readTranscript: async () =>
        asValue({ text: isWhole ? 'All of it.' : 'The first part.', isWhole }),
      async *watchTranscription() {
        yield asValue(true)
        yield asFailure('Connection lost')
        await recovery.promise
        yield asValue(false)
      },
    })
    expect(page.state.value).toStrictEqual({
      kind: 'error',
      message: 'Connection lost',
      text: 'The first part.',
    })
    isWhole = true
    recovery.resolve()
    await flushPromises()
    expect(page.state.value).toStrictEqual({ kind: 'text', text: 'All of it.' })
  })

  it('reads the next part after a temporary error during a run', async () => {
    const waiting: (() => void)[] = []
    const timer: Timer = { start: (run) => waiting.push(run), stop: () => undefined }
    const end = createDeferred<void>()
    const reads = [
      asValue({ text: 'First.', isWhole: false }),
      asFailure('Connection lost'),
      asValue({ text: 'First. Second.', isWhole: false }),
      asValue({ text: 'First. Second. Third.', isWhole: true }),
    ]
    const { page } = await openRecording(
      {
        readTranscript: async () => reads.shift() ?? asValue(null),
        async *watchTranscription() {
          yield asValue(true)
          await end.promise
          yield asValue(false)
        },
      },
      timer,
    )

    waiting.shift()?.()
    await flushPromises()
    expect(page.state.value).toStrictEqual({
      kind: 'error',
      message: 'Connection lost',
      text: 'First.',
      isFollowing: true,
    })
    page.transcribe()
    await flushPromises()
    expect(waiting).toHaveLength(1)
    waiting.shift()?.()
    await flushPromises()
    expect(page.state.value).toStrictEqual({ kind: 'text', text: 'First. Second.' })
    end.resolve()
    await flushPromises()
    expect(page.state.value).toStrictEqual({ kind: 'text', text: 'First. Second. Third.' })
  })

  it('stops reading a partial transcript after the run ends and lets the person retry', async () => {
    const waiting: (() => void)[] = []
    const timer: Timer = {
      start: (run) => waiting.push(run),
      stop: () => {
        waiting.length = 0
      },
    }
    const { promise, resolve } = createDeferred<void>()
    let isWhole = false
    const { page } = await openRecording(
      {
        readTranscript: async () => asValue({ text: 'The first part.', isWhole }),
        async *watchTranscription() {
          yield asValue(true)
          await promise
          yield asValue(false)
        },
        transcribe: async () => {
          isWhole = true
          return asValue(null)
        },
      },
      timer,
    )
    expect(page.state.value).toStrictEqual({ kind: 'text', text: 'The first part.' })
    expect(waiting).toHaveLength(1)
    resolve()
    await flushPromises()
    expect(page.state.value).toStrictEqual({ kind: 'stopped', text: 'The first part.' })
    expect(waiting).toStrictEqual([])

    page.transcribe()
    await flushPromises()
    expect(page.state.value).toStrictEqual({ kind: 'text', text: 'The first part.' })
    expect(waiting).toStrictEqual([])
  })

  it('keeps the partial text if a retry fails to start', async () => {
    const { page, failures } = await openRecording({
      readTranscript: async () => asValue({ text: 'The first part.', isWhole: false }),
      async *watchTranscription() {
        yield asValue(false)
      },
      transcribe: async () => asFailure(NO_CONNECTION),
    })

    page.transcribe()
    await flushPromises()

    expect(page.state.value).toStrictEqual({ kind: 'stopped', text: 'The first part.' })
    expect(failures).toHaveLength(1)
  })

  it('reads the final text when the run finishes between the text and task reads', async () => {
    let isWhole = false
    const { page } = await openRecording({
      readTranscript: async () =>
        asValue({ text: isWhole ? 'All of it.' : 'The first part.', isWhole }),
      async *watchTranscription() {
        isWhole = true
        yield asValue(false)
      },
    })
    expect(page.state.value).toStrictEqual({ kind: 'text', text: 'All of it.' })
  })

  it('stops waiting when a requested transcription ends before it writes anything', async () => {
    const { page } = await openRecording({
      async *watchTranscription() {
        yield asValue(false)
      },
    })
    page.transcribe()
    await flushPromises()
    expect(page.state.value).toStrictEqual({ kind: 'stopped', text: '' })
  })

  it('leaves the next recording alone if the task read ends after navigation', async () => {
    const path = ref('Talks/Kirtan.m4a')
    const { page } = await openRecording(
      {
        readTranscript: async (name) =>
          asValue(name === 'Talks/Kirtan.m4a' ? { text: 'The first part.', isWhole: false } : null),
        async *watchTranscription() {
          await Promise.resolve()
          path.value = 'Talks/Next.m4a'
          yield asValue(false)
        },
      },
      browserTimer,
      path,
    )
    expect(page.state.value).toStrictEqual({ kind: 'ready' })
  })

  it('preserves the partial text if the connection to the task stream breaks', async () => {
    const { page } = await openRecording({
      readTranscript: async () => asValue({ text: 'The first part.', isWhole: false }),
      async *watchTranscription() {
        yield asFailure('Connection lost')
      },
    })
    expect(page.state.value).toStrictEqual({
      kind: 'error',
      message: 'Connection lost',
      text: 'The first part.',
    })
  })

  it('discards an old text read that answers after the final task update', async () => {
    const end = createDeferred<void>()
    const earlier = createDeferred<ReturnType<typeof asValue<{ text: string; isWhole: boolean }>>>()
    let tick: () => void = () => undefined
    let reads = 0
    const timer: Timer = {
      start: (run) => {
        tick = run
        return 1
      },
      stop: () => undefined,
    }
    const { page } = await openRecording(
      {
        readTranscript: async () => {
          reads += 1
          if (reads === 2) return earlier.promise
          return asValue({ text: reads === 1 ? 'First.' : 'First. Second.', isWhole: false })
        },
        async *watchTranscription() {
          yield asValue(true)
          await end.promise
          yield asValue(false)
        },
      },
      timer,
    )
    tick()
    end.resolve()
    await flushPromises()
    earlier.resolve(asValue({ text: 'First.', isWhole: false }))
    await flushPromises()
    expect(page.state.value).toStrictEqual({ kind: 'stopped', text: 'First. Second.' })
    tick()
    expect(reads).toBe(3)
  })

  it('reports a transcription that failed and offers it again', async () => {
    const { page, failures } = await openRecording({
      transcribe: async () => asFailure(NO_CONNECTION),
    })

    page.transcribe()
    await flushPromises()

    expect(failures).toStrictEqual([
      { title: 'Transcription failed', reason: 'No connection can transcribe speech' },
    ])
    expect(page.state.value).toStrictEqual({ kind: 'ready' })
  })

  it('reports nothing when the person left the recording before the answer', async () => {
    const { page, path, failures } = await openRecording({
      transcribe: async () => {
        await Promise.resolve()
        return asFailure(NO_CONNECTION)
      },
    })

    page.transcribe()
    path.value = ''
    await flushPromises()

    expect(failures).toStrictEqual([])
  })

  it('follows a transcript that is still written until it is whole', async () => {
    const written = [
      { text: '', isWhole: false },
      { text: 'The first part.', isWhole: false },
      { text: 'The first part. The second part.', isWhole: true },
    ]
    const waiting: (() => void)[] = []
    const timer: Timer = { start: (run) => waiting.push(run), stop: () => undefined }
    const { page } = await openRecording(
      {
        readTranscript: async () => asValue(written.shift() ?? null),
        async *watchTranscription() {
          yield asValue(true)
        },
      },
      timer,
    )
    const shown = [page.state.value]

    for (let run = waiting.shift(); run; run = waiting.shift()) {
      run()
      await flushPromises()
      shown.push(page.state.value)
    }

    expect(shown).toStrictEqual([
      { kind: 'pending' },
      { kind: 'text', text: 'The first part.' },
      { kind: 'text', text: 'The first part. The second part.' },
    ])
  })

  it('keeps the reason on the page when the text could not be read', async () => {
    const { page, failures } = await openRecording({
      readTranscript: async () => asFailure('request timed out'),
    })

    expect(page.state.value).toStrictEqual({
      kind: 'error',
      message: 'request timed out',
      text: '',
      isFollowing: false,
    })
    expect(failures).toStrictEqual([])
  })
})
