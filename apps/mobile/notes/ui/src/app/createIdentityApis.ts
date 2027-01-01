import { Capacitor } from '@capacitor/core'
import { getNow, reportFailure, runInBackground } from '@numen/ui'
import { createIdentityApi } from '@/entities/identity'
import { createSubscriptionApi } from '@/entities/subscription'
import { createUsageApi } from '@/entities/usage'
import {
  createAppStoreApi,
  createPlayBillingApi,
  createStorePurchases,
} from '@/features/store-purchase'
import type { MobileClients } from '@/shared/api/clients'
import { createDevicePreferences } from '@/shared/api/devicePreferences'
import type { PluginCaller } from '@/shared/api/pluginService'
import { openLink } from './links'

function createStoreApi(subscriptionsUrl: string) {
  return Capacitor.getPlatform() === 'ios'
    ? createAppStoreApi(subscriptionsUrl)
    : createPlayBillingApi({ subscriptionsUrl, openLink })
}

/**
 * Creates the calls of the identity and what the phone keeps for it in its storage: the usage of the allowance, the
 * subscription and the purchases of it. The first two start to load at once, and load again after each call that may
 * change the identity. The subscription also refreshes from the chosen server at startup.
 */
export function createIdentityApis(
  clients: MobileClients,
  core: {
    readonly plugins: PluginCaller
    readonly accountService: string
    readonly computeService: string
    readonly subscriptionsUrl: string
  },
  onIdentityChange: () => void,
) {
  const storage = createDevicePreferences()
  const store = createStoreApi(core.subscriptionsUrl)
  const identity = createIdentityApi(clients.identity, () => {
    onIdentityChange()
    usage.reloadForIdentity()
    subscription.reloadForIdentity()
  })
  const usage = createUsageApi(core.plugins, core.computeService, { storage, identity, getNow })
  const subscription = createSubscriptionApi(core.plugins, core.accountService, {
    storage,
    identity,
    storeName: store.name,
  })
  runInBackground(subscription.refresh(), reportFailure)
  const storePurchases = createStorePurchases({
    plugins: core.plugins,
    service: core.accountService,
    store,
    subscription,
    usage,
  })
  return { storage, identity, usage, subscription, purchases: storePurchases }
}
