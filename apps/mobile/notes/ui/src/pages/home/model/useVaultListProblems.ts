import { computed, shallowRef, watch, type Ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { PhoneIdentity } from '@/entities/identity'
import type { PluginHealthApi } from '@/entities/plugin-health'
import type { SubscriptionApi } from '@/entities/subscription'
import { useProblems } from '@/features/problems'

const MAX_SHOWN = 2

/**
 * The two worst problems of the phone for the list of vaults. The subscription is read each time the list opens, and
 * `setSync` takes what the list read of the identity and the synced vaults.
 */
export function useVaultListProblems(
  apis: { readonly health: PluginHealthApi; readonly subscription: SubscriptionApi },
  isOpen: Readonly<Ref<boolean>>,
) {
  const sync = shallowRef<{ identity: PhoneIdentity | null | undefined; problem: string }>({
    identity: null,
    problem: '',
  })
  const problems = useProblems(apis, () => sync.value, isOpen)
  watch(isOpen, (open) => {
    if (open) runInBackground(apis.subscription.refresh(), reportFailure)
  })
  return {
    worst: computed(() => problems.value.slice(0, MAX_SHOWN)),
    setSync: (identity: PhoneIdentity | null | undefined, problem: string): void => {
      sync.value = { identity, problem }
    },
  }
}
