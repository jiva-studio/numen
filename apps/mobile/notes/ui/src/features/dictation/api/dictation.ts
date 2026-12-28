import { create, fromBinary, toBinary } from '@bufbuild/protobuf'
import { createConnectionCallClient, type ConnectionCallFailure } from '@numen/core-client'
import { asFailure, asValue } from '@numen/result'
import { speech } from '@numen/plugin-sdk/contracts'
import type { MobileClients } from '@/shared/api/clients'
import { formatError } from '@/shared/api/errors'
import type { NumenCorePlugin } from '@/shared/api/numenCore'
import { t } from '@/shared/lib/t'

const SHELL = 'app'
const MICROPHONE_DENIED = 'microphone-denied'

/**
 * The current recognition of one stretch of speech. `openText` is heard after a final text, and the next frame
 * replaces it.
 */
export interface DictationFrame {
  readonly text: string
  readonly isFinal: boolean
  readonly openText: string
}

/** The line Numen Compute reports about its reached limit, or nothing when it reports none. */
type ReadLimitLine = () => Promise<string | undefined>

const isModelMissing = ({ failures }: ConnectionCallFailure): boolean =>
  failures.every((one) => one.code === 'unavailable') &&
  failures.some((one) => one.retryAfterMs !== undefined)

async function getFailureLine(
  failure: ConnectionCallFailure,
  readLimitLine: ReadLimitLine,
): Promise<string> {
  if (failure.error === 'noConnection') return t('dictation.noConnection')
  if (isModelMissing(failure)) return t('dictation.modelDownloading')
  switch (failure.failures.at(-1)?.code) {
    case 'rateLimited':
      return (await readLimitLine()) ?? t('dictation.limitReached')
    case 'rejectedKey':
    case 'paymentRequired':
    case 'unavailable':
      return t('dictation.notStarted')
    default:
      return failure.message || t('dictation.notStarted')
  }
}

/**
 * Opens the native microphone and reads the recognition through a core connection. An unavailable connection that
 * gives the time to ask again is one whose speech model is downloading.
 */
export function createDictationApi(
  rpc: MobileClients['connectionCalls'],
  capture: Pick<NumenCorePlugin, 'openAudio' | 'closeAudio' | 'addListener'>,
  readLimitLine: ReadLimitLine,
) {
  const client = createConnectionCallClient(rpc)
  return {
    async open() {
      try {
        const { sourceId } = await capture.openAudio()
        return asValue(sourceId)
      } catch (error) {
        if (
          typeof error === 'object' &&
          error !== null &&
          'code' in error &&
          error.code === MICROPHONE_DENIED
        ) {
          return asFailure(t('dictation.microphoneDenied'))
        }
        return asFailure(t('dictation.microphoneFailed'))
      }
    },
    async close(sourceId: string, shouldDiscard: boolean) {
      try {
        await capture.closeAudio({ sourceId, shouldDiscard })
        return asValue(null)
      } catch {
        return asFailure(t('dictation.microphoneFailed'))
      }
    },
    async follow(
      sourceId: string,
      signal: AbortSignal,
      onFrame: (frame: DictationFrame) => void,
      language = '',
    ) {
      const request = create(speech.DictateRequestSchema, {
        sourceId,
        language,
      })
      try {
        const frames = client.call(
          {
            pluginId: SHELL,
            operation: speech.OPERATION_DICTATE,
            payload: toBinary(speech.DictateRequestSchema, request),
            audioSourceId: sourceId,
          },
          { priority: 'interactive', signal },
        )
        for (;;) {
          const next = await frames.next()
          if (next.done)
            return next.value.ok
              ? asValue(null)
              : asFailure(await getFailureLine(next.value.error, readLimitLine))
          const { text, isFinal, openText } = fromBinary(speech.DictateFrameSchema, next.value)
          onFrame({ text, isFinal, openText })
        }
      } catch (error) {
        return asFailure(formatError(error) || t('dictation.notStarted'))
      }
    },
    watchMicrophone: (onError: (event: { sourceId: string }) => void) =>
      capture.addListener('microphoneError', onError),
    watchLevel: (onLevel: (event: { sourceId: string; level: number }) => void) =>
      capture.addListener('microphoneLevel', onLevel),
  }
}

export type DictationApi = ReturnType<typeof createDictationApi>
