import { onScopeDispose, ref } from 'vue'
import { formatErrorMessage, type PluginIdentity, type PluginSettings } from '@numen/plugin-sdk'
import { getCurrentDate, runInBackground, win } from '@numen/ui'
import type { SubscriptionClient } from '../api/subscription'
import type { SubscriptionStatus } from '../lib/subscriptionView'
import { subscriptionClient } from '../api/wire'
import { clearAccount, createAccount, type SubscriptionAccount } from './subscriptionAccount'
import { createSubscriptionActions } from './subscriptionActions'
import { createKeyLink } from './subscriptionKey'
import { createRequestIds, type RequestIds } from './requestIds'
import { createSubscriptionReader, type SubscriptionReader } from './subscriptionReader'
import { createPoller, GLOBAL_TIMER, type Timer } from './polling'

/** The wait before the next read by the last status; null reads again only when the window is shown again. */
type RefreshMs = Readonly<Record<'noIdentity' | 'ready' | 'unreachable', number | null>>

const REFRESH_MS: RefreshMs = { noIdentity: 3000, ready: null, unreachable: 30_000 }
const WAKE_GAP_MS = 10_000
const SERVER_SETTING = 'server'

const getRefreshDelay = (status: SubscriptionStatus, refreshMs: RefreshMs): number | null => {
  if (status === 'ready') return refreshMs.ready
  return refreshMs[status === 'noIdentity' ? 'noIdentity' : 'unreachable']
}

/** Calls the listener each time the window gets the focus or becomes visible, until the returned function is called. */
type OnWake = (listener: () => void) => () => void

const onWindowWake: OnWake = (listener) => {
  const onVisible = (): void => {
    if (win.document.visibilityState === 'visible') listener()
  }
  win.addEventListener('focus', listener)
  win.document.addEventListener('visibilitychange', onVisible)
  return () => {
    win.removeEventListener('focus', listener)
    win.document.removeEventListener('visibilitychange', onVisible)
  }
}

/**
 * Takes whether this device has an identity as the status of the sync says it. An identity that the account shown does
 * not match drops the reads in flight, and a deleted one clears the account at once. It answers whether the account must
 * be read again.
 */
function applyIdentity(
  hasIdentity: boolean,
  account: SubscriptionAccount,
  reader: SubscriptionReader,
): boolean {
  if (hasIdentity !== (account.status.value === 'noIdentity')) return false
  reader.reset()
  if (!hasIdentity) clearAccount(account)
  return true
}

/**
 * refreshMs is the wait before the next read by the last status; settings hold the server address the card reads and
 * follows. onWake tells when the window is focused or shown again, and getTime is the clock of the gap between such reads.
 */
export interface SubscriptionSessionOptions {
  readonly client?: SubscriptionClient | undefined
  readonly openExternal: PluginIdentity['openExternal']
  readonly refreshMs?: RefreshMs | undefined
  readonly settings?: Pick<PluginSettings, 'get' | 'onChange'> | undefined
  readonly isPaused?: (() => boolean) | undefined
  readonly timer?: Timer | undefined
  readonly onWake?: OnWake | undefined
  readonly getTime?: (() => number) | undefined
  readonly requestIds?: RequestIds | undefined
}

/**
 * The account of the card as the server tells it: it reads it when the card opens, again when the window is
 * shown again, and on a timer only while there is no identity or the read failed; it changes the plan or opens the portal.
 */
export function useSubscriptionSession(options: SubscriptionSessionOptions) {
  const {
    client = subscriptionClient,
    openExternal,
    refreshMs = REFRESH_MS,
    settings,
    timer = GLOBAL_TIMER,
    onWake = onWindowWake,
    getTime = () => getCurrentDate().getTime(),
    requestIds = createRequestIds(),
  } = options
  const account = createAccount()
  const server = ref(settings?.get<string>(SERVER_SETTING) ?? '')
  const waiting = ref(false)
  const reader = createSubscriptionReader(client, account)
  const key = createKeyLink(client, reader, requestIds)
  const mutations = createSubscriptionActions({ client, account, reader, requestIds, openExternal })
  let readAt = Number.NEGATIVE_INFINITY

  async function refresh(): Promise<void> {
    if (options.isPaused?.() === true) return
    readAt = getTime()
    const before = account.status.value
    const wasFailing = before === 'unreachable' || before === 'failed'
    if ((await reader.refresh()) && wasFailing) mutations.problem.value = ''
  }

  function reportProblem(failure: unknown): void {
    mutations.problem.value = formatErrorMessage(failure)
  }

  const getDelay = (): number | null => getRefreshDelay(account.status.value, refreshMs)
  const poller = createPoller({ timer, delayMs: () => getDelay() ?? 0, onFail: reportProblem })

  function schedule(): void {
    if (getDelay() !== null) poller.runAgain(tick)
  }

  /** Reads again after a wait, also after a read that threw; a read is skipped while the card waits on something else. */
  async function tick(): Promise<void> {
    try {
      if (!waiting.value) await refresh()
    } finally {
      schedule()
    }
  }

  /** Reads the subscription, and again after a wait while the status asks for one. */
  async function load(): Promise<void> {
    try {
      await refresh()
    } finally {
      schedule()
    }
  }

  const stopWake = onWake(() => {
    if (waiting.value || getTime() - readAt < WAKE_GAP_MS) return
    runInBackground(load(), reportProblem)
  })

  const followServer = settings?.onChange<string>(SERVER_SETTING, (address) => {
    reader.reset()
    account.status.value = 'loading'
    mutations.problem.value = ''
    server.value = address
    runInBackground(load(), reportProblem)
  })

  onScopeDispose(() => {
    poller.stop()
    stopWake()
    followServer?.dispose()
  })

  return {
    account,
    server,
    waiting,
    problem: mutations.problem,
    plansProblem: reader.problems.plans,
    failure: reader.problems.read,
    key,
    actions: {
      load,
      applyIdentity: (hasIdentity: boolean) => applyIdentity(hasIdentity, account, reader),
      readIfReachable: reader.readIfReachable,
      openPlans: reader.openPlans,
      ...mutations.actions,
    },
  }
}
