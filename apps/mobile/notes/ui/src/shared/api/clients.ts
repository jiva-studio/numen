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
  createRemoteVaultRpc,
  createSearchRpc,
  createSettingsRpc,
  createTextRpc,
  createVaultRpc,
  createVaultsRpc,
  createVectorRecipeRpc,
  type Transport,
} from '@numen/core-client'
import { NumenCore } from './numenCore'
import { createPluginCaller, type PluginCaller } from './pluginService'

/** The clients of the vaults: the one shown, the list of them, and the remote ones. */
function createVaultClients(transport: Transport) {
  return {
    vault: createVaultRpc(transport),
    vaults: createVaultsRpc(transport),
    remoteVaults: createRemoteVaultRpc(transport),
  }
}

/** The clients of the agent: the connection calls that ask it, and the history its runs are undone through. */
function createAgentClients(transport: Transport) {
  return {
    connectionCalls: createConnectionCallRpc(transport),
    history: createHistoryRpc(transport),
  }
}

/** The generated RPC clients bound once to the core transport. */
export function createMobileClients(transport: Transport) {
  return {
    notes: createNoteRpc(transport),
    files: createFileRpc(transport),
    identity: createIdentityRpc(transport),
    search: createSearchRpc(transport),
    ...createVaultClients(transport),
    ...createAgentClients(transport),
  }
}

export type MobileClients = ReturnType<typeof createMobileClients>

/** The clients used to create and read the text of a file. */
export function createFileTextClients(transport: Transport) {
  return { commands: createCommandRpc(transport), texts: createTextRpc(transport) }
}

export type FileTextClients = ReturnType<typeof createFileTextClients>

/** The generated RPC clients of the settings and of the vector recipes, bound to the core transport. */
export function createSettingsClients(transport: Transport) {
  return {
    settings: createSettingsRpc(transport),
    vectorRecipes: createVectorRecipeRpc(transport),
  }
}

export type SettingsClients = ReturnType<typeof createSettingsClients>

/**
 * Starts the core through the native plugin and returns the loopback transport for its port and the caller of the
 * services of its plugins and the service name of the Sync plugin.
 */
export async function startCore(): Promise<{
  readonly port: number
  readonly dir: string
  readonly transport: Transport
  readonly plugins: PluginCaller
  readonly syncService: string
}> {
  const { port, dir, token, syncService } = await NumenCore.start()
  const origin = `http://127.0.0.1:${port}`
  return {
    port,
    dir,
    transport: createBearerTransport(origin, token),
    plugins: createPluginCaller(origin, token),
    syncService,
  }
}
