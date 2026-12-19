/**
 * The base of the window: the tabs, the parts that read the vault, the target of a command, the
 * settings of the window and the commands of the features, over the foundation.
 */
import { createTabNavigation, measureTabs } from '@/entities/tab'
import type { PickerSession } from '@/features/command-palette'
import { createTargetResolver } from '@/features/command-target'
import { createNoteNavigator } from '@/features/note-commands'
import type { CommandItemLists } from '@/features/plugin-commands'
import { createWindowSettings } from '@/features/settings-commands'
import { createTabCommandsDeps } from '@/features/tab-commands'
import type { MessageWriter } from '@/shared/model/notices/messages'
import { WORDS as words } from '@/shared/ui/words'
import { collectFeatureCommands } from './createFeatureCommands'
import { createTabsPart } from './createTabsPart'
import { createVaultServices } from './createVaultServices'
import type { createWindowFoundation } from './createWindowFoundation'
import type { WindowApi } from './createWindowApi'
import { createWindowTabParts } from './createWindowTabParts'

/** What the base of the window is made over. */
interface WindowBaseDeps {
  readonly api: WindowApi
  readonly foundation: ReturnType<typeof createWindowFoundation>
  readonly picker: PickerSession
  readonly itemLists: CommandItemLists
}

/** What the commands of the features reach of the base. */
interface BaseCommandsParts {
  readonly api: WindowApi
  readonly tabs: ReturnType<typeof createTabsPart>
  readonly vault: ReturnType<typeof createVaultServices>
  readonly tabParts: ReturnType<typeof createWindowTabParts>
  readonly navigator: ReturnType<typeof createNoteNavigator>
  readonly picker: PickerSession
  readonly itemLists: CommandItemLists
  readonly writeMessage: MessageWriter
  readonly enablePlugin: (pluginId: string) => Promise<void>
}

function collectBaseCommands(parts: BaseCommandsParts) {
  const { api, tabs, vault, tabParts, picker, writeMessage } = parts
  const { editing, notes, vaults } = vault
  return collectFeatureCommands(
    {
      notes: {
        files: api.vault.file,
        renameNote: api.vault.note.renameNote,
        making: editing.making,
        notes,
        navigator: parts.navigator,
        writeMessage,
      },
      files: { files: api.vault.file, downloads: api.vault.downloads, notes, writeMessage },
      vaults: {
        vaults: api.vault.vaults,
        cloud: { known: vaults.cloud, remote: api.vault.remoteVaults, ask: picker },
        clearTrash: api.vault.file.emptyTrash,
        tabsHold: tabParts.openTabs,
        setVaultName: vaults.setVaultName,
        reload: vaults.reload,
        writeMessage,
      },
      tabs: createTabCommandsDeps({
        tabLinks: tabs.tabLinks,
        windowTabs: tabs.windowTabs,
        moves: tabParts.moves,
      }),
      versions: {
        runDeclaredHandler: api.plugins.declaredCommands.runDeclaredHandler,
        listItems: parts.itemLists.listItems,
        writeMessage,
      },
      plugins: { enablePlugin: parts.enablePlugin, writeMessage },
    },
    words,
  )
}

export function createWindowBase(deps: WindowBaseDeps) {
  const { api, foundation } = deps
  const { log, rest, status, registry, settingsRequests } = foundation
  const writeMessage = log.getWriter('command')
  const windowId = crypto.randomUUID()
  const tabs = createTabsPart({
    api,
    writeMessage,
    rest,
    status,
    windowId,
    openPluginSettings: (pluginId) => settingsRequests.emit({ pluginId }),
  })
  const { windowTabs, tabOpeners } = tabs
  const navigation = createTabNavigation({ tabOpeners, windowTabs, tabSync: tabs.tabSync })
  const vault = createVaultServices({ api, log, windowTabs, tabOpeners, navigation })
  const { editing, notes, window, vaults } = vault
  const navigator = createNoteNavigator({
    navigation,
    opening: window.opening,
    windowTabs,
    writeMessage,
  })
  const tabParts = createWindowTabParts({
    api: api.tabs,
    windowTabs,
    windowId,
    notes,
    writeMessage,
  })
  editing.fileFlush.addHandler(tabParts.openTabs.flush)
  const features = collectBaseCommands({
    api,
    tabs,
    vault,
    tabParts,
    navigator,
    picker: deps.picker,
    itemLists: deps.itemLists,
    writeMessage,
    enablePlugin: async (pluginId) => {
      await rest.write.writeSetting([pluginId, 'enabled'], true)
    },
  })
  registry.registerAll(features.handlers)
  return {
    tabs,
    vault,
    tabParts,
    appCommands: features.commands,
    getTarget: createTargetResolver(windowTabs, vaults, window.health),
    windowSettings: createWindowSettings({
      themes: api.configuration.themes,
      watchSettings: api.configuration.settings.watchSettings,
      rest,
      connections: foundation.connections,
      words,
      log,
      onSizeChanged: () => measureTabs(windowTabs),
    }),
  }
}
