/**
 * The settings tab: the installation it edits and the kind of tab that shows it.
 */
import { computed, type Component, type Ref } from 'vue'
import type { CommandsHost } from '@numen/plugin-host'
import type { createWindowAppearance } from '@/features/settings-commands'
import {
  createPluginRetry,
  type PluginInfo,
  type SettingEdit,
  type SettingsApi,
  type SettingsStore,
} from '@/entities/settings'
import type { ConnectionApi, ConnectionStore } from '@/entities/connection'
import {
  createIdentityStore,
  type AccountPlugin,
  type IdentityApi,
  type IdentityStore,
  type KitProof,
  type WordAnswer,
} from '@/entities/identity'
import { createKeyFileStore, type KeyFileApi, type KeyFileStore } from '@/entities/key-file'
import { createLicenseStore, type LicenseApi, type LicenseStore } from '@/entities/license'
import { countNotes, type FileApi } from '@/entities/file'
import {
  PLUGIN_FAILURE_WORDS,
  useCatalogEntries,
  type CatalogReader,
  type AuditReader,
  type ReportReader,
  type ReadmeReader,
  type PluginHealthItem,
} from '@/entities/plugin'
import { createInstallationSlotPlaces, createInstallationSlots } from './installationSlots'
import type { SlotGroupsReader, SlotPointReader } from './installationSlots'
import { runInBackground } from '@numen/ui'
import { formatError } from '@/shared/api/errors'
import { getIdentityViews, type InstallationSettings } from '@/features/plugin-settings'
import type { IdentityCalls } from '@/features/identity-settings'
import { useSettingsTabKind } from './useSettingsTabKind'
import type { Installation, InstallationPlugin } from '../types'
import type { MessageLog } from '@/shared/model/notices/messages'
import type { WindowTabs } from '@/entities/tab'
import type { VectorRecipesApi } from '@/features/vector-recipes'

/** The health items of the plugins, the commands their fixes run, and which plugins are on. */
interface HealthDeps {
  items: Readonly<Ref<readonly PluginHealthItem[]>>
  commands: Pick<CommandsHost, 'getIds' | 'run'>
  isPluginEnabled: (pluginId: string) => boolean
}

/** The calls of the core the settings tab makes. */
interface SettingsPageApi {
  readonly settings: Pick<
    SettingsApi,
    'choosePluginPath' | 'getPluginData' | 'deletePluginData' | 'retryPlugin'
  >
  readonly license: LicenseApi
  readonly identity: IdentityApi
  readonly keyFile: KeyFileApi
  readonly listFiles: FileApi['listFiles']
  readonly processes: InstallationPlugin['processes']
  readonly listCatalog: CatalogReader
  readonly readReadme: ReadmeReader
  readonly readAudits: AuditReader
  readonly readReport: ReportReader
  readonly listRowOptions: ConnectionApi['listRowOptions']
  readonly vectorRecipes: VectorRecipesApi
}

/** What the settings tab reads of the plugins: the views they draw in it, the slots, and their health. */
interface SettingsPagePlugins {
  readonly getSettingsViews: InstallationPlugin['getSettingsViews']
  readonly getSlotGroups?: SlotGroupsReader
  readonly getSlotPoint?: SlotPointReader | undefined
  readonly health: HealthDeps
}

export interface SettingsPageDeps {
  api: SettingsPageApi
  rest: SettingsStore
  connections: ConnectionStore
  appearance: ReturnType<typeof createWindowAppearance>
  log: MessageLog
  windowTabs: WindowTabs
  getPlatform: InstallationSettings['getPlatform']
  plugins: SettingsPagePlugins
}

interface InstallationSettingsDeps {
  appearance: ReturnType<typeof createWindowAppearance>
  rest: SettingsStore
  getPlatform: InstallationSettings['getPlatform']
  reportError: (error: unknown) => void
}

interface InstallationPluginDeps {
  api: Pick<SettingsPageApi, 'settings' | 'readReadme' | 'readAudits' | 'readReport' | 'processes'>
  rest: SettingsStore
  retry: ReturnType<typeof createPluginRetry>
  getSettingsViews: InstallationPlugin['getSettingsViews']
  getSlotGroups?: SlotGroupsReader
  getSlotPoint?: SlotPointReader | undefined
  catalogEntries: NonNullable<InstallationPlugin['catalog']>
  reportError: (error: unknown) => void
  health: HealthDeps
}

interface SettingsTabConfigDeps {
  settings: InstallationSettingsDeps
  plugin: InstallationPluginDeps
  connections: ConnectionStore
  licenses: LicenseStore
  identity: IdentityStore
  keyFile: KeyFileStore
  api: Pick<SettingsPageApi, 'listFiles' | 'listRowOptions' | 'vectorRecipes'>
}

function createInstallationSettings(deps: InstallationSettingsDeps) {
  const { appearance, rest, getPlatform, reportError } = deps
  /** The window follows a write of a setting of the shell: it reads and applies the appearance. */
  const followShell = async (content: readonly SettingEdit[]): Promise<void> => {
    if (!content.some((one) => one.at[0] === 'app')) return
    await appearance.reload()
  }
  return {
    getSetting: (targetPath: readonly string[]) => rest.read.getSetting(targetPath),
    getConfirmedSetting: (targetPath: readonly string[]) =>
      rest.read.getCommittedSetting(targetPath),
    isPending: (targetPath: readonly string[]) => rest.read.isPending(targetPath),
    isRequested: (targetPath: readonly string[]) => rest.read.isRequested(targetPath),
    write: (content: readonly SettingEdit[]) => {
      const promise = rest.write.writeSettings(content)
      runInBackground(
        promise.then(() => followShell(content)),
        reportError,
      )
      return promise
    },
    app: rest.state.app,
    file: rest.state.path,
    getPlatform,
  }
}

function createInstallationPluginFiles(
  settings: SettingsPageApi['settings'],
  readReadme: ReadmeReader,
) {
  return {
    getPluginData: (pluginId: string) => settings.getPluginData(pluginId),
    deletePluginData: async (pluginId: string): Promise<string> => {
      try {
        await settings.deletePluginData(pluginId)
        return ''
      } catch (caughtError) {
        return formatError(caughtError)
      }
    },
    getReadme: readReadme,
  }
}

function createInstallationHealth(
  { items, commands, isPluginEnabled }: HealthDeps,
  reportError: (error: unknown) => void,
) {
  return {
    items,
    isPluginEnabled,
    canRunCommand: (command: string) => commands.getIds().includes(command),
    runCommand: (command: string, values: Readonly<Record<string, string>>) =>
      runInBackground(commands.run(command, undefined, undefined, values), reportError),
  }
}

function createInstallationPluginViews(
  deps: Pick<InstallationPluginDeps, 'rest' | 'getSettingsViews'>,
) {
  const { rest, getSettingsViews } = deps
  return {
    getSettingsViews,
    getIdentityViews: () => getIdentityViews(rest.state.plugins.value, getSettingsViews),
  }
}

function createInstallationDeclared(deps: Pick<InstallationPluginDeps, 'rest'>) {
  const { app, appGroups, plugins } = deps.rest.state
  return { app, appGroups, plugins }
}

function createInstallationPlugin(
  deps: Omit<
    InstallationPluginDeps,
    'getSettingsViews' | 'getSlotGroups' | 'getSlotPoint' | 'catalogEntries'
  >,
) {
  const { api, rest, retry, reportError } = deps
  const { settings, readReadme } = api
  return {
    health: createInstallationHealth(deps.health, reportError),
    retryPlugin: (pluginId: string) => retry.retryPlugin(pluginId),
    choosePath: async (pluginId: string, key: string): Promise<string> => {
      try {
        const answer = await settings.choosePluginPath(pluginId, key)
        if (answer.isChosen) {
          await rest.refresh()
        }
        return answer.problem
      } catch (caughtError) {
        return formatError(caughtError)
      }
    },
    files: createInstallationPluginFiles(settings, readReadme),
  }
}

function createInstallationConnections(
  connections: ConnectionStore,
  api: Pick<SettingsPageApi, 'listFiles' | 'listRowOptions'>,
) {
  return {
    list: connections.connections,
    types: connections.types,
    operationTitles: connections.operationTitles,
    load: () => connections.load(),
    edits: {
      create: connections.create,
      update: connections.update,
      delete: connections.delete,
    },
    listRowOptions: async (
      connectionId: string,
      field: string,
      options: Readonly<Record<string, string>>,
      operations: readonly string[],
    ) => {
      const answer = await api.listRowOptions(connectionId, field, options, operations)
      return answer.ok ? answer : { ok: false as const, error: answer.error.message }
    },
    countNotes: () => countNotes(api.listFiles),
  }
}

function createInstallationLicenses(licenses: LicenseStore) {
  return {
    list: licenses.licenses,
    load: () => licenses.load(),
    watch: (signal: AbortSignal) => licenses.watch(signal),
    activate: (licenseId: string, key: string) => licenses.activate(licenseId, key),
    deactivate: (licenseId: string) => licenses.deactivate(licenseId),
  }
}

function createInstallationIdentity(
  identity: Pick<
    IdentityStore,
    'identity' | 'devices' | 'load' | 'create' | 'recovery' | 'delete' | 'backup'
  >,
): IdentityCalls {
  return {
    identity: identity.identity,
    writeMessage: identity.devices.writeMessage,
    load: () => identity.load(),
    create: (words: readonly string[]) => identity.create(words),
    delete: () => identity.delete(),
    recovery: {
      generateWords: () => identity.recovery.generateWords(),
      restore: (proof: KitProof, signal?: AbortSignal) => identity.recovery.restore(proof, signal),
      saveKit: (proof?: KitProof) => identity.backup.saveKit(proof),
      getWords: () => identity.backup.getWords(),
      confirmWords: (answers: readonly WordAnswer[]) => identity.backup.confirmWords(answers),
    },
  }
}

/** The permission of the plugin that runs the restore, the link and the revoke at the account server. */
const LINK_PERMISSION = 'identity:link'

const hasLinkPermission = (plugin: PluginInfo): boolean =>
  plugin.contributions?.some(
    (section) =>
      section.kind === 'permissions' && section.items.some((item) => item.text === LINK_PERMISSION),
  ) ?? false

function createAccountPlugin(rest: SettingsStore): AccountPlugin {
  const findPlugin = () => rest.state.plugins.value.find(hasLinkPermission)
  return {
    isEnabled: computed(() => {
      const plugin = findPlugin()
      return plugin === undefined || rest.read.getCommittedSetting([plugin.id, 'enabled']) !== false
    }),
    enable: async () => {
      const plugin = findPlugin()
      if (plugin !== undefined) await rest.write.writeSetting([plugin.id, 'enabled'], true)
    },
  }
}

function createSettingsTabConfig(deps: SettingsTabConfigDeps): Installation {
  return {
    settings: createInstallationSettings(deps.settings),
    plugin: {
      ...createInstallationPlugin(deps.plugin),
      catalog: deps.plugin.catalogEntries,
      processes: deps.plugin.api.processes,
      getAudits: deps.plugin.api.readAudits,
      getReport: deps.plugin.api.readReport,
      ...createInstallationDeclared(deps.plugin),
      ...createInstallationPluginViews(deps.plugin),
      ...createInstallationSlots(deps.plugin),
      ...createInstallationSlotPlaces(deps.plugin),
    },
    connections: createInstallationConnections(deps.connections, deps.api),
    licenses: createInstallationLicenses(deps.licenses),
    vectorRecipes: deps.api.vectorRecipes,
    identity: {
      ...createInstallationIdentity(deps.identity),
      keyFile: deps.keyFile,
      devices: deps.identity.devices,
      account: createAccountPlugin(deps.settings.rest),
      isRestoreWaiting: deps.identity.recovery.isRestoreWaiting,
    },
  }
}

/** The settings tab of a window: the page that edits numen.json, as a kind of tab. */
export function createSettingsPage(
  { rest, connections, appearance, log, windowTabs, getPlatform, plugins, api }: SettingsPageDeps,
  pane: Component,
) {
  const getPluginName = (pluginId: string): string =>
    rest.state.plugins.value.find((one) => one.id === pluginId)?.name ?? pluginId
  const reportError = (error: unknown) => log.getWriter('configured')(formatError(error), 'error')
  const licenses = createLicenseStore(api.license, (text, level) =>
    log.getWriter('licenses')(text, level),
  )
  const keyFile = createKeyFileStore(api.keyFile, (text, level) =>
    log.getWriter('keyFile')(text, level),
  )
  const identity = createIdentityStore(
    api.identity,
    (text, level) => log.getWriter('identity')(text, level),
    keyFile.retryAfterAsking,
  )
  const retry = createPluginRetry({
    askPluginRetry: api.settings.retryPlugin,
    words: {
      formatStopped: PLUGIN_FAILURE_WORDS.stopped,
      retryFailed: PLUGIN_FAILURE_WORDS.retryFailed,
    },
    notify: log.getWriter('plugins'),
    refresh: () => rest.refresh(),
    getName: getPluginName,
  })

  const catalogEntries = useCatalogEntries(api.listCatalog, rest.state.plugins, reportError)

  const configured = useSettingsTabKind(
    pane,
    windowTabs.handle,
    createSettingsTabConfig({
      settings: { appearance, rest, getPlatform, reportError },
      plugin: {
        api,
        rest,
        retry,
        getSettingsViews: plugins.getSettingsViews,
        ...(plugins.getSlotGroups ? { getSlotGroups: plugins.getSlotGroups } : {}),
        getSlotPoint: plugins.getSlotPoint,
        catalogEntries,
        reportError,
        health: plugins.health,
      },
      connections,
      licenses,
      identity,
      keyFile,
      api,
    }),
    reportError,
  )
  return { configured, kinds: [configured.kind] }
}
