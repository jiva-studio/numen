import { definePlugin, type HostServices, type PluginContext } from '@numen/plugin-sdk'
import { cards } from './api/cards'
import { presets } from './api/presets.wire'
import { useDeckTabs, createCardModelTabs } from './model/cardFileTabs'
import { usePresetTab } from './preset'
import { createNotices, createVaultCounts, createVaultSummaryView } from './decks'
import { createReviewKind } from './ui/reviewKind'

export { DECK, CARD_MODEL } from './card-files'
export { DeckTab, CardModelTab } from './editor'
export { useDeckTabs, createCardModelTabs } from './model/cardFileTabs'
export type { DeckTabState, CardModelTabState } from './lib/tabs'
export { PRESET, PresetTab, usePresetTab, type PresetTabState } from './preset'
export { REVIEW } from './ui/reviewKind'

export function activate(plugin: PluginContext, host: HostServices): void {
  const { workspace } = host.ui
  const { buffers } = host.vault
  if (!workspace) {
    const { notices } = host.ui
    const { connections } = host.work
    const { relations } = host.vault
    if (!connections || !relations) {
      throw new Error('the review needs the connections and the links of the window it is drawn in')
    }
    const reviewNotices = createNotices(notices)
    const vaultCounts = createVaultCounts(reviewNotices)
    plugin.identity.subscriptions.push({ dispose: vaultCounts.dispose })
    plugin.register.addView(createVaultSummaryView(vaultCounts))
    plugin.register.addTabKind(
      createReviewKind({
        counts: vaultCounts,
        notices: reviewNotices,
        connections,
        relations,
        mountView: (capability, element, view) => host.ui.mountView(capability, element, view),
        closeTab: host.tabs.close,
      }),
    )
    return
  }
  if (!buffers) {
    throw new Error('the flashcards need the window their tabs are drawn in and its open files')
  }
  const { close: closeTab } = host.tabs
  const decks = useDeckTabs(cards, presets, {
    buffers,
    closeTab,
    writeMessage: workspace.messages.getWriter('deck'),
  })
  const cardModels = createCardModelTabs(cards, {
    buffers,
    closeTab,
    writeMessage: workspace.messages.getWriter('card-model'),
  })
  const schedules = usePresetTab({
    core: presets,
    buffers,
    closeTab,
    writeMessage: workspace.messages.getWriter('preset'),
    getToday: () => workspace.window.getToday(),
  })
  plugin.register.addTabKind(decks.kind)
  plugin.register.addTabKind(cardModels.kind)
  plugin.register.addTabKind(schedules.kind)
  plugin.register.addCommand({
    id: 'preset.open',
    handler: async (note) => {
      await schedules.openPresetOf(note, (kind, path) => host.tabs.open?.(kind, path))
    },
  })
}

export default definePlugin({
  activate,
})
