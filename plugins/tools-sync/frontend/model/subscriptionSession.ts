import { onScopeDispose, ref } from 'vue'
import { formatErrorMessage, type PluginIdentity, type PluginSettings } from '@numen/plugin-sdk'
import { runInBackground } from '@numen/ui'
import type { SubscriptionClient } from '../api/subscription'
import { subscriptionClient } from '../api/wire'
import { createAccount } from './subscriptionAccount'
import { createSubscriptionActions } from './subscriptionActions'
import { createKeyLink } from './subscriptionKey'
import { createSubscriptionReader } from './subscriptionReader'
import { createPoller, GLOBAL_TIMER, type Timer } from './polling'

const REFRESH_MS = { noIdentity: 3000, ready: 10_000, unreachable: 30_000 } as const
const SERVER_SETTING = 'server'

/** refreshMs is the wait before the next read by the last status; settings hold the server address the card reads and follows. */
export interface SubscriptionSessionOptions {
  readonly client?: SubscriptionClient | undefined
  readonly openExternal: PluginIdentity['openExternal']
  readonly refreshMs?: Readonly<Record<'noIdentity' | 'ready' | 'unreachable', number>> | undefined
  readonly settings?: Pick<PluginSettings, 'get' | 'onChange'> | undefined
  readonly isPaused?: (() => boolean) | undefined
  readonly timer?: Timer | undefined
}

/**
 * The account of the card as the server tells it: it reads it, keeps reading it so the card follows the
 * identity, the server and the payment, and changes the plan or opens the portal.
 */
export function useSubscriptionSession(options: SubscriptionSessionOptions) {
  const {
    client = subscriptionClient,
    openExternal,
    refreshMs = REFRESH_MS,
    settings,
    timer = GLOBAL_TIMER,
  } = options
  const account = createAccount()
  const server = ref(settings?.get<string>(SERVER_SETTING) ?? '')
  const waiting = ref(false)
  const reader = createSubscriptionReader(client, account)
  const key = createKeyLink(client, reader)
  const subscriptionChanges = createSubscriptionActions({ client, account, reader, openExternal })

  async function refresh(): Promise<void> {
    if (options.isPaused?.() === true) return
    const before = account.status.value
    if ((await reader.refresh()) && before === 'unreachable') subscriptionChanges.problem.value = ''
  }

  function reportProblem(failure: unknown): void {
    subscriptionChanges.problem.value = formatErrorMessage(failure)
  }

  const poller = createPoller({
    timer,
    delayMs: () =>
      account.status.value === 'ready'
        ? refreshMs.ready
        : refreshMs[account.status.value === 'noIdentity' ? 'noIdentity' : 'unreachable'],
    onFail: reportProblem,
  })

  /** Reads again after every wait; a read is skipped while the card waits on something else. */
  async function tick(): Promise<void> {
    if (!waiting.value) await refresh()
    poller.runAgain(tick)
  }

  /** Reads the subscription and keeps reading it, so the card follows the identity, the server and the payment. */
  async function load(): Promise<void> {
    try {
      await refresh()
    } finally {
      poller.runAgain(tick)
    }
  }

  const followServer = settings?.onChange<string>(SERVER_SETTING, (address) => {
    reader.reset()
    account.status.value = 'loading'
    subscriptionChanges.problem.value = ''
    server.value = address
    runInBackground(load(), reportProblem)
  })

  onScopeDispose(() => {
    poller.stop()
    followServer?.dispose()
  })

  return {
    account,
    server,
    waiting,
    problem: subscriptionChanges.problem,
    plansProblem: reader.plansProblem,
    key,
    actions: {
      load,
      readIfReachable: reader.readIfReachable,
      openPlans: reader.openPlans,
      ...subscriptionChanges.actions,
    },
  }
}
