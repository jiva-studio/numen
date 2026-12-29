/**
 * Downloads of files that are not on this device: bringing bytes onto the device, taking them off,
 * and asking how far a download has come.
 */
import type { Client } from '@connectrpc/connect'
import { ErrorCode as ProtoErrorCode, type FileService } from '@numen/protocol'
import {
  asFailure,
  asValue,
  formatErrorCodeMessage,
  formatErrorMessage,
  getMessage,
  type Result,
} from '@numen/result'
import type { ProviderReason } from '../providerReason'

/** The calls of FileService a window makes for downloads. */
export type DownloadRpc = Pick<
  Client<typeof FileService>,
  'fetchFile' | 'dropDownload' | 'getDownloadProgress'
>

/** How far a download has come; `isKnown` is false when no download of the file runs. */
export interface DownloadProgress {
  readonly isKnown: boolean
  readonly bytesDone: number
  readonly bytesTotal: number
}

/** Why a download call did not succeed: the text of its code, and `reason` as the core or the provider gives it. */
export interface DownloadFailure {
  readonly message: string
  readonly reason?: ProviderReason
  readonly unmetRequirement: string
}

/** The downloads of the files that are not on this device, as a window asks about them. */
export interface DownloadClient {
  /** Brings the bytes of the absent file at `path` onto this device. */
  fetchFile(path: string): Promise<Result<null, DownloadFailure>>
  /** Takes the bytes of the downloaded file at `path` off this device. */
  dropDownload(path: string): Promise<Result<null, DownloadFailure>>
  /** How many bytes of the file at `path` have come and how many the file has; the failure is the words the person reads. */
  getDownloadProgress(path: string): Promise<Result<DownloadProgress>>
}

const readDownloadAnswer = (answer: {
  readonly error?: ProtoErrorCode | undefined
  readonly detail?: string | undefined
  readonly params?: Readonly<Record<string, string>> | undefined
  readonly unmetRequirement?: string | undefined
}): Result<null, DownloadFailure> => {
  const code = answer.error ?? ProtoErrorCode.UNSPECIFIED
  if (code !== ProtoErrorCode.UNSPECIFIED) {
    return asFailure({
      message:
        code === ProtoErrorCode.NOT_FOUND ? getMessage('notFound') : formatErrorCodeMessage(code),
      reason: { text: answer.detail ?? '', params: answer.params ?? {} },
      unmetRequirement: answer.unmetRequirement ?? '',
    })
  }
  return asValue(null)
}

const readDownloadFailure = (failure: unknown): Result<null, DownloadFailure> =>
  asFailure({ message: formatErrorMessage(failure), unmetRequirement: '' })

/** The download calls of a window over `rpc`. */
export function createDownloadClient(rpc: DownloadRpc): DownloadClient {
  return {
    async fetchFile(path) {
      try {
        return readDownloadAnswer(await rpc.fetchFile({ path }))
      } catch (failure) {
        return readDownloadFailure(failure)
      }
    },
    async dropDownload(path) {
      try {
        return readDownloadAnswer(await rpc.dropDownload({ path }))
      } catch (failure) {
        return readDownloadFailure(failure)
      }
    },
    async getDownloadProgress(path) {
      try {
        const answer = await rpc.getDownloadProgress({ path })
        return asValue({
          isKnown: answer.isKnown,
          bytesDone: Number(answer.bytesDone),
          bytesTotal: Number(answer.bytesTotal),
        })
      } catch (failure) {
        return asFailure(formatErrorMessage(failure))
      }
    },
  }
}
