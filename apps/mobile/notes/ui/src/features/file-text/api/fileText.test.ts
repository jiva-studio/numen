/** The answer to a request for a transcript, read from a core held in memory. */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { WIRE_ERROR_CODE } from '@numen/core-client'
import { createCoreTransport, createLostConnection } from '@numen/core-client/testing'
import { setPluginLocales } from '@numen/plugin-host'
import { asFailure, asValue } from '@numen/result'
import { createTranslator, setLanguage } from '@numen/ui'
import { createFileTextClients } from '@/shared/api/clients'
import { createFileTextApi } from './fileText'

const COMPUTE = 'org.example.compute'

const RECORDING = 'Talks/Spring tide.mp3'

function createApi(transport: ReturnType<typeof createCoreTransport>) {
  return createFileTextApi(createFileTextClients(transport))
}

afterEach(() => {
  vi.useRealTimers()
  setLanguage('en')
  setPluginLocales([], createTranslator)
})

describe('a transcription that failed', () => {
  it('gives the sentence of the plugin in the current language', async () => {
    setPluginLocales(
      [
        {
          id: COMPUTE,
          locales: {
            en: '{"error.busy": "{path}: the recording is already being transcribed"}',
            ru: '{"error.busy": "{path}: запись уже расшифровывается"}',
          },
        },
      ],
      createTranslator,
    )
    setLanguage('ru')
    const transport = createCoreTransport({
      pluginCommands: {
        runPluginCommand: (request) => ({
          error: WIRE_ERROR_CODE.INTERNAL,
          message: 'error.busy',
          params: { path: request.path },
          pluginId: COMPUTE,
        }),
      },
    })
    const api = createApi(transport)

    const answer = await api.transcribe(RECORDING, new AbortController().signal)

    expect(answer).toStrictEqual(asFailure(`${RECORDING}: запись уже расшифровывается`))
  })
})

describe('the transcription of the open recording', () => {
  const textSubject = { vaultId: 'notebook', path: RECORDING, kind: 'transcript' }

  it('asks for the recording and follows the confirmed snapshots', async () => {
    const transport = createCoreTransport({
      windowService: {
        async *watchTasks(request) {
          expect(request).toMatchObject({ windowId: 'editor', textSubject })
          yield { textSubject, tasks: [{ id: 'first' }] }
          yield {
            textSubject,
            tasks: [{ failureReason: 'error.notTranscribed' }, { id: 'second' }],
          }
          yield { textSubject, tasks: [{ failureReason: 'error.limitReached' }] }
          yield { textSubject, tasks: [] }
        },
      },
    })
    const stream = createApi(transport).watchTranscription(
      'notebook',
      RECORDING,
      new AbortController().signal,
    )

    expect((await stream.next()).value).toStrictEqual(asValue(true))
    expect((await stream.next()).value).toStrictEqual(asValue(true))
    expect((await stream.next()).value).toStrictEqual(asValue(false))
    expect((await stream.next()).value).toStrictEqual(asValue(false))
    await stream.return(undefined)
  })

  it('reports a lost connection and follows the recording again', async () => {
    vi.useFakeTimers()
    let attempts = 0
    const transport = createCoreTransport({
      windowService: {
        async *watchTasks() {
          attempts += 1
          if (attempts === 1) throw createLostConnection('offline')
          yield { textSubject, tasks: [] }
        },
      },
    })
    const stream = createApi(transport).watchTranscription(
      'notebook',
      RECORDING,
      new AbortController().signal,
    )

    expect((await stream.next()).value).toMatchObject({ ok: false })
    const update = stream.next()
    await vi.advanceTimersByTimeAsync(1000)
    expect((await update).value).toStrictEqual(asValue(false))
    expect(attempts).toBe(2)
    await stream.return(undefined)
  })

  it('ends without retrying when the core does not confirm the requested text', async () => {
    const transport = createCoreTransport({
      windowService: {
        async *watchTasks() {
          yield { tasks: [] }
        },
      },
    })
    const stream = createApi(transport).watchTranscription(
      'notebook',
      RECORDING,
      new AbortController().signal,
    )

    expect((await stream.next()).value).toMatchObject({ ok: false })
    expect((await stream.next()).done).toBe(true)
  })

  it('closes the stream when the recording is left during a retry', async () => {
    vi.useFakeTimers()
    let attempts = 0
    const transport = createCoreTransport({
      windowService: {
        async *watchTasks() {
          attempts += 1
          yield { textSubject, tasks: [{ id: 'first' }] }
        },
      },
    })
    const controller = new AbortController()
    const stream = createApi(transport).watchTranscription('notebook', RECORDING, controller.signal)
    expect((await stream.next()).value).toStrictEqual(asValue(true))
    expect((await stream.next()).value).toMatchObject({ ok: false })

    const retry = stream.next()
    controller.abort()
    await vi.advanceTimersByTimeAsync(1000)
    expect((await retry).done).toBe(true)
    expect(attempts).toBe(1)
  })
})
