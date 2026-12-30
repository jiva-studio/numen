/** The subscription in the stories and tests of the home screen, read through the real client from a plugin in memory. */
import { createSubscriptionApi } from '@/entities/subscription'
import type { IdentityApi } from '@/entities/identity'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { createPluginFetch } from '@/shared/testing/pluginFetch'
import { createSubscription, PLANS } from './settings/phone'

/** The answer of Numen Account while the person did not choose the account server. */
const NOT_CHOSEN = { ...createSubscription('none'), isChosen: false }

/** The subscription in the phase the account server gives; without one the person did not choose the server. */
export function createStorySubscription(
  identity: Pick<IdentityApi, 'getIdentity'>,
  phase?: Parameters<typeof createSubscription>[0],
) {
  const plugin = createPluginFetch({
    GetSubscription: phase === undefined ? NOT_CHOSEN : createSubscription(phase),
    ListPlans: { plans: PLANS },
  })
  const plugins = createPluginCaller('http://127.0.0.1:41234', 't0ken', plugin.fetch)
  return createSubscriptionApi(plugins, 'test.account.service', {
    storeName: 'googlePlay',
    storage: createMemoryStorage(),
    identity,
  })
}
