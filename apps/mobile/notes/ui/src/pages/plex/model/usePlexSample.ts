import { computed } from 'vue'
import type { AnyTabKind, PluginHost } from '@numen/plugin-host'

/** The id the plugin of the plex registers its sample under. */
const SAMPLE_VIEW = 'sample'

/** The sample plex the plugin of the main-pane kind registered as its settings view, and that plugin as a style source. */
export function usePlexSample(
  kinds: () => readonly AnyTabKind[],
  getSettingsViews: PluginHost['registered']['getRegisteredSettingsViews'],
) {
  const pluginId = computed(
    () => kinds().find((one) => one.display?.placement?.pane === 'main')?.pluginId,
  )
  return {
    sample: computed(() =>
      pluginId.value ? getSettingsViews(pluginId.value).get(SAMPLE_VIEW) : undefined,
    ),
    plugins: computed(() => (pluginId.value ? [{ pluginId: pluginId.value }] : [])),
  }
}
