/**
 * Frontend entrypoint for the History plugin: registers the `history` tab kind, drawn as a table on the
 * desktop and as a list of days on the phone, the `history.open` command, and the phone's "More" button.
 */
import { defineComponent, h, onScopeDispose } from 'vue'
import { RotateCcwClock } from '@lucide/vue'
import { definePlugin, type HostServices, type PluginContext } from '@numen/plugin-sdk'
import { getDateLocale, reportFailure, runInBackground } from '@numen/ui'
import { createHistoryView, PAGE_SIZE, type HistoryView } from './model/history'
import { createHistoryTimeline, type HistoryTimeline } from './model/timeline'
import HistoryTab from './ui/HistoryTab.vue'
import PhoneHistory from './ui/PhoneHistory.vue'
import PhoneMoreButton from './ui/PhoneMoreButton.vue'
import './styles.css'

/** The tab kind id declared in `manifest.json`. */
export const HISTORY_KIND = 'history'

/** The command id declared in `manifest.json`. */
export const OPEN_HISTORY_COMMAND = 'history.open'

/** The view id `manifest.json` places beside the recent notes of the phone. */
export const MORE_VIEW = 'history-more'

const PHONE_TARGET = 'mobile.notes'

function registerDesktopTab(plugin: PluginContext, host: HostServices): void {
  plugin.register.addTabKind<HistoryView>({
    kind: HISTORY_KIND,
    icon: RotateCcwClock,
    component: HistoryTab,
    isTool: true,
    getIdentity: () => HISTORY_KIND,
    open: () => {
      const controller = createHistoryView({
        history: host.history,
        vaults: host.vault.vaults,
        format: {
          get locale() {
            return getDateLocale()
          },
        },
        pageSize: PAGE_SIZE,
      })
      controller.start()
      onScopeDispose(() => controller.stop())
      return controller.view
    },
  })
}

function registerPhoneTab(plugin: PluginContext, host: HostServices): void {
  plugin.register.addTabKind<HistoryTimeline>({
    kind: HISTORY_KIND,
    icon: RotateCcwClock,
    component: PhoneHistory,
    isTool: true,
    getIdentity: () => HISTORY_KIND,
    open: () => {
      const controller = createHistoryTimeline({
        history: host.history,
        vaults: host.vault.vaults,
        openFile: (path) => host.ui.workspace?.files.open(path),
        pageSize: PAGE_SIZE,
      })
      controller.start()
      onScopeDispose(() => controller.stop())
      return controller.view
    },
  })

  const onOpen = () =>
    runInBackground(Promise.resolve(host.tabs.open?.(HISTORY_KIND)), reportFailure)
  plugin.register.addSlotView({
    id: MORE_VIEW,
    component: defineComponent(() => () => h(PhoneMoreButton, { onOpen })),
  })
}

export function activate(plugin: PluginContext, host: HostServices): void {
  if (plugin.identity.target === PHONE_TARGET) registerPhoneTab(plugin, host)
  else registerDesktopTab(plugin, host)

  plugin.register.addCommand({
    id: OPEN_HISTORY_COMMAND,
    handler: async () => {
      await host.tabs.open?.(HISTORY_KIND)
    },
  })
}

export default definePlugin({
  activate,
})
