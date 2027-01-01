import { create, fromBinary, toBinary } from '@bufbuild/protobuf'
import { createConnectionCallClient, type ConnectionCallFailure } from '@numen/core-client'
import { asFailure, asValue } from '@numen/result'
import { reportFailure } from '@numen/ui'
import { speech } from '@numen/plugin-sdk/contracts'
import type { MobileClients } from '@/shared/api/clients'
import { formatError, logCallFailure } from '@/shared/api/errors'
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

/** The failure of a dictation that has to leave the phone without the permission for it. */
export const NOT_ALLOWED = 'not-allowed'

/** The line Numen Compute reports about its reached limit, or nothing when it reports none. */
type ReadLimitLine = () => Promise<string | undefined>

const isUnavailable = ({ error, failures }: ConnectionCallFailure): boolean =>
  error !== 'noConnection' && failures.at(-1)?.code === 'unavailable'

function getModelFailure(failure: ConnectionCallFailure): string | undefined {
  let message: string | undefined
  for (const { code } of failure.failures) {
    switch (code) {
      case 'modelDownloading':
        message ??= t('dictation.modelDownloading')
        break
      case 'modelDownloadNetwork':
        message = t('dictation.modelDownloadNetwork')
        break
      case 'modelDownloadStorage':
        message = t('dictation.modelDownloadStorage')
        break
      case 'modelDownloadNoSpace':
        message = t('dictation.modelDownloadNoSpace')
        break
      case 'modelDownloadFailed':
        message = t('dictation.modelDownloadFailed')
        break
      case 'unavailable':
        break
      default:
        return undefined
    }
  }
  return message
}

async function getFailureLine(
  failure: ConnectionCallFailure,
  readLimitLine: ReadLimitLine,
): Promise<string> {
  if (failure.error === 'noConnection') return t('dictation.noConnection')
  logCallFailure(failure)
  if (failure.failures.at(-1)?.code !== 'rateLimited') {
    return getModelFailure(failure) ?? t('dictation.notStarted')
  }
  return (await readLimitLine()) ?? t('common.limitReached')
}

async function isMicrophoneUndecided(
  capture: Pick<NumenCorePlugin, 'checkPermissions'>,
): Promise<boolean> {
  try {
    return (await capture.checkPermissions()).microphone === 'prompt'
  } catch (error) {
    reportFailure(error)
    return false
  }
}

/**
 * Opens the native microphone and reads the recognition through a core connection. The provider reports the state of
 * the download. While `isAllowed` says that speech may not leave
 * the phone, a recognition with no connection available fails with `NOT_ALLOWED`.
 */
export function createDictationApi(
  rpc: MobileClients['connectionCalls'],
  capture: Pick<NumenCorePlugin, 'openAudio' | 'closeAudio' | 'checkPermissions' | 'addListener'>,
  readLimitLine: ReadLimitLine,
  isAllowed: () => boolean = () => true,
) {
  const getFailure = async (failure: ConnectionCallFailure): Promise<string> =>
    !isAllowed() && isUnavailable(failure) ? NOT_ALLOWED : getFailureLine(failure, readLimitLine)
  const client = createConnectionCallClient(rpc)
  return {
    isMicrophoneUndecided: () => isMicrophoneUndecided(capture),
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
            return next.value.ok ? asValue(null) : asFailure(await getFailure(next.value.error))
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
