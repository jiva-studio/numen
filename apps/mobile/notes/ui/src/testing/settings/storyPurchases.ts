import type { StoreName } from '@/entities/subscription'
import {
  createAppStoreApi,
  createPlayBillingApi,
  createStorePurchases,
  type StorePurchases,
} from '@/features/store-purchase'
import { createAppStore } from './appStore'
import type { MemoryStoreSetup } from './memoryStore'
import { createPlayStore } from './playStore'

type PlayPages = Parameters<typeof createPlayBillingApi>[0]

/** The purchases of the phone of a story, over a store of its own. */
export function createStoryPurchases(
  phone: Pick<Parameters<typeof createStorePurchases>[0], 'plugins' | 'subscription' | 'usage'>,
  { storeName, ...pages }: PlayPages & { readonly storeName: StoreName },
  setup?: MemoryStoreSetup,
): StorePurchases {
  const store =
    storeName === 'appStore'
      ? createAppStoreApi(pages.subscriptionsUrl, createAppStore(setup, pages.openLink).plugin)
      : createPlayBillingApi(pages, createPlayStore(setup).plugin)
  return createStorePurchases({ ...phone, service: 'test.account.service', store })
}
