import { computed, type ComputedRef } from 'vue'
import type { PhoneIdentity } from '@/entities/identity'
import { usePluginHealth, type PluginHealthApi } from '@/entities/plugin-health'
import type { SubscriptionApi } from '@/entities/subscription'
import { getProblems, type Problem, type ProblemSources } from '../lib/problems'

/**
 * What does not work on the phone, the worst first. `getSync` gives what the place that shows it last read of the
 * identity and the synced vaults; `sources` is what the list is made of.
 */
export function useProblems(
  apis: { readonly health: PluginHealthApi; readonly subscription: SubscriptionApi },
  getSync: () => {
    readonly identity: PhoneIdentity | null | undefined
    readonly isVaultSynced: boolean
    readonly problem: string
  },
): {
  readonly sources: ComputedRef<ProblemSources>
  readonly problems: ComputedRef<readonly Problem[]>
} {
  const { lines, cleared } = usePluginHealth(apis.health)
  const sources = computed<ProblemSources>(() => {
    const sync = getSync()
    return {
      syncProblem: sync.problem,
      isVaultSynced: sync.isVaultSynced,
      identity: sync.identity,
      subscription: apis.subscription.current.value,
      isSubscriptionConfirmed: apis.subscription.isConfirmed.value,
      health: lines.value,
      clearedHealth: cleared.value,
    }
  })
  return { sources, problems: computed(() => getProblems(sources.value)) }
}
