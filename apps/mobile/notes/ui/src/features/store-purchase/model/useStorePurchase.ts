import { computed, ref, type Ref } from 'vue'
import type { SubscriptionApi } from '@/entities/subscription'
import type { StorePurchases } from '../api/storePurchases'
import type { OfferedPlan } from '../lib/offeredPlans'

/**
 * Why no plan can be bought now: the store sells nothing on this phone (`unavailable`), a paid purchase waits for the
 * account server (`unconfirmed`), or the Google account pays for another identity (`otherIdentity`), which leaves the
 * plans on the page.
 */
export type PurchaseNotice = 'unavailable' | 'unconfirmed' | 'otherIdentity'

export interface StorePurchaseApis {
  readonly purchases: StorePurchases
  readonly subscription: SubscriptionApi
  readonly hasBackup: () => boolean
}

export interface StorePurchaseState {
  /** The plans Google sells, undefined until the offers were read once. */
  readonly offers: Readonly<Ref<readonly OfferedPlan[] | undefined>>
  readonly notice: Readonly<Ref<PurchaseNotice | undefined>>
  readonly isBusy: Readonly<Ref<boolean>>
  /** Buys the plan. An identity without a backup stops it at `backup.isAsked`. */
  start(plan: OfferedPlan): Promise<void>
  loadOffers(): Promise<void>
  readonly backup: {
    /** Whether the purchase waits for the check of the recovery words. */
    readonly isAsked: Ref<boolean>
    /** Goes on with the purchase after the check passed; does nothing when none waits. */
    resume(): Promise<void>
    /** Drops the purchase that waits. */
    drop(): void
  }
}

/** A purchase in the store, kept with the settings screen: the pages of the recovery words take the place of the plans. */
export function useStorePurchase(_apis: StorePurchaseApis): StorePurchaseState {
  return {
    offers: ref(undefined),
    notice: computed(() => undefined),
    isBusy: ref(false),
    start: () => Promise.resolve(),
    loadOffers: () => Promise.resolve(),
    backup: { isAsked: ref(false), resume: () => Promise.resolve(), drop: () => undefined },
  }
}
