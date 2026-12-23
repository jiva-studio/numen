/**
 * The purchases of the phone, one for the whole application: Google Play, and what the plugin Numen Account asks its
 * server about a purchase.
 */
import { ref, type Ref } from 'vue'
import { asFailure, asValue, type Result } from '@numen/result'
import type { SubscriptionApi } from '@/entities/subscription'
import type { UsageApi } from '@/entities/usage'
import type { PlayBillingApi } from '@/shared/api/playBilling'
import type { PluginCaller } from '@/shared/api/pluginService'

/** Why the server did not give the subscription of a paid purchase to the identity. */
export type StorePurchaseError = 'alreadySubscribed' | 'otherIdentity' | 'ended' | 'unknownPurchase'

export interface StorePurchases {
  readonly play: PlayBillingApi
  /** Whether a purchase is paid and the last report of it was not answered. */
  readonly isUnconfirmed: Readonly<Ref<boolean>>
  /** Chooses the account server and returns the id to give to Google with a purchase of the plan. */
  prepare(planId: string): Promise<Result<string, string>>
  /**
   * Reports a paid purchase and, when the server gave it to an identity, reads the subscription and the usage again. A
   * token whose report waits for its answer is not reported again: the caller gets that answer.
   */
  report(purchaseToken: string): Promise<Result<StorePurchaseError | undefined, string>>
}

export interface StorePurchaseDeps {
  readonly plugins: PluginCaller
  readonly service: string
  readonly play: PlayBillingApi
  readonly subscription: SubscriptionApi
  readonly usage: UsageApi
}

export function createStorePurchases({ play }: StorePurchaseDeps): StorePurchases {
  return {
    play,
    isUnconfirmed: ref(false),
    prepare: () => Promise.resolve(asFailure('')),
    report: () => Promise.resolve(asValue(undefined)),
  }
}
