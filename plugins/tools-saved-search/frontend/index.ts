/**
 * Frontend entrypoint of the saved search plugin: the tab of a note of type search, which shows the
 * query of the note and the results its last run cached, and opens a result at its place.
 */
import { definePlugin, type HostServices, type PluginContext } from '@numen/plugin-sdk'
import { getDateLocale, getNow } from '@numen/ui'
import { createSavedSearchKind, createSavedSearchService, SavedSearchTab } from './results'
import './styles.css'

export const activate = (context: PluginContext, host: HostServices): void => {
  const { workspace } = host.ui
  if (!workspace) return
  context.register.addTabKind(
    createSavedSearchKind({
      service: createSavedSearchService(),
      openAt: (path, ranges) => workspace.files.openAt(path, ranges),
      notify: (text) => host.ui.notices.show(text, 'error'),
      get locale() {
        return getDateLocale()
      },
      getNow,
      component: SavedSearchTab,
    }),
  )
}

export default definePlugin({
  activate,
})
