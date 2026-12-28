import { computed, ref, shallowRef, type Ref } from 'vue'
import { formatErrorMessage, type PluginIdentity } from '@numen/plugin-sdk'
import { getFailureCode } from '../../api/failure'
import type {
  SubscriptionAction,
  SubscriptionClient,
  SubscriptionResponse,
} from '../api/subscription'
import { t } from '../../lib/t'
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

function createAccountCall(
  options: SubscriptionActionsOptions,
  problem: Ref<string>,
  isChanging: () => boolean,
) {
  const { account, reader, requestIds } = options
  const isRunning = ref(false)

  async function run(
    action: SubscriptionAction,
    send: (requestId: string) => Promise<SubscriptionResponse>,
  ): Promise<void> {
    if (
      account.status.value !== 'ready' ||
      isRunning.value ||
      isChanging() ||
      account.billing.value.actions?.includes(action) !== true
    )
      return
    const asked = reader.getVersion()
    isRunning.value = true
    problem.value = ''
    try {
      const answered = await send(requestIds.getRequestId(action))
      requestIds.endAction()
      await reader.applyIfCurrent(asked, answered)
    } catch (failure) {
      if (asked !== reader.getVersion()) return
      if (await reader.recover()) problem.value = formatErrorMessage(failure)
    } finally {
      isRunning.value = false
    }
  }

  return { isRunning, run }
}

/**
 * What the person does to the subscription; `problem` holds what the last action could not do, a function where the
 * text follows the language, and `isChanging` is true while a change of the plan waits for the server.
 */
export function createSubscriptionActions(options: SubscriptionActionsOptions) {
  const { client, reader, requestIds, openExternal } = options
  const shownProblem = shallowRef<string | (() => string)>('')
  const problem: Ref<string, string | (() => string)> = computed({
    get: () => (typeof shownProblem.value === 'string' ? shownProblem.value : shownProblem.value()),
    set: (next) => {
      shownProblem.value = next
    },
  })
  const isChanging = ref(false)
  const accountCall = createAccountCall(options, problem, () => isChanging.value)
  const isUnlinking = accountCall.isRunning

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

  async function open(getUrl: () => Promise<string> | string): Promise<void> {
    problem.value = ''
    try {
      const opened = await openExternal(await getUrl())
      if (!opened.ok) {
        const { error } = opened.error
        problem.value = () => t(`page.notOpened.${error}`)
      }
    } catch (failure) {
      problem.value = formatErrorMessage(failure)
    }
  }

  return {
    problem,
    isChanging,
    actions: {
      change,
      unlink: () => accountCall.run('unlink', (id) => client.unlinkSubscription(id)),
      resume: () => accountCall.run('resume', (id) => client.resumeSubscription(id)),
      manage: (): Promise<void> => open(() => client.createPortalSession()),
      openPage: (url: string): Promise<void> => open(() => url),
    },
  }
}
