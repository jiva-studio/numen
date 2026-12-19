import type { Api, ApiError } from '@numen/plugin-sdk'

/** The backend service id of Numen Account. */
export const SERVICE = 'md.numen.account'

/** The code of a call the host refused: the device has no identity, so the backend does not run. */
export const REQUIREMENT_UNMET = 'requirement_unmet'

/** What a read answers on a device with no identity, and how any other failure is thrown. */
export interface ReadAnswers<Res> {
  readonly ifNoIdentity: Res
  readonly toError: (failure: ApiError) => Error
}

/** Calls a method that reads: a device with no identity gives `answers.ifNoIdentity`, and any other failure is thrown as `answers.toError` makes it. */
export async function read<Req, Res>(
  api: Api,
  method: string,
  request: Req,
  answers: ReadAnswers<Res>,
): Promise<Res> {
  const result = await api.call<Req, Res>(method, request)
  if (result.ok) return result.value
  if (result.error.code === REQUIREMENT_UNMET) return answers.ifNoIdentity
  throw answers.toError(result.error)
}
