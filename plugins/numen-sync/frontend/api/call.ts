import { NOT_STARTED, ReportedError, type Api, type ApiError } from '@numen/plugin-sdk'
import { getErrorText } from '../lib/t'

/** The backend service id of Numen Sync. */
export const SERVICE = 'md.numen.sync'

export type Empty = Record<string, never>

/** The code of a call the host refused: the device has no identity, so the backend does not run. */
export const REQUIREMENT_UNMET = 'requirement_unmet'

/**
 * What a read answers where the backend does not run: the device has no identity, or nothing has started the backend
 * because the person has not chosen Numen Sync on this device. Any other failure is thrown as toError makes it. A read
 * whose startsPlugin is true starts the backend.
 */
export interface ReadAnswers<Res> {
  readonly ifNoIdentity: Res
  readonly ifNotStarted: Res
  readonly toError: (failure: ApiError) => Error
  readonly startsPlugin?: boolean
}

/**
 * Calls a method that reads, without starting the backend unless `answers.startsPlugin` is true: a backend that does not
 * run gives the answer of `answers` for its reason, and any other failure is thrown as `answers.toError` makes it.
 */
export async function read<Req, Res>(
  api: Api,
  method: string,
  request: Req,
  answers: ReadAnswers<Res>,
): Promise<Res> {
  const result = await api.call<Req, Res>(method, request, {
    startsPlugin: answers.startsPlugin ?? false,
  })
  if (result.ok) return result.value
  if (result.error.code === REQUIREMENT_UNMET) return answers.ifNoIdentity
  if (result.error.code === NOT_STARTED) return answers.ifNotStarted
  throw answers.toError(result.error)
}

/** Calls a method of the plugin's backend and throws the sentence and the code of a failure as a ReportedError. */
export async function call<Req, Res>(api: Api, method: string, request: Req): Promise<Res> {
  const result = await api.call<Req, Res>(method, request)
  if (!result.ok) {
    throw Object.assign(new ReportedError(getErrorText(result.error)), { code: result.error.code })
  }
  return result.value
}
