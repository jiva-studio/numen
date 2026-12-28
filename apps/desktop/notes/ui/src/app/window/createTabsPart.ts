/**
 * The tabs of the window: the tabs, the links between them, the files they open, the sync of their
 * paths, the start of a tab moved in and the session that keeps their links with the core.
 */
import { runInBackground } from '@numen/ui'
import type { PluginStatus } from '@numen/plugin-host'
import type { SettingsStore } from '@/entities/settings'
import {
  createTabPluginStarts,
  createTabSync,
  findReaderExtensions,
  createWindowTabs,
  type WindowTabs,
  createDownloadTabs,
  createFileOpeners,
  createReaderFallbackLog,
  DownloadPane,
  RestoreFailedPane,
  UnavailablePane,
  watchLinkedTabPaths,
} from '@/entities/tab'
import { focusWindow, isSecondaryWindow } from '@/entities/window'
import { createTabLinking, createWindowTabLinkSession } from '@/features/tab-linking'
import { createMoveAcceptor, createMovedTabStarter } from '@/features/tab-move'
import { formatError } from '@/shared/api/errors'
import type { MessageWriter } from '@/shared/model/notices/messages'
import type { WindowApi } from './createWindowApi'

/** What the tabs of the window read of the others parts of it. */
export interface TabsPartDeps {
  readonly api: WindowApi
  readonly writeMessage: MessageWriter
  readonly rest: Pick<SettingsStore, 'write' | 'state'>
  readonly status: Pick<
    PluginStatus,
    'isPluginStarting' | 'startPlugin' | 'startTabPlugins' | 'findPluginsOf' | 'getPluginFailure'
  >
  readonly openPluginSettings: (pluginId?: string) => void
  readonly windowId: string
}

export function createTabsPart(deps: TabsPartDeps) {
  const { api, writeMessage, status, windowId } = deps
  const { tabLinks: tabLinksApi, tabMove } = api.tabs
  const enablePlugin = async (pluginId: string): Promise<void> => {
    await deps.rest.write.writeSetting([pluginId, 'enabled'], true)
  }
  const pluginStarts = createTabPluginStarts({
    status,
    listPlugins: () => deps.rest.state.plugins.value,
    findTabKindPlugin: api.plugins.findTabKindPlugin,
    writeMessage,
  })
  const windowTabs = createWindowTabs(
    { unavailable: UnavailablePane, restoreFailed: RestoreFailedPane },
    {
      findTabKindPlugin: api.plugins.findTabKindPlugin,
      isPluginStarting: status.isPluginStarting,
      startKindPlugin: pluginStarts.startKindPlugin,
      enablePlugin,
      openPlugin: deps.openPluginSettings,
    },
  )
  const isMain = !isSecondaryWindow()
  const { tabLinks, reports } = createTabLinking({
    writeTabLinks: tabLinksApi.writeTabLinks,
    windowId,
    windowTabs,
    isMain,
    writeMessage,
  })
  const { tabOpeners } = createFileTabs(deps, windowTabs, pluginStarts)
  const tabSync = createTabSync({
    windowTabs,
    tabLinks,
    sendSync: tabLinksApi.syncTabPath,
    onError: (error) => writeMessage(formatError(error), 'error'),
    getReaderExtensions: (kind) => findReaderExtensions(deps.rest.state.plugins.value, kind),
  })
  watchLinkedTabPaths({ windowTabs, tabLinks, tabSync })
  const openMovedTab = createMovedTabStarter({
    windowTabs,
    closeTab: windowTabs.panes.closeTab,
    acceptMove: createMoveAcceptor(tabMove.acceptTabMove, windowId, reports.waitForReports),
    focusWindow: () => focusWindow(api.window.frameRuntime),
    writeMessage,
  })
  const linkSession = createWindowTabLinkSession({
    api: tabLinksApi,
    windowId,
    windowTabs,
    isMain,
    tabLinks,
    reports,
    tabSync,
    openMovedTab,
    writeMessage,
  })
  return { windowTabs, tabLinks, tabOpeners, tabSync, openMovedTab, linkSession, enablePlugin }
}

function createFileTabs(
  deps: TabsPartDeps,
  windowTabs: WindowTabs,
  pluginStarts: ReturnType<typeof createTabPluginStarts>,
) {
  const { api, writeMessage } = deps
  const downloadPart = createDownloadTabs(
    DownloadPane,
    windowTabs,
    (path, title) =>
      runInBackground(tabOpeners.openFile(path, title), (error) =>
        writeMessage(formatError(error), 'error'),
      ),
    api.vault.downloads.getProgress,
  )
  windowTabs.kinds.registerKind(downloadPart.kind)
  const tabOpeners = createFileOpeners({
    readFileKinds: api.vault.file.getFileKinds,
    isFileAbsent: api.vault.file.isFileAbsent,
    fetchFile: api.vault.downloads.fetch,
    downloadTabs: downloadPart.tabs,
    reconcileTab: windowTabs.panes.reconcileTab,
    startTabKind: pluginStarts.startTabKind,
    startExtensionReader: pluginStarts.startExtensionReader,
    reportReaderFallback: createReaderFallbackLog({
      recordMessage: api.window.recordMessage,
      status: deps.status,
    }),
  })
  return { tabOpeners }
}
