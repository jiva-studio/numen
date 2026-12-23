import { getNow } from '@numen/ui'
import { createIdentityApi } from '@/entities/identity'
import { createSubscriptionApi } from '@/entities/subscription'
import { createUsageApi } from '@/entities/usage'
import { createStorePurchases } from '@/features/store-purchase'
import type { MobileClients } from '@/shared/api/clients'
import { createDevicePreferences } from '@/shared/api/devicePreferences'
import { createPlayBillingApi } from '@/shared/api/playBilling'
import type { PluginCaller } from '@/shared/api/pluginService'

/**
 * Creates the calls of the identity and what the phone keeps for it in its storage: the usage of the allowance, the
 * subscription and the purchases of it. The first two start to load at once, and load again after each call that may
 * change the identity.
 */
export function createIdentityApis(
  clients: MobileClients,
  core: {
    readonly plugins: PluginCaller
    readonly accountService: string
    readonly computeService: string
  },
) {
  const storage = createDevicePreferences()
  const identity = createIdentityApi(clients.identity, () => {
    usage.reloadForIdentity()
    subscription.reloadForIdentity()
  })
  const usage = createUsageApi(core.plugins, core.computeService, { storage, identity, getNow })
  const subscription = createSubscriptionApi(core.plugins, core.accountService, {
    storage,
    identity,
  })
  const storePurchases = createStorePurchases({
    plugins: core.plugins,
    service: core.accountService,
    play: createPlayBillingApi(),
    subscription,
    usage,
  })
  return { storage, identity, usage, subscription, purchases: storePurchases }
}
