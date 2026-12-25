/**
 * Reaching the core the application carries and binding the generated RPC clients once over its
 * transport.
 */
import {
  createBearerTransport,
  createCommandRpc,
  createConnectionCallRpc,
  createFileRpc,
  createHistoryRpc,
  createIdentityRpc,
  createNoteRpc,
  createPluginDataRpc,
  createRemoteVaultRpc,
  createSearchRpc,
  createSettingsRpc,
  createThemeRpc,
  createTextRpc,
  createVaultRpc,
  createVaultsRpc,
  createVectorRecipeRpc,
  type Transport,
} from '@numen/core-client'
import { NumenCore } from './numenCore'
import { createPluginCaller, type PluginCaller } from './pluginService'

/** The generated RPC clients bound once to the core transport. */
export function createMobileClients(transport: Transport) {
  return {
    notes: createNoteRpc(transport),
    connectionCalls: createConnectionCallRpc(transport),
    files: createFileRpc(transport),
    identity: createIdentityRpc(transport),
    vault: createVaultRpc(transport),
    vaults: createVaultsRpc(transport),
    remoteVaults: createRemoteVaultRpc(transport),
    search: createSearchRpc(transport),
  }
}

export type MobileClients = ReturnType<typeof createMobileClients>

/** The clients used to create and read the text of a file. */
export function createFileTextClients(transport: Transport) {
  return { commands: createCommandRpc(transport), texts: createTextRpc(transport) }
}

export type FileTextClients = ReturnType<typeof createFileTextClients>

/** The clients of the agent: the connection calls that ask it, and the history its runs are undone through. */
export function createAgentClients(transport: Transport) {
  return {
    connectionCalls: createConnectionCallRpc(transport),
    history: createHistoryRpc(transport),
  }
}

export type AgentClients = ReturnType<typeof createAgentClients>

/** The generated RPC clients of the settings and of the vector recipes, bound to the core transport. */
export function createSettingsClients(transport: Transport) {
  return {
    settings: createSettingsRpc(transport),
    pluginData: createPluginDataRpc(transport),
    vectorRecipes: createVectorRecipeRpc(transport),
  }
}

export type SettingsClients = ReturnType<typeof createSettingsClients>

/** The client of the themes, bound to the core transport. */
export const createThemeClients = (transport: Transport) => createThemeRpc(transport)

export type ThemeClients = ReturnType<typeof createThemeClients>

const getOrigin = (port: number): string => `http://127.0.0.1:${port}`

/**
 * Starts the core through the native plugin and returns the loopback transport for its port and the caller of the
 * services of its plugins, the wire the plugin frontends call their backends over, the service names of the Sync,
 * the Account and the Compute plugins, the addresses of the terms and the privacy policy of Numen Account, and the
 * address of the page of Google Play where a person manages their subscriptions.
 */
export async function startCore(): Promise<{
  readonly port: number
  readonly dir: string
  readonly transport: Transport
  readonly plugins: PluginCaller
  readonly wire: { readonly origin: string; readonly token: string }
  readonly syncService: string
  readonly accountService: string
  readonly computeService: string
  readonly chatHistoryService: string
  readonly legal: { readonly terms: string; readonly privacy: string }
  readonly subscriptionsUrl: string
}> {
  const {
    port,
    dir,
    token,
    syncService,
    accountService,
    computeService,
    chatHistoryService,
    termsUrl,
    privacyUrl,
    subscriptionsUrl,
  } = await NumenCore.start()
  const origin = getOrigin(port)
  return {
    port,
    dir,
    transport: createBearerTransport(origin, token),
    plugins: createPluginCaller(origin, token),
    wire: { origin, token },
    syncService,
    accountService,
    computeService,
    chatHistoryService,
    legal: { terms: termsUrl, privacy: privacyUrl },
    subscriptionsUrl,
  }
}

/**
 * Asks the native plugin for the core again, which starts it anew when the phone unloaded its server, and returns
 * whether the core now answers at another address or with another token than `wire`.
 */
export async function hasCoreMoved(wire: { readonly origin: string; readonly token: string }): Promise<boolean> {
  const { port, token } = await NumenCore.start()
  return getOrigin(port) !== wire.origin || token !== wire.token
}
