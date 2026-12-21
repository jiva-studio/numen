/**
 * The clients the window talks to the application through, made once from the transports the
 * window is given. Each request carries the tag of the part of the window that makes it, for the
 * list of running plugins.
 */
import {
  createCallerTransport,
  createCatalogRpc,
  createCommandRpc,
  createConnectionCallClient,
  createConnectionCallRpc,
  createConnectionClient,
  createContributionRpc,
  createFileRpc,
  createFileDialogRpc,
  createHistoryRpc,
  createIdentityClient,
  createIdentityRpc,
  createKeyFileClient,
  createKeyFileRpc,
  createLogClient,
  createLogRpc,
  createLicenseClient,
  createLicenseRpc,
  createNoteRpc,
  createPluginCatalog,
  createPluginDataRpc,
  createPluginHealthRpc,
  createPluginProcessRpc,
  createProviderConnectionRpc,
  createRemoteVaultRpc,
  createSearchRpc,
  createSettingsRpc,
  createTextRpc,
  createTextVersionRpc,
  createThemeClient,
  createThemeRpc,
  createVaultRpc,
  createVaultsRpc,
  createVectorRecipeClient,
  createVectorRecipeRpc,
  createWindowRpc,
  createWorkspaceRpc,
  type Transport,
} from '@numen/core-client'

/**
 * What the window sends its requests over. `keepalive` carries the requests that must complete
 * after the page unloads.
 */
export interface WindowTransports {
  readonly transport: Transport
  readonly keepalive: Transport
}

/** The clients of the vault the window shows. */
export const createVaultClients = (transport: Transport) => {
  const editor = createCallerTransport('editor', transport)
  return {
    vault: createVaultRpc(editor),
    files: createFileRpc(editor),
    notes: createNoteRpc(editor),
    texts: createTextRpc(editor),
    history: createHistoryRpc(editor),
    search: createSearchRpc(createCallerTransport('search', transport)),
  }
}

/** The clients of the vaults the window can open, and of the dialog that picks a file or a folder. */
export const createVaultListClients = (transport: Transport) => ({
  vaultsService: createVaultsRpc(transport),
  fileDialog: createFileDialogRpc(transport),
  remoteVaults: createRemoteVaultRpc(transport),
})

/** The clients of the workspace and of the window itself. */
export const createWorkspaceClients = ({ transport, keepalive }: WindowTransports) => ({
  workspace: createWorkspaceRpc(transport),
  keepaliveWorkspace: createWorkspaceRpc(keepalive),
  windowService: createWindowRpc(transport),
  logService: createLogRpc(transport),
  logClient: createLogClient(createLogRpc(transport)),
})

/** The clients of the settings, the connections, the licenses, the identity and the themes. */
export const createSettingsClients = (transport: Transport) => {
  const settings = createCallerTransport('settings', transport)
  return {
    settingsService: createSettingsRpc(settings),
    connections: createConnectionClient(createProviderConnectionRpc(settings)),
    licenses: createLicenseClient(createLicenseRpc(settings)),
    identity: createIdentityClient(createIdentityRpc(settings)),
    keyFile: createKeyFileClient(createKeyFileRpc(settings)),
    vectorRecipes: createVectorRecipeClient(createVectorRecipeRpc(settings)),
    pluginData: createPluginDataRpc(settings),
    themes: createThemeClient(createThemeRpc(transport)),
  }
}

/** The clients the window runs and lists the plugins through. */
export const createPluginHostClients = (transport: Transport) => {
  const plugins = createCallerTransport('plugins', transport)
  const commands = createCallerTransport('commands', transport)
  return {
    pluginCommands: createCommandRpc(commands),
    contributions: createContributionRpc(commands),
    textVersions: createTextVersionRpc(commands),
    pluginProcessService: createPluginProcessRpc(plugins),
    pluginHealth: createPluginHealthRpc(plugins),
    pluginCatalog: createPluginCatalog(createCatalogRpc(transport)),
    connectionCalls: createConnectionCallClient(createConnectionCallRpc(transport)),
  }
}

/** Every client of the window. */
export type WindowClients = ReturnType<typeof createVaultClients> &
  ReturnType<typeof createVaultListClients> &
  ReturnType<typeof createWorkspaceClients> &
  ReturnType<typeof createSettingsClients> &
  ReturnType<typeof createPluginHostClients>
