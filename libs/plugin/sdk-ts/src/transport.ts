/**
 * The wire every client in a window talks over.
 *
 * Where the application serves the page and answers its requests, requests go to the origin the
 * page was served from. A window whose page is served apart from the core, as on the phone, names
 * the core's address and credential with setWire before it starts the plugins.
 */
import type { Interceptor } from '@connectrpc/connect'
import { createConnectTransport } from '@connectrpc/connect-web'

/**
 * Where the clients of a window send their requests, the bearer credential they carry and, where
 * the window answers them itself, the fetch they go through.
 */
export interface Wire {
  readonly origin: string
  readonly token?: string
  readonly fetch?: typeof fetch
}

let wire: Wire | null = null

/** Sends every request of the window's clients to `next`; null goes back to the origin of the page. */
export const setWire = (next: Wire | null): void => {
  wire = next
}

/** The origin the requests go to, or empty where there is no window to ask. */
export const getOrigin = (): string =>
  wire?.origin ?? (typeof window === 'undefined' ? '' : window.location.origin)

/** The fetch the requests go through: the wire's, or the global one. */
export const getWireFetch = (): typeof fetch => wire?.fetch ?? globalThis.fetch.bind(globalThis)

/** The headers that carry the credential of the wire, if it has one. */
export const getWireHeaders = (): Readonly<Record<string, string>> =>
  wire?.token ? { Authorization: `Bearer ${wire.token}` } : {}

const addWireHeaders: Interceptor = (next) => (request) => {
  for (const [name, value] of Object.entries(getWireHeaders())) request.header.set(name, value)
  return next(request)
}

/** A transport to the origin the requests go to, made at the call, not when the module loads. */
export const createTransport = () =>
  createConnectTransport({
    baseUrl: getOrigin(),
    fetch: getWireFetch(),
    interceptors: [addWireHeaders],
  })
