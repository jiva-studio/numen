import { computed, shallowRef, watch } from 'vue'
import type { ProcessHost } from '@numen/plugin-loader'

/** Follows the details the process of the plugin reports while it runs; none while it is stopped. */
export function useProcessDetails(getPluginId: () => string, getProcesses: () => ProcessHost) {
  const reported = shallowRef<readonly { readonly label: string; readonly value: string }[]>([])
  watch(
    [getPluginId, getProcesses],
    ([pluginId, processes], _, onCleanup) => {
      reported.value = []
      const subscription = processes.watch((running) => {
        reported.value = running.find((process) => process.pluginId === pluginId)?.details ?? []
      })
      onCleanup(() => subscription.dispose())
    },
    { immediate: true },
  )
  const details = computed(() =>
    reported.value.map(({ label, value }) => ({
      key: JSON.stringify([label, value]),
      label,
      value,
    })),
  )
  return { details }
}
