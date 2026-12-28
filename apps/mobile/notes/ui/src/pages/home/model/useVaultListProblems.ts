import { computed, shallowRef, watch, type Ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { PhoneIdentity } from '@/entities/identity'
import type { PluginHealthApi } from '@/entities/plugin-health'
import { usePaymentRefresh, type SubscriptionApi } from '@/entities/subscription'
import { useProblemAnnouncement, useProblems } from '@/features/problems'
import type { DevicePreferences } from '@/shared/api/devicePreferences'
import type { ActionFailure } from '@/shared/lib/actionFailure'

const MAX_SHOWN = 2

/**
 * The two worst problems of the phone for the list of vaults. The subscription is read each time the list opens, and
 * `setSync` takes what the list read of the identity and the synced vaults. A serious problem that appears is handed to
 * `onAnnounce` once, also while the list is closed.
 */
export function useVaultListProblems(
  apis: { readonly health: PluginHealthApi; readonly subscription: SubscriptionApi },
  isOpen: Readonly<Ref<boolean>>,
  storage: DevicePreferences,
  onAnnounce: (announcement: ActionFailure) => void,
) {
  const sync = shallowRef<{
    identity: PhoneIdentity | null | undefined
    isVaultSynced: boolean
    problem: string
  }>({
    identity: null,
    isVaultSynced: false,
    problem: '',
  })
  const { sources, problems } = useProblems(apis, () => sync.value)
  useProblemAnnouncement(sources, storage, ({ title, reason = '' }) =>
    onAnnounce({ title, reason }),
  )
  usePaymentRefresh(apis.subscription, () => isOpen.value)
  watch(isOpen, (open) => {
    if (open) runInBackground(apis.subscription.refresh(), reportFailure)
  })
  return {
    worst: computed(() => problems.value.slice(0, MAX_SHOWN)),
    setSync: (
      identity: PhoneIdentity | null | undefined,
      problem: string,
      isVaultSynced: boolean,
    ): void => {
      sync.value = { identity, isVaultSynced, problem }
    },
  }
}
