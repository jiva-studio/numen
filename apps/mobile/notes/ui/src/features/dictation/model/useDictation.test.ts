import { create, fromBinary, toBinary } from '@bufbuild/protobuf'
import { flushPromises } from '@vue/test-utils'
import { WIRE_ERROR_CODE } from '@numen/core-client'
import { createCoreTransport } from '@numen/core-client/testing'
import { speech } from '@numen/plugin-sdk/contracts'
import { ReportedError } from '@numen/result'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { effectScope, ref } from 'vue'
import { createMobileClients } from '@/shared/api/clients'
import { createDictationApi } from '../api/dictation'
import type { DictationLanguage } from '../lib/language'
import { WORDS } from '../words'
import { useDictation } from './useDictation'
import { useDictationLanguage } from './useDictationLanguage'

type CoreAnswers = Parameters<typeof createCoreTransport>[0]

const SOURCE = 'audio-session'
const frame = (text: string, isFinal = false) => ({
  frame: {
    case: 'data' as const,
    value: toBinary(
      speech.DictateFrameSchema,
      create(speech.DictateFrameSchema, { text, isFinal }),
    ),
  },
})
const DONE = { frame: { case: 'done' as const, value: new Uint8Array() } }
/** The reason a connection gives when it refuses the session or the key: FAILURE_REASON_REJECTED_KEY. */
const REJECTED_KEY = 1
/** The reason a connection gives at a limit: FAILURE_REASON_RATE_LIMITED. */
const RATE_LIMITED = 3

const scopes: ReturnType<typeof effectScope>[] = []
afterEach(() => {
  for (const scope of scopes.splice(0)) scope.stop()
})

function createDeferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>((done) => {
    resolve = done
  })
  return { promise, resolve }
}

function createCapture() {
  const listeners = new Set<{ event: string; listener: (payload: never) => void }>()
  return {
    openAudio: vi.fn(async () => ({ sourceId: SOURCE })),
    closeAudio: vi.fn(async (_request: { sourceId: string; shouldDiscard: boolean }) => undefined),
    addListener: async (event: string, listener: (payload: never) => void) => {
      const added = { event, listener }
      listeners.add(added)
      return {
        remove: async () => {
          listeners.delete(added)
        },
      }
    },
    getListenedEvents: () => [...listeners].map(({ event }) => event),
    send(event: string, payload: { sourceId: string; level?: number; message?: string }) {
      for (const one of listeners) if (one.event === event) one.listener(payload as never)
    },
  }
}

function createField(
  answers: CoreAnswers,
  capture = createCapture(),
  getLanguage?: () => DictationLanguage | Promise<DictationLanguage>,
  readLimitLine: () => Promise<string | undefined> = () => Promise.resolve(undefined),
) {
  const client = createMobileClients(createCoreTransport(answers)).connectionCalls
  const api = createDictationApi(client, capture, readLimitLine)
  const message = ref('Buy ')
  const scope = effectScope()
  scopes.push(scope)
  const sendLevel = (level: number, sourceId = SOURCE) =>
    capture.send('microphoneLevel', { sourceId, level })
  const dictation = scope.run(() => useDictation(message, () => api, getLanguage))!
  return { message, capture, sendLevel, dispose: () => scope.stop(), ...dictation }
}

describe('dictating into the phone message', () => {
  it('opens the microphone during startup and sends the saved language with the first dictation', async () => {
    const preference = createDeferred<string>()
    const language = useDictationLanguage({
      getItem: () => preference.promise,
      setItem: vi.fn(),
    })
    const sent: string[] = []
    const field = createField(
      {
        connectionCalls: {
          async *call(request) {
            sent.push(fromBinary(speech.DictateRequestSchema, request.payload).language)
            yield DONE
          },
        },
      },
      createCapture(),
      language.getLanguage,
    )

    field.record('start')
    await flushPromises()
    expect(field.capture.openAudio).toHaveBeenCalledOnce()
    expect(sent).toEqual([])

    preference.resolve('sr')
    await flushPromises()
    expect(sent).toEqual(['sr'])
  })

  it('submits the captured audio in the saved language after the stop', async () => {
    const preference = createDeferred<DictationLanguage>()
    const sent: Array<{ language: string; sourceId: string }> = []
    const field = createField(
      {
        connectionCalls: {
          async *call(request) {
            const { language, sourceId } = fromBinary(speech.DictateRequestSchema, request.payload)
            sent.push({ language, sourceId })
            yield frame('tomatoes', true)
            yield DONE
          },
        },
      },
      createCapture(),
      () => preference.promise,
    )

    field.record('start')
    await flushPromises()
    field.record('stop')
    await flushPromises()
    expect(field.capture.closeAudio).toHaveBeenCalledExactlyOnceWith({
      sourceId: SOURCE,
      shouldDiscard: false,
    })
    expect(sent).toEqual([])
    expect(field.isFinishing.value).toBe(true)

    preference.resolve('sr')
    await flushPromises()
    expect(sent).toEqual([{ language: 'sr', sourceId: SOURCE }])
    expect(field.message.value).toBe('Buy tomatoes')
    expect(field.isFinishing.value).toBe(false)
  })

  it.each(['cancel', 'dispose'] as const)(
    'discards audio on %s before the saved language arrives',
    async (step) => {
      const preference = createDeferred<DictationLanguage>()
      const call = vi.fn(async function* () {
        yield DONE
      })
      const field = createField(
        { connectionCalls: { call } },
        createCapture(),
        () => preference.promise,
      )

      field.record('start')
      await flushPromises()
      if (step === 'cancel') field.record('cancel')
      else field.dispose()

      preference.resolve('sr')
      await flushPromises()
      expect(field.capture.closeAudio).toHaveBeenCalledExactlyOnceWith({
        sourceId: SOURCE,
        shouldDiscard: true,
      })
      expect(call).not.toHaveBeenCalled()
      expect(field.message.value).toBe('Buy ')
    },
  )

  it('sends the language selected when the dictation starts', async () => {
    const opening = createDeferred<{ sourceId: string }>()
    const capture = createCapture()
    capture.openAudio.mockReturnValue(opening.promise)
    const language = ref<DictationLanguage>('ja')
    const sent: string[] = []
    const field = createField(
      {
        connectionCalls: {
          async *call(request) {
            sent.push(fromBinary(speech.DictateRequestSchema, request.payload).language)
            yield DONE
          },
        },
      },
      capture,
      () => language.value,
    )

    field.record('start')
    language.value = 'auto'
    opening.resolve({ sourceId: SOURCE })
    await flushPromises()
    field.record('start')
    await flushPromises()

    expect(sent).toEqual(['ja', ''])
  })

  it('measures opening the microphone, the first frame, the first words and the longest gap', async () => {
    const names = ['open-audio', 'first-frame', 'first-text', 'longest-gap']
    const read = () =>
      names.map((name) => performance.getEntriesByName(`numen.dictation.${name}`).length)
    for (const name of names) performance.clearMeasures(`numen.dictation.${name}`)
    const heard = createDeferred<void>()
    const field = createField({
      connectionCalls: {
        async *call() {
          yield frame('')
          yield frame('to')
          await heard.promise
          yield frame('tomatoes', true)
          yield DONE
        },
      },
    })

    field.record('start')
    await flushPromises()
    expect(read()).toEqual([1, 1, 1, 0])

    heard.resolve()
    await flushPromises()
    expect(read()).toEqual([1, 1, 1, 1])
  })

  it('measures no first words when nothing was heard', async () => {
    performance.clearMeasures('numen.dictation.first-text')
    const field = createField({
      connectionCalls: {
        async *call() {
          yield frame('')
          yield DONE
        },
      },
    })

    field.record('start')
    await flushPromises()
    expect(performance.getEntriesByName('numen.dictation.first-text')).toHaveLength(0)
  })

  it('replaces interim text with final text and keeps the unsent message after the stop', async () => {
    const released = createDeferred<void>()
    const requests: Array<{ sourceId: string; payloadSource: string; operation: string }> = []
    const field = createField({
      connectionCalls: {
        async *call(request) {
          requests.push({
            sourceId: request.audioSourceId,
            payloadSource: fromBinary(speech.DictateRequestSchema, request.payload).sourceId,
            operation: request.operation,
          })
          yield frame('tomato')
          await released.promise
          yield frame('tomatoes', true)
          yield frame('and')
          yield frame('and seeds', true)
          yield DONE
        },
      },
    })

    field.record('start')
    await flushPromises()
    expect(field.message.value).toBe('Buy tomato')
    expect(requests).toStrictEqual([
      { sourceId: SOURCE, payloadSource: SOURCE, operation: speech.OPERATION_DICTATE },
    ])

    field.record('stop')
    await flushPromises()
    expect(field.capture.closeAudio).toHaveBeenCalledWith({
      sourceId: SOURCE,
      shouldDiscard: false,
    })
    expect(field.isFinishing.value).toBe(true)

    released.resolve()
    await flushPromises()
    expect(field.message.value).toBe('Buy tomatoes and seeds')
    expect(field.isFinishing.value).toBe(false)
    expect(field.error.value).toBeNull()
  })

  it('restores the typed text and cancels the stream when the dictation is cancelled', async () => {
    const released = createDeferred<void>()
    const cancelCall = vi.fn(() => ({}))
    const field = createField({
      connectionCalls: {
        async *call() {
          yield frame('tomato')
          await released.promise
          yield frame('tomatoes', true)
          yield DONE
        },
        cancelCall,
      },
    })

    field.record('start')
    await flushPromises()
    expect(field.message.value).toBe('Buy tomato')

    field.record('cancel')
    released.resolve()
    await flushPromises()
    expect(field.message.value).toBe('Buy ')
    expect(field.capture.closeAudio).toHaveBeenCalledWith({ sourceId: SOURCE, shouldDiscard: true })
    expect(cancelCall).toHaveBeenCalledOnce()
  })

  it('discards the microphone session when permission arrives after the stop', async () => {
    const opening = createDeferred<{ sourceId: string }>()
    const capture = createCapture()
    capture.openAudio.mockReturnValue(opening.promise)
    const field = createField({}, capture)

    field.record('start')
    field.record('stop')
    opening.resolve({ sourceId: SOURCE })
    await flushPromises()

    expect(field.capture.closeAudio).toHaveBeenCalledWith({ sourceId: SOURCE, shouldDiscard: true })
    expect(field.message.value).toBe('Buy ')
    expect(field.isFinishing.value).toBe(false)
    expect(field.error.value).toBeNull()
  })

  it('shows a microphone denial without changing the message', async () => {
    const capture = createCapture()
    capture.openAudio.mockRejectedValue({ code: 'microphone-denied' })
    const field = createField({}, capture)
    field.record('start')
    await flushPromises()

    expect(field.error.value).toBe(WORDS.microphoneDenied)
    expect(field.message.value).toBe('Buy ')
  })

  it('shows a microphone denial that arrives after the cancel', async () => {
    const capture = createCapture()
    capture.openAudio.mockRejectedValue({ code: 'microphone-denied' })
    const field = createField({}, capture)

    field.record('start')
    field.record('cancel')
    await flushPromises()

    expect(field.error.value).toBe(WORDS.microphoneDenied)
    expect(field.message.value).toBe('Buy ')
  })

  it('shows no other microphone failure after the cancel, even with the text of a denial', async () => {
    const capture = createCapture()
    capture.openAudio.mockRejectedValue(new ReportedError(WORDS.microphoneDenied))
    const field = createField({}, capture)

    field.record('start')
    field.record('cancel')
    await flushPromises()

    expect(field.error.value).toBeNull()
  })

  it('says that dictation could not start when Numen Compute refuses the session', async () => {
    const field = createField({
      connectionCalls: {
        async *call() {
          yield {
            frame: {
              case: 'failure',
              value: {
                error: WIRE_ERROR_CODE.ALL_FAILED,
                failures: [
                  {
                    connectionName: 'Numen Compute',
                    reason: 'session refused',
                    code: REJECTED_KEY,
                  },
                ],
              },
            },
          }
        },
      },
    })
    field.record('start')
    await flushPromises()

    expect(field.error.value).toBe('Could not start dictation.')
  })

  it.each([
    [
      'the line of the reached limit',
      'Monthly limit reached until 1 January 2027',
      'Monthly limit reached until 1 January 2027',
    ],
    ['that the limit is reached where no line names it', undefined, 'Limit reached'],
  ])('shows %s and keeps the message', async (_name, line, expected) => {
    const field = createField(
      {
        connectionCalls: {
          async *call() {
            yield {
              frame: {
                case: 'failure',
                value: {
                  error: WIRE_ERROR_CODE.ALL_FAILED,
                  failures: [
                    { connectionName: 'Numen Compute', reason: 'limit', code: RATE_LIMITED },
                  ],
                },
              },
            }
          },
        },
      },
      createCapture(),
      undefined,
      () => Promise.resolve(line),
    )
    field.record('start')
    await flushPromises()

    expect(field.error.value).toBe(expected)
    expect(field.message.value).toBe('Buy ')
  })

  it('stops the microphone and shows when no connection can dictate', async () => {
    const field = createField({
      connectionCalls: {
        async *call() {
          yield { frame: { case: 'failure', value: { error: WIRE_ERROR_CODE.NO_CONNECTION } } }
        },
      },
    })
    field.record('start')
    await flushPromises()

    expect(field.error.value).toBe(WORDS.noConnection)
    expect(field.capture.closeAudio).toHaveBeenCalledWith({ sourceId: SOURCE, shouldDiscard: true })
    expect(field.message.value).toBe('Buy ')
  })
})

const NEVER = new Promise<void>(() => undefined)

const hearAndWait = (words: string): CoreAnswers => ({
  connectionCalls: {
    async *call() {
      yield frame(words)
      await NEVER
    },
  },
})

describe('a running dictation', () => {
  it('records from the start until the stop, and then finishes', async () => {
    const stopped = createDeferred<void>()
    const field = createField({
      connectionCalls: {
        async *call() {
          yield frame('tomato')
          await stopped.promise
          yield frame('tomatoes', true)
          yield DONE
        },
      },
    })
    const getState = () => [field.isRecording.value, field.isFinishing.value]
    expect(getState()).toEqual([false, false])

    field.record('start')
    expect(getState()).toEqual([true, false])
    await flushPromises()
    expect(getState()).toEqual([true, false])

    field.record('stop')
    expect(getState()).toEqual([false, true])
    stopped.resolve()
    await flushPromises()
    expect(getState()).toEqual([false, false])
    expect(field.message.value).toBe('Buy tomatoes')
  })

  it('no longer records when it is cancelled', async () => {
    const field = createField(hearAndWait('tomato'))
    field.record('start')
    await flushPromises()
    field.record('cancel')
    expect(field.isRecording.value).toBe(false)
  })

  it('no longer records when the microphone is denied', async () => {
    const capture = createCapture()
    capture.openAudio.mockRejectedValue({ code: 'microphone-denied' })
    const field = createField({}, capture)
    field.record('start')
    await flushPromises()
    expect(field.isRecording.value).toBe(false)
    expect(field.error.value).toBe(WORDS.microphoneDenied)
  })

  it('ends when the microphone fails, and keeps the words heard', async () => {
    const words = createDeferred<void>()
    const field = createField({
      connectionCalls: {
        async *call() {
          yield frame('tomatoes', true)
          words.resolve()
          await NEVER
        },
      },
    })
    field.record('start')
    await words.promise
    await flushPromises()
    field.sendLevel(0.6)

    field.capture.send('microphoneError', { sourceId: SOURCE, message: 'The microphone is gone.' })
    await flushPromises()
    expect(field.isRecording.value).toBe(false)
    expect(field.level.value).toBe(0)
    expect(field.error.value).toBe('The microphone is gone.')
    expect(field.message.value).toBe('Buy tomatoes')
    expect(field.capture.closeAudio).toHaveBeenCalledExactlyOnceWith({
      sourceId: SOURCE,
      shouldDiscard: true,
    })
  })

  it('adds the words of the next dictation to those of the one before', async () => {
    const said = ['tomatoes', 'and seeds']
    const field = createField({
      connectionCalls: {
        async *call() {
          yield frame(said.shift() ?? '', true)
          yield DONE
        },
      },
    })
    field.record('start')
    await flushPromises()
    field.record('start')
    await flushPromises()
    expect(field.message.value).toBe('Buy tomatoes and seeds')
  })
})

describe('the loudness of a dictation', () => {
  it('follows the microphone and is zero once the dictation is stopped', async () => {
    const field = createField(hearAndWait('tomato'))
    expect(field.level.value).toBe(0)
    field.record('start')
    await flushPromises()

    field.sendLevel(0.4)
    expect(field.level.value).toBe(0.4)
    field.sendLevel(0.7)
    expect(field.level.value).toBe(0.7)

    field.record('stop')
    expect(field.level.value).toBe(0)
    field.sendLevel(0.5)
    expect(field.level.value).toBe(0)
  })

  it('leaves out a microphone that is not the one of the dictation', async () => {
    const field = createField(hearAndWait('tomato'))
    field.sendLevel(0.9)
    expect(field.level.value).toBe(0)

    field.record('start')
    await flushPromises()
    field.sendLevel(0.3)
    field.sendLevel(0.9, 'audio-session-before')
    expect(field.level.value).toBe(0.3)
  })

  it('is watched until the dictation is disposed', async () => {
    const field = createField({})
    await flushPromises()
    expect(field.capture.getListenedEvents().sort()).toEqual(['microphoneError', 'microphoneLevel'])
    field.dispose()
    await flushPromises()
    expect(field.capture.getListenedEvents()).toEqual([])
  })
})
