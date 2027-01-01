import { create, fromBinary, toBinary } from '@bufbuild/protobuf'
import { flushPromises } from '@vue/test-utils'
import { WIRE_ERROR_CODE } from '@numen/core-client'
import { createCoreTransport } from '@numen/core-client/testing'
import { speech } from '@numen/plugin-sdk/contracts'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { effectScope, ref, watch } from 'vue'
import { createMobileClients } from '@/shared/api/clients'
import { createDictationApi } from '../api/dictation'
import { useDictation } from './useDictation'

type CoreAnswers = Parameters<typeof createCoreTransport>[0]

const SOURCE = 'audio-session'
const frame = (text: string, isFinal = false, openText = '') => ({
  frame: {
    case: 'data' as const,
    value: toBinary(
      speech.DictateFrameSchema,
      create(speech.DictateFrameSchema, { text, isFinal, openText }),
    ),
  },
})
const DONE = { frame: { case: 'done' as const, value: new Uint8Array() } }
/** The reason a connection gives when it refuses the session or the key: FAILURE_REASON_REJECTED_KEY. */
const REJECTED_KEY = 1
/** The reason a connection gives at a limit: FAILURE_REASON_RATE_LIMITED. */
const RATE_LIMITED = 3
/** The reason a connection gives when it cannot answer now: FAILURE_REASON_UNAVAILABLE. */
const UNAVAILABLE = 4
const MODEL_DOWNLOADING = 6
const MODEL_DOWNLOAD_FAILED = 7
const MODEL_DOWNLOAD_NETWORK = 8
const MODEL_DOWNLOAD_STORAGE = 9
const MODEL_DOWNLOAD_NO_SPACE = 10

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
    checkPermissions: async () => ({ microphone: 'granted' as const }),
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
  getLanguage?: () => string,
  readLimitLine: () => Promise<string | undefined> = () => Promise.resolve(undefined),
  isAllowed?: () => boolean,
) {
  const client = createMobileClients(createCoreTransport(answers)).connectionCalls
  const api = createDictationApi(client, capture, readLimitLine, isAllowed)
  const message = ref('Buy ')
  const scope = effectScope()
  scopes.push(scope)
  const sendLevel = (level: number, sourceId = SOURCE) =>
    capture.send('microphoneLevel', { sourceId, level })
  const dictation = scope.run(() => useDictation(message, () => api, getLanguage))!
  return { message, capture, sendLevel, dispose: () => scope.stop(), ...dictation }
}

describe('dictating into the phone message', () => {
  it('sends the language selected when the dictation starts', async () => {
    const opening = createDeferred<{ sourceId: string }>()
    const capture = createCapture()
    capture.openAudio.mockReturnValue(opening.promise)
    const language = ref('ja')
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
    language.value = 'ru'
    opening.resolve({ sourceId: SOURCE })
    await flushPromises()
    field.record('start')
    await flushPromises()

    expect(sent).toEqual(['ja', 'ru'])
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

  it('keeps the words after a sentence in the message when the sentence becomes final', async () => {
    const field = createField({
      connectionCalls: {
        async *call() {
          yield frame('tomatoes. Also')
          yield frame('tomatoes.', true, 'Also')
          await NEVER
        },
      },
    })
    const drafts: string[] = []
    watch(field.message, (draft) => drafts.push(draft), { flush: 'sync' })

    field.record('start')
    await flushPromises()
    expect(drafts).toEqual(['Buy tomatoes. Also'])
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

    expect(field.error.value).toBe('Microphone access was denied.')
    expect(field.message.value).toBe('Buy ')
  })

  it('says that the microphone could not be used when the phone does not open it', async () => {
    const capture = createCapture()
    capture.openAudio.mockRejectedValue(new Error('The app is not on screen.'))
    const field = createField({}, capture)
    field.record('start')
    await flushPromises()

    expect(field.error.value).toBe('Could not use the microphone.')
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
    ['refused, with no error, while speech may not leave the phone', false, null],
    ['an error once speech may leave it', true, 'The model is downloading'],
  ])('is %s', async (_name, isAllowed, error) => {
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
                    {
                      connectionName: 'On this device',
                      reason: 'no model',
                      code: MODEL_DOWNLOADING,
                      retryAfterMs: 5000n,
                    },
                    { connectionName: 'Numen Compute', reason: 'not allowed', code: UNAVAILABLE },
                  ],
                },
              },
            }
          },
        },
      },
      createCapture(),
      undefined,
      undefined,
      () => isAllowed,
    )
    field.record('start')
    await flushPromises()

    expect(field.refused.value !== null).toBe(!isAllowed)
    expect(field.error.value).toBe(error)
    expect(field.isRecording.value).toBe(false)
    expect(field.message.value).toBe('Buy ')
    expect(field.capture.closeAudio).toHaveBeenCalledOnce()
  })

  it('goes on without the permission while the phone recognizes the speech itself', async () => {
    const field = createField(
      {
        connectionCalls: {
          async *call() {
            yield frame('milk', true)
            yield DONE
          },
        },
      },
      createCapture(),
      undefined,
      undefined,
      () => false,
    )
    field.record('start')
    await flushPromises()

    expect(field.message.value).toBe('Buy milk')
    expect(field.refused.value).toBeNull()
  })

  it.each([
    ['alone', []],
    [
      'with no other connection reached',
      [{ connectionName: 'Harbor', reason: 'no network', code: UNAVAILABLE }],
    ],
  ])('says that the model is downloading when it is missing, %s', async (_name, others) => {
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
                    connectionName: 'On this device',
                    reason: 'no model',
                    code: MODEL_DOWNLOADING,
                    retryAfterMs: 5000n,
                  },
                  ...others,
                ],
              },
            },
          }
        },
      },
    })
    field.record('start')
    await flushPromises()

    expect(field.error.value).toBe('The model is downloading')
  })

  it.each([
    [MODEL_DOWNLOAD_FAILED, 'Could not download the speech model. Try again.'],
    [
      MODEL_DOWNLOAD_NETWORK,
      'Could not download the speech model. Check your network connection and try again.',
    ],
    [
      MODEL_DOWNLOAD_STORAGE,
      'Could not save the speech model. Check storage access and try again.',
    ],
    [MODEL_DOWNLOAD_NO_SPACE, 'Could not download the speech model. Free up space and try again.'],
    [UNAVAILABLE, 'Could not start dictation.'],
  ] as const)(
    'shows the provider reason for code %i independently of its retry delay',
    async (code, expected) => {
      const field = createField({
        connectionCalls: {
          async *call() {
            yield {
              frame: {
                case: 'failure',
                value: {
                  error: WIRE_ERROR_CODE.ALL_FAILED,
                  failures: [
                    { connectionName: 'Harbor', reason: 'unavailable', code, retryAfterMs: 5000n },
                  ],
                },
              },
            }
          },
        },
      })
      field.record('start')
      await flushPromises()
      expect(field.error.value).toBe(expected)
      expect(field.capture.closeAudio).toHaveBeenCalledOnce()
      expect(field.message.value).toBe('Buy ')
    },
  )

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
                    {
                      connectionName: 'On this device',
                      reason: 'no model',
                      code: MODEL_DOWNLOAD_NETWORK,
                    },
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

    expect(field.error.value).toBe('No connection can transcribe speech.')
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
    expect(field.error.value).toBe('Microphone access was denied.')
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

    field.capture.send('microphoneError', { sourceId: SOURCE })
    await flushPromises()
    expect(field.isRecording.value).toBe(false)
    expect(field.level.value).toBe(0)
    expect(field.error.value).toBe('Could not use the microphone.')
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
