/**
 * The client of the JSON methods a plugin's backend serves.
 *
 * A method is a POST of JSON to `/<service>/<method>` on the wire of the window, which forwards it
 * to the plugin that declares the service in its manifest. A stream is a method answered as
 * Server-Sent Events.
 */
import { getOrigin, getWireFetch, getWireHeaders } from './transport'
import { asFailure, asValue, getMessage, type Result } from '@numen/result'
import { parseEvents } from './stream'
import { BUSY_RETRY_DELAY_MS, MAX_BUSY_RETRIES } from './busy'

/**
 * Why a method failed: a code such as `not_found` and the message of the backend, which is a key of
 * the plugin's locale files with the values of its placeholders, or a technical text that is not shown.
 */
export interface ApiError {
  readonly code: string
  readonly message: string
  readonly params?: Readonly<Record<string, string>>
}

/** The text for each code; any other code is an internal error. */
const CODE_TEXTS: Readonly<Record<string, Parameters<typeof getMessage>[0]>> = {
  invalid_argument: 'invalidRequest',
  not_found: 'notFound',
  failed_precondition: 'notPossibleNow',
  unavailable: 'busy',
  not_started: 'serviceUnavailable',
  not_served: 'serviceUnavailable',
  requirement_unmet: 'serviceUnavailable',
}

/**
 * Creates what gives the sentence of a failed method: a message that is a key of the locale file is translated, and
 * any other gives the text of the code. An empty message gives an empty sentence.
 */
export const createErrorText =
  <Key extends string>(
    t: (key: Key, params?: Record<string, string>) => string,
    english: Readonly<Record<Key, string>>,
  ) =>
  (error: Pick<ApiError, 'message' | 'params'> & Partial<Pick<ApiError, 'code'>>): string => {
    if (Object.hasOwn(english, error.message)) return t(error.message as Key, error.params)
    return error.message && getMessage(CODE_TEXTS[error.code ?? ''] ?? 'internalError')
  }

/** The code of a failure that never reached the method: the network or the host answered. */
export const UNAVAILABLE = 'unavailable'

/** The code of a call made with `startsPlugin: false` while the backend does not run. */
export const NOT_STARTED = 'not_started'

/** The code of a call to a service no enabled plugin serves. */
export const NOT_SERVED = 'not_served'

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

/**
 * The options of one call. A call whose startsPlugin is false, where it is true when absent, reaches a backend that
 * runs, is starting or is kept, and else fails at once with NOT_STARTED. A call whose isKeptAlive is true completes
 * after the page unloads.
 */
interface ApiCallOptions {
  readonly signal?: AbortSignal
  readonly startsPlugin?: boolean
  readonly isKeptAlive?: boolean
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

const createUnavailableError = (error: unknown): ApiError => ({
  code: UNAVAILABLE,
  message: error instanceof Error ? error.message : String(error),
})

const getStreamFailure = (error: unknown, signal?: AbortSignal): ApiError | null =>
  signal?.aborted ? null : createUnavailableError(error)

const createApiError = (code: string, message: string, params: ApiError['params']): ApiError =>
  params ? { code, message, params } : { code, message }

const parseErrorEvent = (data: string): ApiError => {
  const failure = JSON.parse(data) as Partial<ApiError> | null
  if (failure && typeof failure.code === 'string' && typeof failure.message === 'string') {
    return createApiError(failure.code, failure.message, failure.params)
  }
  return { code: UNAVAILABLE, message: 'Invalid error event' }
}

const createStatusError = (status: number): ApiError => ({
  code: status === 404 ? NOT_SERVED : UNAVAILABLE,
  message: `HTTP ${status}`,
})

const readFailure = async (response: Response): Promise<ApiError> => {
  try {
    const body = (await response.json()) as Partial<ApiError> | null
    if (body && typeof body.code === 'string' && typeof body.message === 'string') {
      return createApiError(body.code, body.message, body.params)
    }
  } catch {
    return createStatusError(response.status)
  }
  return createStatusError(response.status)
}

const createRequest = <Req>(
  request: Req | undefined,
  options: ApiCallOptions,
  accept: string,
): RequestInit => ({
  method: 'POST',
  headers: {
    ...getWireHeaders(),
    'Content-Type': 'application/json',
    Accept: accept,
    ...(options.startsPlugin === false ? { [START_PLUGIN_HEADER]: START_PLUGIN_NEVER } : {}),
  },
  body: JSON.stringify(request ?? {}),
  signal: options.signal ?? null,
  keepalive: options.isKeptAlive === true,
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
    (options.fetch ?? getWireFetch())(url, init)

  const callOnce = async <Req, Res>(
    method: string,
    request: Req,
    callOptions: ApiCallOptions,
  ): Promise<Attempt<Res>> => {
    let response: Response
    try {
      response = await send(getUrl(method), createRequest(request, callOptions, 'application/json'))
    } catch (error) {
      return { result: asFailure(createUnavailableError(error)), isBusy: false }
    }
    if (!response.ok) {
      const failure = await readFailure(response)
      return { result: asFailure(failure), isBusy: failure.code === UNAVAILABLE }
    }
    try {
      return { result: asValue((await response.json()) as Res), isBusy: false }
    } catch (error) {
      return { result: asFailure(createUnavailableError(error)), isBusy: false }
    }
  }

  const openStream = async <Req>(
    method: string,
    request: Req,
    callOptions: ApiCallOptions,
  ): Promise<Result<NonNullable<Response['body']>, ApiError | null>> => {
    let response: Response
    try {
      response = await send(
        getUrl(method),
        createRequest(request, callOptions, 'text/event-stream'),
      )
    } catch (error) {
      return asFailure(getStreamFailure(error, callOptions.signal))
    }
    if (!response.ok || !response.body) {
      const failure = await readFailure(response)
      return asFailure(callOptions.signal?.aborted ? null : failure)
    }
    return asValue(response.body)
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
      const opened = await openStream(method, request, callOptions)
      if (!opened.ok) return opened.error

      try {
        for await (const event of readEvents(opened.value)) {
          if (event.name === 'end') return null
          if (event.name === 'error') return parseErrorEvent(event.data)
          yield JSON.parse(event.data) as Res
        }
      } catch (error) {
        return getStreamFailure(error, callOptions.signal)
      }
      return null
    },
  }
}
