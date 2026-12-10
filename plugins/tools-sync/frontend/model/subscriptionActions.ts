import { ref } from 'vue'
import { formatErrorMessage, type PluginIdentity } from '@numen/plugin-sdk'
import { getFailureCode, type SubscriptionClient } from '../api/subscription'
import { WORDS as words } from '../words'
import type { SubscriptionAccount } from './subscriptionAccount'
import type { RequestIds } from './requestIds'
import type { SubscriptionReader } from './subscriptionReader'

export interface SubscriptionActionsOptions {
  readonly client: SubscriptionClient
  readonly account: SubscriptionAccount
  readonly reader: SubscriptionReader
  readonly requestIds: RequestIds
  readonly openExternal: PluginIdentity['openExternal']
}

/**
 * What the person does to the subscription; `problem` holds what the last action could not do, and `isChanging` is
 * true while a change of the plan waits for the server.
 */
export function createSubscriptionActions(options: SubscriptionActionsOptions) {
  const { client, account, reader, requestIds, openExternal } = options
  const problem = ref('')
  const isUnlinking = ref(false)
  const isChanging = ref(false)

  async function change(offer: string): Promise<void> {
    if (isChanging.value || isUnlinking.value) return
    isChanging.value = true
    problem.value = ''
    const asked = reader.getVersion()
    try {
      const changed = await client.changePlan(offer, requestIds.getRequestId(`change:${offer}`))
      requestIds.endAction()
      await reader.applyIfCurrent(asked, changed)
    } catch (failure) {
      if (asked !== reader.getVersion()) return
      const code = getFailureCode(failure)
      if (code === 'already_exists' || code === 'failed_precondition')
        await reader.readIfReachable()
      problem.value = formatErrorMessage(failure)
    } finally {
      isChanging.value = false
    }
  }

  async function unlink(): Promise<void> {
    if (
      account.status.value !== 'ready' ||
      isUnlinking.value ||
      isChanging.value ||
      account.billing.value.actions?.includes('unlink') !== true
    )
      return
    const asked = reader.getVersion()
    isUnlinking.value = true
    problem.value = ''
    try {
      const released = await client.unlinkSubscription(requestIds.getRequestId('unlink'))
      requestIds.endAction()
      await reader.applyIfCurrent(asked, released)
    } catch (failure) {
      if (asked !== reader.getVersion()) return
      if (await reader.recover()) problem.value = formatErrorMessage(failure)
    } finally {
      isUnlinking.value = false
    }
  }

  async function open(getUrl: () => Promise<string> | string): Promise<void> {
    problem.value = ''
    try {
      const opened = await openExternal(await getUrl())
      if (!opened.ok) problem.value = words.pageNotOpened[opened.error.error]
    } catch (failure) {
      problem.value = formatErrorMessage(failure)
    }
  }

  return {
    problem,
    isChanging,
    actions: {
      change,
      unlink,
      manage: (): Promise<void> => open(() => client.createPortalSession()),
      openPage: (url: string): Promise<void> => open(() => url),
    },
  }
}
