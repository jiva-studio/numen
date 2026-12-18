import { create, fromBinary, toBinary } from '@bufbuild/protobuf'
import { createConnectionCallClient, type ConnectionCallFailure } from '@numen/core-client'
import { asFailure, asValue } from '@numen/result'
import { speech } from '@numen/plugin-sdk/contracts'
import type { IdentityApi } from '@/entities/identity'
import type { MobileClients } from '@/shared/api/clients'
import { formatError } from '@/shared/api/errors'
import type { NumenCorePlugin } from '@/shared/api/numenCore'
import type { DictationLanguage } from '../lib/language'
import { WORDS } from '../words'

const SHELL = 'app'
const MICROPHONE_DENIED = 'microphone-denied'

/** The current recognition of one stretch of speech. */
export interface DictationFrame {
  readonly text: string
  readonly isFinal: boolean
}

function getFailureLine(failure: ConnectionCallFailure): string {
  if (failure.error === 'noConnection') return WORDS.noConnection
  switch (failure.failures.at(-1)?.code) {
    case 'rateLimited':
      return WORDS.limitReached
    case 'rejectedKey':
    case 'paymentRequired':
      return WORDS.notSignedIn
    case 'unavailable':
      return WORDS.notStarted
    default:
      return failure.message || WORDS.notStarted
  }
}

async function readFailure(
  failure: ConnectionCallFailure,
  identity: Pick<IdentityApi, 'getIdentity'>,
): Promise<string> {
  if (failure.error === 'noConnection') {
    const found = await identity.getIdentity()
    if (found.ok && found.value === undefined) return WORDS.notSignedIn
  }
  return getFailureLine(failure)
}

/** Opens the native microphone and reads the recognition through a core connection. */
export function createDictationApi(
  rpc: MobileClients['connectionCalls'],
  capture: Pick<NumenCorePlugin, 'openAudio' | 'closeAudio' | 'addListener'>,
  identity: Pick<IdentityApi, 'getIdentity'>,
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
          return asFailure(WORDS.microphoneDenied)
        }
        return asFailure(formatError(error) || WORDS.microphoneFailed)
      }
    },
    async close(sourceId: string, shouldDiscard: boolean) {
      try {
        await capture.closeAudio({ sourceId, shouldDiscard })
        return asValue(null)
      } catch (error) {
        return asFailure(formatError(error) || WORDS.microphoneFailed)
      }
    },
    async follow(
      sourceId: string,
      signal: AbortSignal,
      onFrame: (frame: DictationFrame) => void,
      language: DictationLanguage = 'auto',
    ) {
      const request = create(speech.DictateRequestSchema, {
        sourceId,
        language: language === 'auto' ? '' : language,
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
              : asFailure(await readFailure(next.value.error, identity))
          const { text, isFinal } = fromBinary(speech.DictateFrameSchema, next.value)
          onFrame({ text, isFinal })
        }
      } catch (error) {
        return asFailure(formatError(error) || WORDS.notStarted)
      }
    },
    watchMicrophone: (onError: (event: { sourceId: string; message: string }) => void) =>
      capture.addListener('microphoneError', onError),
  }
}

export type DictationApi = ReturnType<typeof createDictationApi>
