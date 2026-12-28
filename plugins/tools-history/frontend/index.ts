/**
 * Frontend entrypoint for the History plugin: registers the `history` tab kind and the
 * `history.open` command.
 */
import { onScopeDispose } from 'vue'
import { RotateCcwClock } from '@lucide/vue'
import { definePlugin, type HostServices, type PluginContext } from '@numen/plugin-sdk'
import { getDateLocale } from '@numen/ui'
import { t } from './lib/t'
import { createHistoryView, PAGE_SIZE, type HistoryView } from './model/history'
import HistoryTab from './ui/HistoryTab.vue'
import './styles.css'

/** The tab kind id declared in `manifest.json`. */
export const HISTORY_KIND = 'history'

/** The command id declared in `manifest.json`. */
export const OPEN_HISTORY_COMMAND = 'history.open'

export function activate(plugin: PluginContext, host: HostServices): void {
  plugin.register.addTabKind<HistoryView>({
    kind: HISTORY_KIND,
    get title() {
      return t('history.title')
    },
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
