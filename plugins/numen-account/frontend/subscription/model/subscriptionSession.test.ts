import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import { asFailure, ReportedError } from '@numen/plugin-sdk'
import { useSubscriptionSession, type SubscriptionSessionOptions } from './subscriptionSession'
import {
  ACTIVE_ON_LIGHT,
  createClient,
  createFailure,
  createOpen,
  NEVER,
  PLANS,
  PORTAL_URL,
  type OpenExternal,
} from '../testing/subscriptionModel'
import { createResponse, type SubscriptionResponse } from '../testing/subscriptionCard'

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
})

const NO_IDENTITY = createResponse({ hasIdentity: false, isChosen: false, phase: '' })

const openSession = (
  client: ReturnType<typeof createClient>,
  options: Partial<SubscriptionSessionOptions> = {},
) => {
  const openExternal = createOpen()
  const scope = effectScope()
  const session = scope.run(() =>
    useSubscriptionSession({
      client,
      openExternal,
      refreshMs: NEVER,
      onWake: () => () => undefined,
      ...options,
    }),
  )
  if (session === undefined) throw new Error('the composable did not run')
  return { session, openExternal, stop: () => scope.stop() }
}

const createSettings = (server: string) => {
  let onServerChange: (address: string) => void = () => undefined
  const dispose = vi.fn()
  const settings: NonNullable<SubscriptionSessionOptions['settings']> = {
    get: () => server as never,
    onChange: (_key, listener) => {
      onServerChange = listener as (address: string) => void
      return { dispose }
    },
  }
  return { settings, changeServer: (address: string) => onServerChange(address), dispose }
}

describe('useSubscriptionSession', () => {
  it('shows the server of the settings, and none without settings', () => {
    const { settings } = createSettings('https://sync.example')

    expect(openSession(createClient([])).session.server.value).toBe('')
    expect(openSession(createClient([]), { settings }).session.server.value).toBe(
      'https://sync.example',
    )
  })

  it('shows why the read after a change of the server threw', async () => {
    const { settings, changeServer } = createSettings('')
    const { session, stop } = openSession(createClient([ACTIVE_ON_LIGHT]), {
      settings,
      isPaused: () => {
        throw new ReportedError('paused failure')
      },
    })

    changeServer('https://new.example')
    await vi.advanceTimersByTimeAsync(0)

    expect(session.problem.value).toBe('paused failure')
    stop()
  })

  it('returns whether the server could be read', async () => {
    const client = createClient([ACTIVE_ON_LIGHT])
    const { session, stop } = openSession(client)

    expect(await session.actions.readIfReachable()).toBe(true)

    client.getSubscription.mockRejectedValueOnce(new ReportedError('offline'))
    expect(await session.actions.readIfReachable()).toBe(false)
    stop()
  })
})

describe('the reads of the subscription over time', () => {
  it('reads again once after the wait of the status, also when it was loaded twice', async () => {
    const client = createClient([ACTIVE_ON_LIGHT])
    const { session, stop } = openSession(client, {
      refreshMs: { noIdentity: 200, ready: 1000, unreachable: 5000 },
    })
    await session.actions.load()
    await session.actions.load()
    client.getSubscription.mockClear()

    await vi.advanceTimersByTimeAsync(1000)
    expect(client.getSubscription).toHaveBeenCalledTimes(1)

    client.getSubscription.mockResolvedValue(NO_IDENTITY)
    await session.actions.load()
    client.getSubscription.mockClear()
    await vi.advanceTimersByTimeAsync(200)
    expect(client.getSubscription).toHaveBeenCalledTimes(1)
    stop()
  })

  it('reads nothing while the card waits for a payment', async () => {
    const client = createClient([ACTIVE_ON_LIGHT])
    const { session, stop } = openSession(client, {
      refreshMs: { noIdentity: 200, ready: 1000, unreachable: 5000 },
    })
    await session.actions.load()
    client.getSubscription.mockClear()

    session.waiting.value = true
    await vi.advanceTimersByTimeAsync(1000)
    expect(client.getSubscription).not.toHaveBeenCalled()

    session.waiting.value = false
    await vi.advanceTimersByTimeAsync(1000)
    expect(client.getSubscription).toHaveBeenCalledTimes(1)
    stop()
  })

  it('keeps reading after a read that threw', async () => {
    const client = createClient([NO_IDENTITY])
    let pauses = 0
    const { session, stop } = openSession(client, {
      refreshMs: { noIdentity: 1000, ready: null, unreachable: 1000 },
      isPaused: () => {
        pauses += 1
        if (pauses === 2) throw new Error('the check of the pause failed')
        return false
      },
    })
    await session.actions.load()

    await vi.advanceTimersByTimeAsync(3000)

    expect(pauses).toBeGreaterThanOrEqual(4)
    expect(client.getSubscription).toHaveBeenCalledTimes(pauses - 1)
    stop()
  })

  it('reads no more and stops following the settings after the card is unmounted', async () => {
    const client = createClient([ACTIVE_ON_LIGHT])
    const { settings, dispose } = createSettings('')
    const { session, stop } = openSession(client, {
      settings,
      refreshMs: { noIdentity: 200, ready: 1000, unreachable: 5000 },
    })
    await session.actions.load()
    client.getSubscription.mockClear()

    stop()
    await vi.advanceTimersByTimeAsync(10_000)

    expect(dispose).toHaveBeenCalledTimes(1)
    expect(client.getSubscription).not.toHaveBeenCalled()
  })

  it('reads no more when the card is unmounted before a read is answered', async () => {
    const client = createClient([ACTIVE_ON_LIGHT])
    let answerRead: (answer: SubscriptionResponse) => void = () => undefined
    client.getSubscription.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          answerRead = resolve
        }),
    )
    const { session, stop } = openSession(client, {
      refreshMs: { noIdentity: 200, ready: 500, unreachable: 5000 },
    })

    const loading = session.actions.load()
    stop()
    answerRead(ACTIVE_ON_LIGHT)
    await loading
    client.getSubscription.mockClear()
    await vi.advanceTimersByTimeAsync(5000)

    expect(client.getSubscription).not.toHaveBeenCalled()
  })
})

describe('the problem of an action', () => {
  it('stays after a read, and goes once the server answers again', async () => {
    const client = createClient([ACTIVE_ON_LIGHT])
    const { session, stop } = openSession(client)
    await session.actions.load()
    client.createPortalSession.mockRejectedValueOnce(new ReportedError('portal down'))

    await session.actions.manage()
    await session.actions.load()
    expect(session.problem.value).toBe('portal down')

    client.getSubscription.mockRejectedValueOnce(createFailure('unavailable', 'offline'))
    await session.actions.load()
    expect(session.account.status.value).toBe('unreachable')

    await session.actions.load()
    expect(session.account.status.value).toBe('ready')
    expect(session.problem.value).toBe('')
    stop()
  })

  it('goes with the next change of the plan, and a failed change reads nothing again', async () => {
    const client = createClient([ACTIVE_ON_LIGHT])
    const { session, stop } = openSession(client)
    await session.actions.load()
    client.getSubscription.mockClear()
    client.changePlan.mockRejectedValueOnce(createFailure('internal', 'server error'))

    await session.actions.change('plus')
    expect(session.problem.value).toBe('server error')
    expect(client.getSubscription).not.toHaveBeenCalled()

    await session.actions.change('plus')
    expect(session.problem.value).toBe('')
    stop()
  })
})

describe('the plans of the session', () => {
  it('are read once for an identity, and again after a failed read', async () => {
    const client = createClient([NO_IDENTITY])
    const { session, stop } = openSession(client)
    await session.actions.load()
    expect(session.account.status.value).toBe('noIdentity')
    expect(client.listPlans).not.toHaveBeenCalled()

    client.getSubscription.mockResolvedValue(ACTIVE_ON_LIGHT)
    await session.actions.load()
    await session.actions.load()
    expect(client.listPlans).toHaveBeenCalledTimes(1)

    client.getSubscription.mockRejectedValueOnce(new ReportedError('away'))
    await session.actions.load()
    await session.actions.load()
    expect(client.listPlans).toHaveBeenCalledTimes(2)
    stop()
  })

  it('are a problem when the server sells none', async () => {
    const client = createClient([ACTIVE_ON_LIGHT])
    client.listPlans.mockResolvedValueOnce([])
    const { session, stop } = openSession(client)
    expect(session.problems.plans.value).toBe('')

    await session.actions.load()

    expect(session.problems.plans.value).toBe('The account server sells no plans.')
    stop()
  })

  it('are none when the server cannot list them, and are listed by the next read', async () => {
    const client = createClient([createResponse()])
    client.listPlans.mockRejectedValueOnce(createFailure('unavailable', 'no answer'))
    const { session, stop } = openSession(client)

    await session.actions.load()
    expect(session.account.plans.value).toStrictEqual([])
    expect(session.problems.plans.value).toBe('The plans could not be loaded: no answer')

    await session.actions.load()
    expect(session.account.plans.value).toStrictEqual(PLANS)
    expect(session.problems.plans.value).toBe('')
    stop()
  })

  it('drop the answer of a read started before the plans were opened', async () => {
    let answerEarlyRead: (answer: SubscriptionResponse) => void = () => undefined
    const client = createClient([ACTIVE_ON_LIGHT])
    const { session, stop } = openSession(client)
    await session.actions.load()
    client.getSubscription
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            answerEarlyRead = resolve
          }),
      )
      .mockResolvedValue({ ...ACTIVE_ON_LIGHT, plan: 'plus' })
    const earlyRead = session.actions.readIfReachable()

    await session.actions.openPlans()
    answerEarlyRead(ACTIVE_ON_LIGHT)
    await earlyRead

    expect(session.account.plan.value).toBe('plus')
    expect(session.account.plans.value).toStrictEqual(PLANS)
    stop()
  })
})

describe('the portal', () => {
  it('opens at the address the server gives in the browser', async () => {
    const { session, openExternal, stop } = openSession(createClient([ACTIVE_ON_LIGHT]))
    await session.actions.load()

    await session.actions.manage()

    expect(openExternal).toHaveBeenCalledExactlyOnceWith(PORTAL_URL)
    expect(session.problem.value).toBe('')
    stop()
  })

  it('opens no browser when the server gives no address, and shows why', async () => {
    const client = createClient([ACTIVE_ON_LIGHT])
    client.createPortalSession.mockRejectedValue(
      createFailure('failed_precondition', 'the account has no active subscription to change'),
    )
    const { session, openExternal, stop } = openSession(client)
    await session.actions.load()

    await session.actions.manage()

    expect(openExternal).not.toHaveBeenCalled()
    expect(session.problem.value).toBe('the account has no active subscription to change')
    stop()
  })

  it('shows why the browser did not open', async () => {
    const openExternal = vi.fn<OpenExternal>(() =>
      Promise.resolve(
        asFailure({ error: 'permissionDenied' as const, message: 'missing permission: link:open' }),
      ),
    )
    const { session, stop } = openSession(createClient([ACTIVE_ON_LIGHT]), { openExternal })
    await session.actions.load()

    await session.actions.manage()

    expect(session.problem.value).toBe('Numen Account may not open the browser.')
    stop()
  })
})
