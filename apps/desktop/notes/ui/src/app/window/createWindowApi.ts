/**
 * The calls of the window to the core, made once from the transports the window is given and handed
 * to the parts that make them, grouped by what they reach: the vault, the window, the tabs, the
 * plugins and the configuration.
 */
import { createFrameRuntimeLoader, createRelations } from '@numen/plugin-host'
import { createConnectionApi } from '@/entities/connection'
import {
  createDownloadApi,
  createDownloads,
  createFileApi,
  createTextFileApi,
} from '@/entities/file'
import {
  createAccountApi,
  createBackupApi,
  createDevicesApi,
  createDeviceLinkApi,
  createIdentityChangesApi,
} from '@/entities/identity'
import { createKeyFileApi } from '@/entities/key-file'
import { createLicenseApi } from '@/entities/license'
import { createLinkApi, createNoteApi } from '@/entities/note'
import {
  createCatalogReader,
  createAuditReader,
  createReportReader,
  createReadmeReader,
  createDeclaredCommandsApi,
  createHealthApi,
  createLogHost,
  createPluginHostApi,
  createProcessHost,
} from '@/entities/plugin'
import { createSettingsApi } from '@/entities/settings'
import { createSavedTabsApi, createTabKindPluginFinder } from '@/entities/tab'
import {
  createRemoteVaults,
  createVaultListReader,
  createVaults,
  createVaultStateApi,
} from '@/entities/vault'
import {
  createFocusApi,
  createQuitApi,
  createShownVaultApi,
  createTaskApi,
} from '@/entities/window'
import { createSearchCore } from '@/features/command-palette'
import { createTabLinksApi } from '@/features/tab-linking'
import { createTabMoveApi } from '@/features/tab-move'
import { createVectorRecipesApi } from '@/features/vector-recipes'
import {
  createPluginHostClients,
  createSettingsClients,
  createVaultClients,
  createVaultListClients,
  createWorkspaceClients,
  type WindowTransports,
} from '@/shared/api/clients'
import { createTextSaver } from '@/features/plugin-host'
import { createMessageRecorder } from '@/shared/api/messageRecorder'

export function createWindowApi(transports: WindowTransports) {
  const { transport } = transports
  const vaultClients = createVaultClients(transport)
  const vaultListClients = createVaultListClients(transport)
  const workspaceClients = createWorkspaceClients(transports)
  const settingsClients = createSettingsClients(transport)
  const pluginClients = createPluginHostClients(transport)
  const linkApi = createLinkApi(vaultClients.notes)
  const vaults = createVaults(vaultListClients.vaultsService, vaultListClients.fileDialog)
  const windowVaultApi = createShownVaultApi(workspaceClients.windowService)
  const file = createFileApi(vaultClients.files)
  const download = createDownloadApi(vaultClients.files)
  const texts = createTextFileApi(vaultClients.files)
  return {
    vault: {
      note: createNoteApi(vaultClients.notes),
      links: linkApi,
      relations: createRelations(vaultClients.notes, linkApi.resolveLinks),
      file: { ...file, ...download, ...texts },
      downloads: createDownloads(download),
      vaults,
      remoteVaults: createRemoteVaults(vaultListClients.remoteVaults),
      vaultState: createVaultStateApi(vaultClients.vault),
      search: createSearchCore(vaultClients.search),
      listVaults: createVaultListReader({ vaults, getShownVault: windowVaultApi.getShownVault }),
    },
    window: {
      saveText: createTextSaver(vaultListClients.fileDialog),
      recordMessage: createMessageRecorder(workspaceClients.logClient),
      focus: createFocusApi(workspaceClients.workspace),
      quit: createQuitApi(workspaceClients.windowService),
      shownVault: windowVaultApi,
      tasks: createTaskApi(workspaceClients.windowService),
      frameRuntime: createFrameRuntimeLoader(),
    },
    tabs: {
      savedTabs: createSavedTabsApi(workspaceClients.workspace),
      tabLinks: createTabLinksApi(workspaceClients),
      tabMove: createTabMoveApi(workspaceClients.workspace),
    },
    plugins: {
      declaredCommands: createDeclaredCommandsApi(
        pluginClients.pluginCommands,
        pluginClients.contributions,
        pluginClients.textVersions,
      ),
      pluginHost: createPluginHostApi({
        texts: vaultClients.texts,
        search: vaultClients.search,
        connectionCalls: pluginClients.connectionCalls,
      }),
      health: createHealthApi(pluginClients.pluginHealth),
      processes: createProcessHost(pluginClients.pluginProcessService),
      logs: createLogHost(workspaceClients.logService),
      listCatalog: createCatalogReader(pluginClients.pluginCatalog),
      readReadme: createReadmeReader(pluginClients.pluginCatalog),
      readAudits: createAuditReader(pluginClients.pluginCatalog),
      readReport: createReportReader(pluginClients.pluginCatalog),
      findTabKindPlugin: createTabKindPluginFinder(pluginClients.pluginCatalog),
    },
    configuration: {
      connection: createConnectionApi(settingsClients.connections),
      license: createLicenseApi(settingsClients.licenses),
      keyFile: createKeyFileApi(settingsClients.keyFile),
      vectorRecipes: createVectorRecipesApi(settingsClients.vectorRecipes),
      identity: {
        account: createAccountApi(settingsClients.identity.account),
        link: createDeviceLinkApi(settingsClients.identity.link),
        devices: createDevicesApi(settingsClients.identity.devices),
        backup: createBackupApi(settingsClients.identity.backup),
        changes: createIdentityChangesApi(settingsClients.identity.account),
      },
      settings: createSettingsApi(
        settingsClients.settingsService,
        pluginClients.pluginProcessService,
        settingsClients.pluginData,
      ),
      themes: settingsClients.themes,
    },
  }
}

/** Every call of the window to the core. */
export type WindowApi = ReturnType<typeof createWindowApi>
