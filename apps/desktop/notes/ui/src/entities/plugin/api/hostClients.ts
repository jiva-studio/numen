/**
 * The calls of the core that the plugin host makes for plugins: the texts they read, the search
 * index and the history they read, and the operations their rows of connections carry out.
 */
import {
  createPluginConnections,
  createPluginHistory,
  createPluginSearch,
  createPluginTexts,
  type Disposable,
} from '@numen/plugin-host'
import type { WindowClients } from '@/shared/api/clients'

/** The texts, the search index, the history and the connections a plugin reaches, over the clients of the window. */
export const createPluginHostApi = ({
  texts,
  search,
  connectionCalls,
  history,
}: Pick<WindowClients, 'texts' | 'search' | 'history' | 'connectionCalls'>) => ({
  /** The texts of the vault, as the plugin of that id reads them. */
  getPluginTexts: (pluginId: string): ReturnType<typeof createPluginTexts> =>
    createPluginTexts(texts, pluginId),

  /** The search index of the vault the window shows. */
  getPluginSearch: (): ReturnType<typeof createPluginSearch> => createPluginSearch(search),

  /** The history of the vaults. */
  getPluginHistory: (): ReturnType<typeof createPluginHistory> => createPluginHistory(history),

  /**
   * The connections a plugin lists in its rows, as the plugin of that id calls them.
   * `watchChanges` notifies them of a change of the rows.
   */
  getPluginConnections: (
    pluginId: string,
    watchChanges: (handler: () => void) => Disposable,
  ): ReturnType<typeof createPluginConnections> =>
    createPluginConnections(connectionCalls, pluginId, watchChanges),
})

export type PluginHostApi = ReturnType<typeof createPluginHostApi>
