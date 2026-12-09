/**
 * The client of the JSON methods a plugin's backend serves.
 *
 * A method is a POST of JSON to `/<service>/<method>`; the window forwards it to the plugin that
 * declares the service in its manifest. A stream is a method answered as Server-Sent Events.
 */
import { getOrigin } from './transport'
import { asFailure, asValue, type Result } from '@numen/result'
import { parseEvents } from './stream'
import { BUSY_RETRY_DELAY_MS, MAX_BUSY_RETRIES } from './busy'

/** Why a method failed: a code such as `not_found` and the text the backend gave. */
export interface ApiError {
  readonly code: string
  readonly message: string
}

/** The code of a failure that never reached the method: the network or the host answered. */
export const UNAVAILABLE = 'unavailable'

/** The code of a call made with `startsPlugin: false` while the backend does not run. */
export const NOT_STARTED = 'not_started'

/** The header, and its value, of a call that must not start the backend. */
const START_PLUGIN_HEADER = 'Numen-Start-Plugin'
const START_PLUGIN_NEVER = 'never'

const waitFor = (ms: number): Promise<void> => new Promise((resolve) => setTimeout(resolve, ms))

interface Attempt<Res> {
  readonly result: Result<Res, ApiError>
  readonly isBusy: boolean
}

interface ApiOptions {
  readonly origin?: string
  readonly fetch?: typeof fetch
  readonly wait?: (ms: number) => Promise<void>
}

interface ApiCallOptions {
  readonly signal?: AbortSignal
  /**
   * Whether the call starts the backend where it does not run; true where absent. A call with false
   * reaches a backend that runs, is starting or is kept, and else fails at once with NOT_STARTED.
   */
  readonly startsPlugin?: boolean
}

export interface Api {
  /**
   * Calls a method and returns its response or its failure. A method whose answer is `unavailable`
   * is asked again up to three times, a second apart, before the failure is returned; a request
   * that did not reach an answer is not repeated.
   */
  call<Req, Res>(
    method: string,
    request: Req,
    options?: ApiCallOptions,
  ): Promise<Result<Res, ApiError>>
  /**
   * Calls a stream method and yields each response as it arrives. The generator
   * ends with the stream, or returns the failure that ended it.
   */
  stream<Req, Res>(
    method: string,
    request: Req,
    options?: ApiCallOptions,
  ): AsyncGenerator<Res, ApiError | null>
}

const readFailure = async (response: Response): Promise<ApiError> => {
  try {
    const body = (await response.json()) as Partial<ApiError>
    if (typeof body.code === 'string' && typeof body.message === 'string') {
      return { code: body.code, message: body.message }
    }
  } catch {
    return { code: UNAVAILABLE, message: `HTTP ${response.status}` }
  }
  return { code: UNAVAILABLE, message: `HTTP ${response.status}` }
}

const createRequest = <Req>(
  request: Req | undefined,
  options: ApiCallOptions,
  accept: string,
): RequestInit => ({
  method: 'POST',
  headers: {
    'Content-Type': 'application/json',
    Accept: accept,
    ...(options.startsPlugin === false ? { [START_PLUGIN_HEADER]: START_PLUGIN_NEVER } : {}),
  },
  body: JSON.stringify(request ?? {}),
  signal: options.signal ?? null,
})

async function* readEvents(
  body: NonNullable<Response['body']>,
): AsyncGenerator<{ name: string; data: string }> {
  const reader = body.pipeThrough(new TextDecoderStream()).getReader()
  let pending = ''
  try {
    for (;;) {
      const chunk = await reader.read()
      if (chunk.done) return
      const parsed = parseEvents(pending + chunk.value)
      pending = parsed.rest
      yield* parsed.events
    }
  } finally {
    await reader.cancel().catch(() => undefined)
  }
}

/** Creates the client of the methods the service serves. */
export const createApi = (service: string, options: ApiOptions = {}): Api => {
  const getUrl = (method: string): string => `${options.origin ?? getOrigin()}/${service}/${method}`
  const send = (url: string, init: RequestInit): Promise<Response> =>
    (options.fetch ?? fetch)(url, init)

  const callOnce = async <Req, Res>(
    method: string,
    request: Req,
    callOptions: ApiCallOptions,
  ): Promise<Attempt<Res>> => {
    let response: Response
    try {
      response = await send(
        getUrl(method),
        createRequest(request, callOptions, 'application/json'),
      )
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error)
      return { result: asFailure({ code: UNAVAILABLE, message }), isBusy: false }
    }
    if (!response.ok) {
      const failure = await readFailure(response)
      return { result: asFailure(failure), isBusy: failure.code === UNAVAILABLE }
    }
    return { result: asValue((await response.json()) as Res), isBusy: false }
  }

  return {
    async call<Req, Res>(method: string, request: Req, callOptions: ApiCallOptions = {}) {
      for (let attempt = 0; ; attempt++) {
        const { result, isBusy } = await callOnce<Req, Res>(method, request, callOptions)
        if (!isBusy || attempt >= MAX_BUSY_RETRIES || callOptions.signal?.aborted) return result
        await (options.wait ?? waitFor)(BUSY_RETRY_DELAY_MS)
        if (callOptions.signal?.aborted) return result
      }
    },

    async *stream<Req, Res>(method: string, request: Req, callOptions: ApiCallOptions = {}) {
      let response: Response
      try {
        response = await send(
          getUrl(method),
          createRequest(request, callOptions, 'text/event-stream'),
        )
      } catch (error) {
        return {
          code: UNAVAILABLE,
          message: error instanceof Error ? error.message : String(error),
        }
      }
      if (!response.ok || !response.body) return await readFailure(response)

      for await (const event of readEvents(response.body)) {
        if (event.name === 'end') return null
        if (event.name === 'error') return JSON.parse(event.data) as ApiError
        yield JSON.parse(event.data) as Res
      }
      return null
    },
  }
}
