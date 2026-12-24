import { onScopeDispose, watch, type Ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { PluginHealthApi } from '../api/health'

/** The last known health items of the plugins as lines, followed while `isShown` is true. */
export function usePluginHealth(api: PluginHealthApi, isShown: Readonly<Ref<boolean>>) {
  let following: AbortController | null = null

  const follow = async (signal: AbortSignal): Promise<void> => {
    try {
      for await (const next of api.watchHealthLines(signal)) api.known.value = next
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

  return { lines: api.known }
}
