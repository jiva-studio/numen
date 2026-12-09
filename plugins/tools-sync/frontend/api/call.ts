import { NOT_STARTED, ReportedError, type Api, type ApiError } from '@numen/plugin-sdk'

export type Empty = Record<string, never>

/** The code of a call the host refused: the device has no identity, so the backend does not run. */
export const REQUIREMENT_UNMET = 'requirement_unmet'

/**
 * What a read answers where the backend does not run: the device has no identity, or nothing has started the backend
 * because the person has not chosen Numen Sync on this device.
 */
export interface ReadAnswers<Res> {
  readonly ifNoIdentity: Res
  readonly ifNotStarted: Res
  /** Makes the error a failure of any other kind is thrown as. */
  readonly toError: (failure: ApiError) => Error
}

/**
 * Calls a method that reads without starting the backend: a backend that does not run gives the answer of `answers`
 * for its reason, and any other failure is thrown as `answers.toError` makes it.
 */
export async function read<Req, Res>(
  api: Api,
  method: string,
  request: Req,
  answers: ReadAnswers<Res>,
): Promise<Res> {
  const result = await api.call<Req, Res>(method, request, { startsPlugin: false })
  if (result.ok) return result.value
  if (result.error.code === REQUIREMENT_UNMET) return answers.ifNoIdentity
  if (result.error.code === NOT_STARTED) return answers.ifNotStarted
  throw answers.toError(result.error)
}

/** Calls a method of the plugin's backend and throws the message and the code of a failure as a ReportedError. */
export async function call<Req, Res>(api: Api, method: string, request: Req): Promise<Res> {
  const result = await api.call<Req, Res>(method, request)
  if (!result.ok) {
    throw Object.assign(new ReportedError(result.error.message), { code: result.error.code })
  }
  return result.value
}
