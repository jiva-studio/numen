import { computed, shallowRef } from 'vue'
import { createPluginStatus } from '@numen/plugin-host'
import { formatStartFailure } from './pluginFailure'

type PluginStatusState = ReturnType<typeof createPluginStatus>['state']

function findKindFailure({ failures, manifests }: PluginStatusState, kind: string): string {
  const failed = [...failures.value].find(([id]) => {
    const manifest = manifests.get(id)
    // A plugin whose manifest was not read may be the one of the kind.
    return !manifest || manifest.contributes?.tabKinds.some((one) => one.kind === kind)
  })
  return failed ? formatStartFailure(failed[1]) : ''
}

/**
 * How far the start of the plugins of the phone is. `isLoading` holds from the start of the app until `end`, and while
 * a plugin starts later; `tabFailure` is why the plugin of the Plex tab did not start and `noteFailure` why the plugin of
 * the notes did not, both empty when it did not fail; `status` is what the loader of the plugins keeps.
 */
export function createPluginLoading(isEnabled: (pluginId: string) => boolean) {
  const status = createPluginStatus({ isEnabled })
  const hasEnded = shallowRef(false)
  return {
    status,
    isLoading: computed(() => !hasEnded.value || status.state.starting.value.size > 0),
    tabFailure: computed(() => findKindFailure(status.state, 'plex')),
    noteFailure: computed(() => findKindFailure(status.state, 'note')),
    /** Ends the loading of the plugins the app starts with, whether they started or failed. */
    end: (): void => {
      hasEnded.value = true
    },
  }
}
