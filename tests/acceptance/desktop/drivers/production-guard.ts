/**
 * Keeps the scenarios off the public servers of Numen. Every plugin setting whose default names one of those servers names a closed port of
 * this machine instead, and a sync scenario names its own stack over it. The application reaches outside the machine only through the proxy
 * of its server, which refuses every address outside; the proxy and the window record each request to a public server, and the scenario
 * fails on it.
 */

/** A port of this machine nothing listens on: a plugin that asks it gets no answer, as it gets none offline. */
export const CLOSED_ADDRESS = 'http://127.0.0.1:9'

/** The settings of the plugins whose defaults name a public server of Numen, each set to the closed port. */
export const PINNED_SERVERS: Readonly<Record<string, Readonly<Record<string, string>>>> = {
  'md.numen.account': { server: CLOSED_ADDRESS },
  'md.numen.compute': { server: CLOSED_ADDRESS, signInServer: CLOSED_ADDRESS },
  'md.numen.sync': { server: CLOSED_ADDRESS, signInServer: CLOSED_ADDRESS },
}

/** The settings of each plugin of PINNED_SERVERS: the closed port, under the settings the scenario names. */
export const getPinnedServers = (
  named: Readonly<Record<string, Readonly<Record<string, string | number | boolean>>>>,
): Record<string, Record<string, string | number | boolean>> =>
  Object.fromEntries(Object.entries(PINNED_SERVERS).map(([plugin, servers]) => [plugin, { ...servers, ...named[plugin] }]))

const PUBLIC_DOMAIN = 'numen.md'

const requests: string[] = []

/** Whether the host, with or without a port, is a public server of Numen. */
export const isPublicHost = (host: string): boolean => {
  const name = host
    .replace(/:\d+$/, '')
    .replace(/^\[|\]$/g, '')
    .replace(/\.$/, '')
    .toLowerCase()
  return name === PUBLIC_DOMAIN || name.endsWith(`.${PUBLIC_DOMAIN}`)
}

/** Records the request when its host is a public server of Numen; returns whether it did. */
export const recordRequest = (host: string, address: string): boolean => {
  if (!isPublicHost(host)) return false
  requests.push(address)
  return true
}

/** The requests to the public servers since the last call, which this call forgets. */
export const takePublicRequests = (): string[] => requests.splice(0)

/** Fails when the scenario sent any request to a public server of Numen. */
export const expectNoPublicRequests = (): void => {
  const sent = takePublicRequests()
  if (sent.length > 0) {
    throw new Error(`the scenario reached the public servers of Numen, which a scenario never does; pin the setting to a stand-in:\n${[...new Set(sent)].join('\n')}`)
  }
}
