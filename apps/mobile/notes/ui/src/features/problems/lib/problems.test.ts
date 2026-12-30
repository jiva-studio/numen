import { describe, expect, it } from 'vitest'
import type { HealthLine } from '@/entities/plugin-health'
import type { Subscription } from '@/entities/subscription'
import { getProblems, type ProblemSources } from './problems'

const NOTHING: ProblemSources = {
  syncProblem: '',
  isVaultSynced: false,
  identity: { accountFingerprint: '3F2A', deviceFingerprint: '1234', isBackedUp: true },
  subscription: undefined,
  isSubscriptionConfirmed: false,
  health: [],
}

const NOT_BACKED_UP = { accountFingerprint: '3F2A', deviceFingerprint: '1234', isBackedUp: false }

const createSubscription = (state: Subscription['state']): Subscription => ({
  planId: 'plus-year',
  date: '2027-04-12T00:00:00Z',
  usedBytes: 2 ** 30,
  quotaBytes: 20 * 2 ** 30,
  state,
  isCanceled: false,
  store: '',
})

const createLine = (key: string, severity: HealthLine['severity'] = 'error'): HealthLine => ({
  id: `org.example.plugin/${key}`,
  key,
  text: `the text of ${key}`,
  severity,
})

const NEEDED = createLine('subscription-needed')
const FULL = createLine('storage-full-0a1b2c3d')
const CONFLICTS = createLine('conflicts-0a1b2c3d', 'warning')
const SIGN_IN = createLine('sign-in-failed')
const SYNC_FAILED = createLine('sync-failed', 'warning')

const listIds = (sources: Partial<ProblemSources>): string[] =>
  getProblems({ ...NOTHING, ...sources }).map((one) => one.id)

describe('the problems of the phone', () => {
  it('are none while everything works', () => {
    expect(listIds({ subscription: createSubscription('active') })).toStrictEqual([])
  })

  it('put what stops something before what does not', () => {
    expect(
      listIds({
        syncProblem: 'no network',
        identity: NOT_BACKED_UP,
        subscription: createSubscription('expired'),
        health: [CONFLICTS, FULL],
      }),
    ).toStrictEqual(['subscription/ended', 'sync/problem', FULL.id, 'identity/backup', CONFLICTS.id])
  })

  it.each([
    [{ subscription: createSubscription('expired') }, 'Changes stay on this device'],
    [{ subscription: createSubscription('paymentFailed') }, 'The payment did not go through'],
    [{ subscription: createSubscription('onHold') }, 'The payment did not go through'],
    [{ syncProblem: 'no answer' }, 'The cloud vaults could not be listed'],
  ])('have a short reason besides the full text: %o', (sources, reason) => {
    const [problem] = getProblems({ ...NOTHING, ...sources })

    expect(problem.reason).toBe(reason)
    expect(problem.detail).not.toBe('')
  })

  it('contain a text of two plugins once', () => {
    const again = { ...FULL, id: 'org.example.other/storage-full' }

    expect(listIds({ health: [FULL, again] })).toStrictEqual([FULL.id])
  })
})

describe('the missing backup of the identity', () => {
  it.each(['active', 'cancelled', 'paymentFailed', 'onHold', 'expired'] as const)(
    'is a problem with a subscription that is %s',
    (state) => {
      const subscription = createSubscription(state)

      expect(listIds({ identity: NOT_BACKED_UP, subscription })).toContain('identity/backup')
    },
  )

  it.each([
    ['is not known', undefined],
    ['is known to be none', null],
  ])('is a problem with a synced vault when the subscription %s', (_when, subscription) => {
    expect(listIds({ identity: NOT_BACKED_UP, subscription, isVaultSynced: true })).toStrictEqual([
      'identity/backup',
    ])
  })

  it.each([
    ['is not known', undefined],
    ['is known to be none', null],
  ])('is no problem without a synced vault when the subscription %s', (_when, subscription) => {
    expect(listIds({ identity: NOT_BACKED_UP, subscription })).toStrictEqual([])
  })

  it.each([
    ['is backed up', NOTHING.identity],
    ['is not known', undefined],
    ['does not exist', null],
  ])('is no problem when the identity %s', (_when, identity) => {
    const subscription = createSubscription('active')

    expect(listIds({ identity, subscription, isVaultSynced: true })).toStrictEqual([])
  })
})

describe('the subscription that Numen Sync says is needed', () => {
  it.each(['expired', 'onHold', 'paymentFailed'] as const)(
    'is told by the state of the subscription when it is %s',
    (state) => {
      const problems = getProblems({
        ...NOTHING,
        subscription: createSubscription(state),
        health: [NEEDED],
      })

      expect(problems.map((one) => one.section)).toStrictEqual(['subscription'])
      expect(problems[0]?.id).not.toBe(NEEDED.id)
    },
  )

  it('has no entry after a read of an active subscription', () => {
    const subscription = createSubscription('active')

    expect(
      listIds({ subscription, isSubscriptionConfirmed: true, health: [NEEDED] }),
    ).toStrictEqual([])
  })

  it.each([
    ['is not known', undefined],
    ['was active before a read that failed', createSubscription('active')],
    ['is known to be none', null],
  ])('is told by Numen Sync when the subscription %s', (_when, subscription) => {
    expect(getProblems({ ...NOTHING, subscription, health: [NEEDED] })).toMatchObject([
      { id: NEEDED.id, title: NEEDED.text, section: 'subscription' },
    ])
  })
})

describe('a stopped sync', () => {
  it('has one entry, with its cause', () => {
    expect(listIds({ syncProblem: 'no answer', health: [SYNC_FAILED, SIGN_IN] })).toStrictEqual([
      SIGN_IN.id,
    ])
  })

  it('has the reason of the failed listing when a round failed too', () => {
    expect(listIds({ syncProblem: 'no answer', health: [SYNC_FAILED] })).toStrictEqual([
      'sync/problem',
    ])
  })

  it('has the entry of the failed round when the listing works', () => {
    expect(listIds({ health: [SYNC_FAILED] })).toStrictEqual([SYNC_FAILED.id])
  })

  it('does not hide a problem with another cause', () => {
    expect(listIds({ syncProblem: 'no answer', health: [CONFLICTS] })).toStrictEqual([
      'sync/problem',
      CONFLICTS.id,
    ])
  })
})
