/**
 * The calls of the services of the plugins of the core. A call is a POST of JSON to `/<service>/<method>`, which the
 * core forwards to the plugin that declares the service; a stream is answered as Server-Sent Events.
 */
import { asFailure, asValue, type Result } from '@numen/result'
import { t } from '../lib/t'
import { logFailure } from './errors'

/**
 * Why a call of a plugin failed: a code such as `requirement_unmet` and the message the plugin gave, which is a key of
 * the plugin's locale files with the values of its placeholders, or a text.
 */
export interface PluginFailure {
  readonly code: string
  readonly message: string
  readonly params?: Readonly<Record<string, string>>
}

interface CallOptions {
  readonly startsPlugin?: boolean
  readonly isKeptAlive?: boolean
}

export interface PluginCaller {
  call<Req, Res>(
    service: string,
    method: string,
    request: Req,
    options?: CallOptions,
  ): Promise<Result<Res, PluginFailure>>
  /** Yields each event of the stream; returns the failure that ended it, or null for an end or an abort. */
  stream<Req, Res>(
    service: string,
    method: string,
    request: Req,
    signal: AbortSignal,
  ): AsyncGenerator<Res, PluginFailure | null>
}

/** The code of a call that reached no plugin: the core could not be reached or answered no failure of its own. */
const UNAVAILABLE = 'unavailable'

/** The header of a call that must not start the plugin, read by the core. */
const START_PLUGIN_HEADER = 'Numen-Start-Plugin'

interface ServerEvent {
  readonly name: string | undefined
  readonly data: string
}

const isPluginFailure = (value: unknown): value is PluginFailure =>
  typeof value === 'object' &&
  value !== null &&
  'code' in value &&
  'message' in value &&
  typeof value.code === 'string' &&
  typeof value.message === 'string'

const copyFailure = ({ code, message, params }: PluginFailure): PluginFailure => ({
  code,
  message,
  ...(params ? { params } : {}),
})

function getUnavailableFailure(error: unknown): PluginFailure {
  logFailure(error instanceof Error ? error.message : String(error))
  return { code: UNAVAILABLE, message: t('errors.notResponding') }
}

async function readFailure(response: Response): Promise<PluginFailure> {
  const body: unknown = await response.json().catch(() => undefined)
  return isPluginFailure(body)
    ? copyFailure(body)
    : getUnavailableFailure(`HTTP ${response.status}`)
}

function readFailureEvent(data: string): PluginFailure {
  const body: unknown = JSON.parse(data)
  return isPluginFailure(body) ? copyFailure(body) : getUnavailableFailure(data)
}

function readEvent(block: string): ServerEvent | undefined {
  let name: string | undefined
  const data: string[] = []
  for (const line of block.split('\n')) {
    if (line.startsWith('event:')) name = line.slice('event:'.length).trim()
    if (line.startsWith('data:')) data.push(line.slice('data:'.length).trimStart())
  }
  return data.length === 0 ? undefined : { name, data: data.join('\n') }
}

function* readBlockEvents(blocks: readonly string[]): Generator<ServerEvent> {
  for (const block of blocks) {
    const event = readEvent(block)
    if (event !== undefined) yield event
  }
}

async function* readEvents(body: ReadableStream<Uint8Array>): AsyncGenerator<ServerEvent> {
  const reader = body.getReader()
  const decoder = new TextDecoder()
  let pending = ''
  try {
    for (;;) {
      const chunk = await reader.read()
      if (chunk.done) return
      const blocks = (pending + decoder.decode(chunk.value, { stream: true })).split('\n\n')
      // Stryker disable next-line StringLiteral: split returns at least one part, so pop never falls back to the empty text
      pending = blocks.pop() ?? ''
      yield* readBlockEvents(blocks)
    }
  } finally {
    // A stream that failed or was aborted rejects the cancel; there is nothing left to release then.
    await reader.cancel().catch(() => undefined)
  }
}

export function createPluginCaller(
  baseUrl: string,
  token: string,
  fetcher?: typeof fetch,
): PluginCaller {
  const send = (
    target: { service: string; method: string; accept: string },
    request: unknown,
    options: CallOptions & { signal?: AbortSignal },
  ): Promise<Response> =>
    (fetcher ?? fetch)(`${baseUrl}/${target.service}/${target.method}`, {
      method: 'POST',
      headers: {
        Authorization: `Bearer ${token}`,
        'Content-Type': 'application/json',
        Accept: target.accept,
        ...(options.startsPlugin === false ? { [START_PLUGIN_HEADER]: 'never' } : {}),
      },
      body: JSON.stringify(request ?? {}),
      signal: options.signal ?? null,
      ...(options.isKeptAlive ? { keepalive: true } : {}),
    })

  return {
    async call<Req, Res>(service: string, method: string, request: Req, options: CallOptions = {}) {
      try {
        const response = await send(
          { service, method, accept: 'application/json' },
          request,
          options,
        )
        if (!response.ok) return asFailure(await readFailure(response))
        return asValue((await response.json()) as Res)
      } catch (error) {
        return asFailure(getUnavailableFailure(error))
      }
    },

    async *stream<Req, Res>(service: string, method: string, request: Req, signal: AbortSignal) {
      try {
        const response = await send({ service, method, accept: 'text/event-stream' }, request, {
          signal,
        })
        if (!response.ok || response.body === null) return await readFailure(response)
        for await (const event of readEvents(response.body)) {
          if (event.name === 'end') return null
          if (event.name === 'error') return readFailureEvent(event.data)
          yield JSON.parse(event.data) as Res
        }
        return null
      } catch (error) {
        return signal.aborted ? null : getUnavailableFailure(error)
      }
    },
  }
}
