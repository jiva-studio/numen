import { defineComponent, h } from 'vue'
import { definePlugin, type HostServices, type PluginContext } from '@numen/plugin-sdk'
import PlexGraphView from './ui/PlexGraphView.vue'
import PlexSample from './ui/PlexSample.vue'
import { createPlexKind, PLEX } from './model/kind'
import { usePlexView } from './model/usePlexView'
import { readLook } from './model/look'

export { PlexGraphView, PlexGraphView as PlexTab }
export { createPlexKind, PLEX } from './model/kind'
export { createPlexTab } from './model/usePlexTab'
export { usePlexView } from './model/usePlexView'
export * from './lib/noteGraph'
export * from './model/plexDeps'
export * from './lib/plexGraph'
export * from './model/plexLook'
export * from './lib/plexRequests'
export * from './model/plexTabState'
export * from './model/plexWidgets'
export type { PlexWidget } from './plex'
export * from './words'

/** The target of the phone, whose settings draw the sample. */
const MOBILE_TARGET = 'mobile.notes'

export function activate(plugin: PluginContext, host: HostServices): void {
  const { workspace } = host.ui
  const { notes, relations } = host.vault
  if (!workspace || !notes || !relations) {
    throw new Error(
      'a plex needs the window it is drawn in, the notes of the vault and their relationships',
    )
  }
  const look = readLook(plugin)
  const plexes = createPlexKind(
    {
      workspace,
      ...(host.ui.commands ? { commands: host.ui.commands } : {}),
      slots: host.ui.slots,
      notes,
      relations,
      look,
    },
    () => usePlexView({ listRelatedNotes: (paths, depth) => notes.listRelatedNotes(paths, depth) }),
    PlexGraphView,
  )
  plugin.register.addTabKind(plexes.kind)
  host.events.onVaultChange((event) => plexes.refresh(event))
  if (plugin.identity.target === MOBILE_TARGET) {
    plugin.register.addSettingsView({
      id: 'sample',
      component: defineComponent({
        name: 'PlexSampleView',
        setup: () => () => h(PlexSample, { look }),
      }),
    })
  }

  plugin.register.addCommand({
    id: 'graph.open',
    handler: async (note) => {
      await host.tabs.open?.(PLEX, note.path)
    },
  })
}

export default definePlugin({
  activate,
})
