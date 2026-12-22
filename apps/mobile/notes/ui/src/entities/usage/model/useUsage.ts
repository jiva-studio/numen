import { shallowRef, watch, type Ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { UsageApi } from '../api/usage'
import type { Usage } from '../lib/usage'

/** The usage of the allowance, read each time `isShown` turns true; undefined while it is not known. */
export function useUsage(api: UsageApi, isShown: Readonly<Ref<boolean>>) {
  const usage = shallowRef<Usage | undefined>()
  let reads = 0

  async function read(): Promise<void> {
    reads += 1
    const own = reads
    const answer = await api.getUsage()
    if (own === reads) usage.value = answer.ok ? answer.value : undefined
  }

  watch(
    isShown,
    (shown) => {
      if (shown) runInBackground(read(), reportFailure)
    },
    { immediate: true },
  )

  return { usage }
}
