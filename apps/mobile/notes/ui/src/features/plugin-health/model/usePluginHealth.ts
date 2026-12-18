import { onScopeDispose, shallowRef, watch, type Ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { PluginHealthApi } from '../api/health'
import type { HealthLine } from '../lib/line'

/** The health items of the plugins as lines, followed while `isShown` is true. */
export function usePluginHealth(api: PluginHealthApi, isShown: Ref<boolean>) {
  const lines = shallowRef<readonly HealthLine[]>([])
  let following: AbortController | null = null

  const follow = async (signal: AbortSignal): Promise<void> => {
    try {
      for await (const next of api.watchHealthLines(signal)) lines.value = next
    } catch (why) {
      if (!signal.aborted) throw why
    }
  }

  const stop = (): void => {
    following?.abort()
    following = null
  }

  watch(
    isShown,
    (shown) => {
      stop()
      if (!shown) return
      following = new AbortController()
      runInBackground(follow(following.signal), reportFailure)
    },
    { immediate: true },
  )
  onScopeDispose(stop)

  return { lines }
}
