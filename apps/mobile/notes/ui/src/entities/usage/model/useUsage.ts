import { watch, type Ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { UsageApi } from '../api/usage'

/** The last known usage of the allowance, read again each time `isShown` turns true; undefined while none is known. */
export function useUsage(api: UsageApi, isShown: Readonly<Ref<boolean>>) {
  watch(
    isShown,
    (shown) => {
      if (shown) runInBackground(api.getUsage(), reportFailure)
    },
    { immediate: true },
  )

  return { usage: api.usage }
}
