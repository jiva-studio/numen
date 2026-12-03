import { onMounted, onUnmounted, shallowRef } from 'vue'
import type { SlotLayout } from '@numen/plugin-loader'
import { runInBackground } from '@numen/ui'
import type { SlotLayoutSource } from '../api/settings'

/**
 * The layout of the slots each plugin draws, which it keeps in its setting of the type slots, read
 * when the window mounts and again whenever the settings change, until it unmounts.
 */
export function useSlotLayouts(source: SlotLayoutSource) {
  const layouts = shallowRef<ReadonlyMap<string, SlotLayout>>(new Map())
  const follower = source.follow(async () => {
    layouts.value = await source.readLayouts()
  })

  onMounted(() => runInBackground(follower.start(), () => undefined))
  onUnmounted(follower.close)

  return {
    getSlotLayout: (pluginId: string): SlotLayout | undefined => layouts.value.get(pluginId),
  }
}
