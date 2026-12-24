import { computed, shallowRef } from 'vue'
import { createPluginStatus } from '@numen/plugin-host'

type PluginStatusState = ReturnType<typeof createPluginStatus>['state']

function findTabFailure({ failures, manifests }: PluginStatusState): string {
  const failed = [...failures.value].find(([id]) => {
    const manifest = manifests.get(id)
    // A plugin whose manifest was not read may be the one of a tab kind.
    return manifest === undefined || (manifest.contributes?.tabKinds ?? []).length > 0
  })
  return failed?.[1] ?? ''
}

/**
 * How far the start of the plugins of the phone is. `isLoading` holds from the start of the app until `end`, and while
 * a plugin starts later; `tabFailure` is why a plugin with a tab kind did not start, empty when none failed; `status`
 * is what the loader of the plugins keeps.
 */
export function createPluginLoading(isEnabled: (pluginId: string) => boolean) {
  const status = createPluginStatus({ isEnabled })
  const hasEnded = shallowRef(false)
  return {
    status,
    isLoading: computed(() => !hasEnded.value || status.state.starting.value.size > 0),
    tabFailure: computed(() => findTabFailure(status.state)),
    /** Ends the loading of the plugins the app starts with, whether they started or failed. */
    end: (): void => {
      hasEnded.value = true
    },
  }
}
