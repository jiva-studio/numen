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

async function openRecording(api: Partial<FileTextApi>, timer: Timer = browserTimer) {
  const failures: ActionFailure[] = []
  const scope = effectScope()
  scopes.push(scope)
  const calls: FileTextApi = {
    readTranscript: async () => asValue(null),
    transcribe: async () => asValue(null),
    ...api,
  }
  const path = ref('Talks/Kirtan.m4a')
  const page = scope.run(() =>
    useFileText(calls, timer, path, (failure) => failures.push(failure)),
  )
  if (page === undefined) throw new Error('the scope ran nothing')
  await flushPromises()
  return { page, path, failures }
}

afterEach(() => {
  for (const scope of scopes.splice(0)) scope.stop()
})

describe('useFileText', () => {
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
      { readTranscript: async () => asValue(written.shift() ?? null) },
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

    expect(page.state.value).toStrictEqual({ kind: 'error', message: 'request timed out' })
    expect(failures).toStrictEqual([])
  })
})
