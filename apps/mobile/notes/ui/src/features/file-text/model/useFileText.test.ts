/** The text of a recording opened on the phone, over the calls of the core held in memory. */
import { afterEach, describe, expect, it } from 'vitest'
import { effectScope, ref } from 'vue'
import { flushPromises } from '@vue/test-utils'
import { browserTimer } from '@numen/mobile-ui'
import { asFailure, asValue } from '@numen/result'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import type { FileTextApi } from '../api/fileText'
import { useFileText } from './useFileText'

const scopes: ReturnType<typeof effectScope>[] = []

const NO_CONNECTION = 'no connection can transcribe speech'

async function openRecording(api: Partial<FileTextApi>) {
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
    useFileText(calls, browserTimer, path, (failure) => failures.push(failure)),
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

  it('keeps the reason on the page when the text could not be read', async () => {
    const { page, failures } = await openRecording({
      readTranscript: async () => asFailure('request timed out'),
    })

    expect(page.state.value).toStrictEqual({ kind: 'error', message: 'request timed out' })
    expect(failures).toStrictEqual([])
  })
})
