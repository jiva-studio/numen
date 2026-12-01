import { onScopeDispose, ref } from 'vue'
import {
  asFailure,
  asValue,
  type Failure,
  type PluginContext,
  type PluginSettings,
  type Result,
} from '@numen/plugin-sdk'
import { runInBackground } from '@numen/ui'
import {
  getFailureCode,
  type LinkRefusal,
  type SubscriptionClient,
  type SubscriptionResponse,
} from '../api/subscription'
import { subscriptionClient } from '../api/wire'
import { WORDS as words } from '../words'
import { applyAnswer, createAccount, getMessage } from './subscriptionAccount'

const REFRESH_MS = { noIdentity: 3000, ready: 10_000, unreachable: 30_000 } as const
const SERVER_SETTING = 'server'

type LinkKeyError = LinkRefusal | 'emptyKey' | 'failed'

type LinkKeyResult = Result<null, Failure<LinkKeyError>>

function getLinkKeyText(refusal: LinkRefusal, retryAfterSeconds: number): string {
  return refusal === 'tooManyAttempts' ? words.tooManyAttempts(retryAfterSeconds) : words[refusal]
}

const normalizeKey = (typed: string): string => typed.replace(/[\s-]/g, '').toUpperCase()

/** refreshMs is the wait before the next read by the last status; settings hold the server address the card reads and follows. */
export interface SubscriptionSessionOptions {
  readonly client?: SubscriptionClient | undefined
  readonly openExternal: PluginContext['identity']['openExternal']
  readonly refreshMs?: Readonly<Record<'noIdentity' | 'ready' | 'unreachable', number>> | undefined
  readonly settings?: Pick<PluginSettings, 'get' | 'onChange'> | undefined
  readonly isPaused?: (() => boolean) | undefined
}

/**
 * The account of the card as the server tells it: it reads it, keeps reading it so the card follows the
 * identity, the server and the payment, and changes the plan or opens the portal.
 */
export function useSubscriptionSession(options: SubscriptionSessionOptions) {
  const { client = subscriptionClient, openExternal, refreshMs = REFRESH_MS, settings } = options
  const account = createAccount()
  const server = ref(settings?.get<string>(SERVER_SETTING) ?? '')
  const waiting = ref(false)
  const problem = ref('')
  const typedKey = ref('')
  const keyProblem = ref('')
  const isLinking = ref(false)
  const isUnlinking = ref(false)
  let readVersion = 0
  let catalogVersion = 0
  const plansProblem = ref('')
  let refreshTimer: ReturnType<typeof setTimeout> | undefined
  let isDisposed = false

  async function read(): Promise<void> {
    const version = readVersion
    const answer = await client.getSubscription()
    if (version !== readVersion) return
    await applySubscription(answer)
  }

  function hasBillingChange(answer: SubscriptionResponse): boolean {
    return (
      account.phase.value !== answer.phase ||
      account.plan.value !== answer.plan ||
      account.billing.value.role !== answer.role ||
      account.billing.value.isTrial !== answer.isTrial
    )
  }

  function clearCatalog(): void {
    catalogVersion++
    account.plans.value = []
    plansProblem.value = ''
  }

  async function applySubscription(
    answer: SubscriptionResponse,
    shouldReloadPlans = false,
  ): Promise<void> {
    if (
      shouldReloadPlans ||
      !answer.hasIdentity ||
      account.status.value !== 'ready' ||
      hasBillingChange(answer)
    )
      clearCatalog()
    applyAnswer(account, answer)
    if (answer.hasIdentity && account.plans.value.length === 0) await loadPlans()
  }

  async function loadPlans(): Promise<void> {
    const version = ++catalogVersion
    try {
      const plans = await client.listPlans()
      if (version !== catalogVersion) return
      account.plans.value = plans
      plansProblem.value = account.plans.value.length === 0 ? words.noPlans : ''
    } catch (failure) {
      if (version !== catalogVersion) return
      account.plans.value = []
      plansProblem.value = words.plansNotLoaded(getMessage(failure))
    }
  }

  async function refresh(): Promise<void> {
    if (options.isPaused?.() === true) return
    const before = account.status.value
    const version = readVersion
    try {
      await read()
    } catch {
      if (version === readVersion) account.status.value = 'unreachable'
      return
    }
    if (before === 'unreachable') problem.value = ''
  }

  function reportProblem(failure: unknown): void {
    problem.value = getMessage(failure)
  }

  function scheduleRefresh(): void {
    clearTimeout(refreshTimer)
    refreshTimer = undefined
    if (isDisposed) return
    const wait =
      account.status.value === 'ready'
        ? refreshMs.ready
        : refreshMs[account.status.value === 'noIdentity' ? 'noIdentity' : 'unreachable']
    refreshTimer = setTimeout(() => runInBackground(tick(), reportProblem), wait)
  }

  async function tick(): Promise<void> {
    if (!waiting.value) await refresh()
    scheduleRefresh()
  }

  /** Reads the subscription and keeps reading it, so the card follows the identity, the server and the payment. */
  async function load(): Promise<void> {
    try {
      await refresh()
    } finally {
      scheduleRefresh()
    }
  }

  async function readIfReachable(): Promise<boolean> {
    try {
      await read()
      return true
    } catch {
      return false
    }
  }

  async function change(offer: string): Promise<void> {
    problem.value = ''
    try {
      const version = readVersion
      const answer = await client.changePlan(offer)
      if (version !== readVersion) return
      readVersion++
      await applySubscription(answer, true)
    } catch (failure) {
      const code = getFailureCode(failure)
      if (code === 'already_exists' || code === 'failed_precondition') await readIfReachable()
      problem.value = getMessage(failure)
    }
  }

  async function linkKey(typed: string): Promise<LinkKeyResult> {
    const key = normalizeKey(typed)
    if (key === '') return asFailure({ error: 'emptyKey', message: words.keyIsEmpty })
    try {
      const version = readVersion
      const answer = await client.linkSubscription(key)
      if (answer.refusal !== undefined) {
        const message = getLinkKeyText(answer.refusal, answer.retryAfterSeconds ?? 0)
        return asFailure({ error: answer.refusal, message })
      }
      if (version === readVersion) {
        readVersion++
        await applySubscription(answer.subscription, true)
      }
      return asValue(null)
    } catch (failure) {
      return asFailure({ error: 'failed', message: getMessage(failure) })
    }
  }

  async function submitKey(): Promise<void> {
    if (isLinking.value) return
    isLinking.value = true
    try {
      const outcome = await linkKey(typedKey.value)
      keyProblem.value = outcome.ok ? '' : outcome.error.message
      if (outcome.ok) typedKey.value = ''
    } finally {
      isLinking.value = false
    }
  }

  async function unlink(): Promise<void> {
    if (
      account.status.value !== 'ready' ||
      isUnlinking.value ||
      account.billing.value.actions?.includes('unlink') !== true
    )
      return
    const version = readVersion
    isUnlinking.value = true
    problem.value = ''
    try {
      const answer = await client.unlinkSubscription()
      if (version !== readVersion) return
      readVersion++
      await applySubscription(answer, true)
    } catch (failure) {
      if (version !== readVersion) return
      const recoveryVersion = ++readVersion
      await readIfReachable()
      if (recoveryVersion === readVersion) problem.value = getMessage(failure)
    } finally {
      isUnlinking.value = false
    }
  }

  async function manage(): Promise<void> {
    problem.value = ''
    try {
      const opened = await openExternal(await client.createPortalSession())
      if (!opened.ok) problem.value = words.pageNotOpened[opened.error.error]
    } catch (failure) {
      problem.value = getMessage(failure)
    }
  }

  async function openPage(url: string): Promise<void> {
    problem.value = ''
    try {
      const opened = await openExternal(url)
      if (!opened.ok) problem.value = words.pageNotOpened[opened.error.error]
    } catch (failure) {
      problem.value = getMessage(failure)
    }
  }

  const followServer = settings?.onChange<string>(SERVER_SETTING, (address) => {
    readVersion++
    clearCatalog()
    account.status.value = 'loading'
    problem.value = ''
    server.value = address
    runInBackground(load(), reportProblem)
  })

  onScopeDispose(() => {
    isDisposed = true
    clearTimeout(refreshTimer)
    followServer?.dispose()
  })

  return {
    account,
    server,
    waiting,
    problem,
    plansProblem,
    key: { typed: typedKey, problem: keyProblem, isLinking, link: linkKey, submit: submitKey },
    actions: { load, readIfReachable, change, manage, unlink, openPage },
  }
}
