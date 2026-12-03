import { computed, shallowRef, watch } from 'vue'
import type { ProcessHost } from '@numen/plugin-loader'
import { WORDS } from '../words'

/** Follows the details of the process selected in settings. */
export function useProcessDetails(getPluginId: () => string, getProcesses: () => ProcessHost) {
  const status = shallowRef('')
  const reported = shallowRef<readonly { readonly label: string; readonly value: string }[]>([])
  watch(
    [getPluginId, getProcesses],
    ([pluginId, processes], _, onCleanup) => {
      status.value = ''
      reported.value = []
      const subscription = processes.watch((running) => {
        const selected = running.find((process) => process.pluginId === pluginId)
        reported.value = selected?.details ?? []
        status.value = selected ? WORDS.noDetails : WORDS.pluginStopped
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
  return { status, details }
}
