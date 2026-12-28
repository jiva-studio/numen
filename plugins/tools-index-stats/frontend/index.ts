/**
 * Frontend entrypoint for the Index stats plugin: a title bar item that counts the vectors of the
 * search index, and a popover with the details.
 */
import { defineComponent, h } from 'vue'
import { definePlugin, type HostServices, type PluginContext } from '@numen/plugin-sdk'
import { getLanguage, getNow } from '@numen/ui'
import { createStatsApi } from './api/stats'
import {
  createIndexStats,
  type Activity,
  type Clock,
  type IndexStats,
  type Timer,
} from './model/stats'
import StatsIndicator from './ui/StatsIndicator.vue'
import './styles.css'

export { StatsIndicator }

/** The id the manifest declares the title bar view under. */
export const STATS_VIEW = 'stats'

/** What the plugin is made of outside the window, replaced by a test. */
export interface StatsParts {
  readonly timer: Timer
  readonly activity: Activity
  readonly clock: Clock
}

const browserTimer: Timer = {
  set: (run, delayMs) => window.setTimeout(run, delayMs),
  clear: (handle) => window.clearTimeout(handle),
}

/** The window is in use while it is visible and has the focus. */
const browserActivity: Activity = {
  isActive: () => document.visibilityState === 'visible' && document.hasFocus(),
  onActive: (run) => {
    const onChange = () => {
      if (browserActivity.isActive()) run()
    }
    window.addEventListener('focus', onChange)
    document.addEventListener('visibilitychange', onChange)
    return () => {
      window.removeEventListener('focus', onChange)
      document.removeEventListener('visibilitychange', onChange)
    }
  },
}

const browserParts: StatsParts = {
  timer: browserTimer,
  activity: browserActivity,
  clock: { now: getNow },
}

/** The component of the title bar view: the indicator over the stats of the model. */
export function createStatusView(model: IndexStats) {
  return defineComponent({
    name: 'IndexStatsStatusView',
    setup: () => () =>
      h(StatsIndicator, {
        stats: model.stats.value,
        phase: model.phase.value,
        locale: getLanguage(),
        onOpen: model.open,
        onClose: model.close,
      }),
  })
}

export const activate = (
  plugin: PluginContext,
  host: HostServices,
  parts: StatsParts = browserParts,
): void => {
  const model = createIndexStats({
    ...parts,
    api: createStatsApi(host.search),
    tasks: host.work.backgroundTasks,
    events: host.events,
  })
  plugin.register.addSlotView({ id: STATS_VIEW, component: createStatusView(model) })
  plugin.identity.subscriptions.push({ dispose: () => model.stop() })
  model.start()
}

export default definePlugin({
  activate,
})
