import { computed, type ComputedRef, type Ref } from 'vue'
import type { PhoneIdentity } from '@/entities/identity'
import { usePluginHealth, type PluginHealthApi } from '@/entities/plugin-health'
import type { SubscriptionApi } from '@/entities/subscription'
import { getProblems, type Problem } from '../lib/problems'

/**
 * What does not work on the phone, the worst first. `getSync` gives what the place that shows it last read of the
 * identity and the synced vaults; the health items of the plugins are followed while `isShown` is true.
 */
export function useProblems(
  apis: { readonly health: PluginHealthApi; readonly subscription: SubscriptionApi },
  getSync: () => { readonly identity: PhoneIdentity | null | undefined; readonly problem: string },
  isShown: Readonly<Ref<boolean>>,
): ComputedRef<readonly Problem[]> {
  const { lines } = usePluginHealth(apis.health, isShown)
  return computed(() => {
    const sync = getSync()
    return getProblems({
      syncProblem: sync.problem,
      identity: sync.identity,
      subscription: apis.subscription.current.value,
      isSubscriptionConfirmed: apis.subscription.isConfirmed.value,
      health: lines.value,
    })
  })
}
