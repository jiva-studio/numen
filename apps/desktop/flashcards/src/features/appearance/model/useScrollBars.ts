import { onMounted, onUnmounted, shallowRef } from 'vue'
import { runInBackground } from '@numen/ui'
import { followScrollBars, type WindowFrame } from '@numen/workbench'
import type { ScrollBarsSource } from '../api/scrollBars'

/**
 * The root of the page marked with the scroll bars `appearance.scrollBars` names on the platform of
 * the window, read when the window mounts and again whenever the settings change, until it unmounts.
 */
export function useScrollBars(source: ScrollBarsSource, frame: Pick<WindowFrame, 'platform'>) {
  const setting = shallowRef<unknown>(undefined)
  const follower = source.follow(async () => {
    setting.value = await source.readSetting()
  })
  followScrollBars(
    () => setting.value,
    () => frame.platform.value,
  )

  onMounted(() => runInBackground(follower.start(), () => undefined))
  onUnmounted(follower.close)
}
