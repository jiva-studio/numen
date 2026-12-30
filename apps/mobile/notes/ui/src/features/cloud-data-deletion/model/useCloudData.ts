/**
 * The cloud data of the identity on the Account page: whether Delete cloud data is offered, which is while the person
 * chose the account server on this phone and this phone did not delete the cloud data, as on the desktop; the
 * deletion, after which the page says the cloud data is deleted; and the role of the identity in its subscription with
 * whether the App Store charges it again, which decide what the question before the deletion says of the subscription.
 * The account server cannot cancel one of the App Store, so the question opens its management while it is charged again
 * and that is the store of the phone (`canManageSubscription`). One deletion runs at a time; a failure is
 * reported to `onFailure`.
 */
import { computed, ref, type Ref } from 'vue'
import type { CloudDataApi } from '@/entities/cloud-data'
import { isChargedAgain, type AccountChoice, type Subscription } from '@/entities/subscription'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import { createKnownValue, type KnownValue } from '@/shared/model/knownValue'

/** The subscription of the identity, whether the store of the phone manages it, and what opens it there. */
interface ManagedSubscription {
  readonly subscription: Readonly<Ref<Subscription | null | undefined>>
  readonly choice: Readonly<Ref<AccountChoice | null>>
  readonly isManagedHere: Readonly<Ref<boolean>>
  readonly openManagement: () => void
}

export function useCloudData(
  api: CloudDataApi,
  { subscription, choice, isManagedHere, openManagement }: ManagedSubscription,
  deleted: KnownValue<boolean> = createKnownValue(false),
  onFailure: (failure: ActionFailure) => void = () => undefined,
) {
  const isDeleted = deleted.current
  const reportFailed = createFailureReporter(onFailure)
  const isBusy = ref(false)

  const canDelete = computed(() => choice.value?.isChosen === true && !isDeleted.value)
  const role = computed(() => choice.value?.role ?? '')
  const isChargedByAppStore = computed(() => {
    const current = subscription.value
    return current?.store === 'appStore' && isChargedAgain(current)
  })
  const canManageSubscription = computed(() => isChargedByAppStore.value && isManagedHere.value)

  async function load(): Promise<void> {
    await deleted.update(() => api.isDeleted())
  }

  async function remove(): Promise<void> {
    if (isBusy.value) return
    isBusy.value = true
    try {
      const done = await api.delete()
      if (done.ok) deleted.set(true)
      else reportFailed(t('settings.identity.cloudDataNotDeleted'), done.error)
    } finally {
      isBusy.value = false
    }
  }

  return {
    canDelete,
    isDeleted,
    role,
    isChargedByAppStore,
    canManageSubscription,
    manageSubscription: openManagement,
    load,
    remove,
  }
}

export type CloudDataState = ReturnType<typeof useCloudData>
