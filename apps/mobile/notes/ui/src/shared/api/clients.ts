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
  createPluginHealthRpc,
  createRemoteVaultRpc,
  createSearchRpc,
  createSettingsRpc,
  createThemeRpc,
  createTextRpc,
  createVaultRpc,
  createVaultsRpc,
  createVectorRecipeRpc,
  createWindowRpc,
  type Transport,
} from '@numen/core-client'
import type coreCalls from './coreCalls.json'
import { NumenCore } from './numenCore'
import { createPluginCaller, type PluginCaller } from './pluginService'
import { createStreamFetch } from './streamFetch'

type CoreCalls = typeof coreCalls

/** The client `create` makes for a service, with only the calls the core of the phone serves to the page. */
type Served<
  Service extends keyof CoreCalls,
  Create extends (transport: Transport) => unknown,
> = Pick<
  ReturnType<Create>,
  keyof ReturnType<Create> & Uncapitalize<keyof CoreCalls[Service] & string>
>

type ConnectionCalls = Served<'numen.v1.ConnectionCallService', typeof createConnectionCallRpc>

export interface MobileClients {
  readonly notes: Served<'numen.v1.NoteService', typeof createNoteRpc>
  readonly connectionCalls: ConnectionCalls
  readonly files: Served<'numen.v1.FileService', typeof createFileRpc>
  readonly identity: Served<'numen.v1.IdentityService', typeof createIdentityRpc>
  readonly vault: Served<'numen.v1.VaultService', typeof createVaultRpc>
  readonly vaults: Served<'numen.v1.VaultsService', typeof createVaultsRpc>
  readonly remoteVaults: Served<'numen.v1.RemoteVaultService', typeof createRemoteVaultRpc>
  readonly search: Served<'numen.v1.SearchService', typeof createSearchRpc>
}

/** The generated RPC clients bound once to the core transport. */
export function createMobileClients(transport: Transport): MobileClients {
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

export interface FileTextClients {
  readonly commands: Served<'numen.v1.CommandService', typeof createCommandRpc>
  readonly texts: Served<'numen.v1.TextService', typeof createTextRpc>
  readonly tasks: Served<'numen.v1.WindowService', typeof createWindowRpc>
}

/** The clients used to create and read the text of a file. */
export function createFileTextClients(transport: Transport): FileTextClients {
  return {
    commands: createCommandRpc(transport),
    texts: createTextRpc(transport),
    tasks: createWindowRpc(transport),
  }
}

export interface AgentClients {
  readonly connectionCalls: ConnectionCalls
  readonly history: Served<'numen.v1.HistoryService', typeof createHistoryRpc>
}

/** The clients of the agent: the connection calls that ask it, and the history its runs are undone through. */
export function createAgentClients(transport: Transport): AgentClients {
  return {
    connectionCalls: createConnectionCallRpc(transport),
    history: createHistoryRpc(transport),
  }
}

export interface SettingsClients {
  readonly settings: Served<'numen.v1.SettingsService', typeof createSettingsRpc>
  readonly pluginData: Served<'numen.v1.PluginDataService', typeof createPluginDataRpc>
  readonly vectorRecipes: Served<'numen.v1.VectorRecipeService', typeof createVectorRecipeRpc>
}

/** The generated RPC clients of the settings and of the vector recipes, bound to the core transport. */
export function createSettingsClients(transport: Transport): SettingsClients {
  return {
    settings: createSettingsRpc(transport),
    pluginData: createPluginDataRpc(transport),
    vectorRecipes: createVectorRecipeRpc(transport),
  }
}

export type ThemeClients = Served<'numen.v1.ThemeService', typeof createThemeRpc>

/** The client of the themes, bound to the core transport. */
export const createThemeClients = (transport: Transport): ThemeClients => createThemeRpc(transport)

/** The client of the health items of the plugins, bound to the core transport. */
export const createHealthClients = (
  transport: Transport,
): Served<'numen.v1.PluginHealthService', typeof createPluginHealthRpc> =>
  createPluginHealthRpc(transport)

const getOrigin = (port: number): string => `http://127.0.0.1:${port}`

/**
 * Starts the core through the native plugin and returns the loopback transport for its port and the caller of the
 * services of its plugins, the wire the plugin frontends call their backends over, the service names of the Sync,
 * the Account and the Compute plugins, the addresses of the terms and the privacy policy of Numen Account and of the
 * privacy policy of Numen Compute, the address of the page where a person manages their subscriptions in the store of the
 * phone, and the version of the app as the store shows it.
 */
export async function startCore(): Promise<{
  readonly port: number
  readonly dir: string
  readonly transport: Transport
  readonly plugins: PluginCaller
  readonly wire: { readonly origin: string; readonly token: string; readonly fetch: typeof fetch }
  readonly syncService: string
  readonly accountService: string
  readonly computeService: string
  readonly chatHistoryService: string
  readonly legal: {
    readonly terms: string
    readonly privacy: string
    readonly computePrivacy: string
  }
  readonly subscriptionsUrl: string
  readonly appVersion: string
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
    computePrivacyUrl,
    subscriptionsUrl,
    appVersion,
  } = await NumenCore.start()
  const origin = getOrigin(port)
  const coreFetch = createStreamFetch(origin, token)
  return {
    port,
    dir,
    transport: createBearerTransport(origin, token, coreFetch),
    plugins: createPluginCaller(origin, token, coreFetch),
    wire: { origin, token, fetch: coreFetch },
    syncService,
    accountService,
    computeService,
    chatHistoryService,
    legal: { terms: termsUrl, privacy: privacyUrl, computePrivacy: computePrivacyUrl },
    subscriptionsUrl,
    appVersion,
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
