import { describe, expect, it } from 'vitest'
import type { HealthLine } from '@/entities/plugin-health'
import type { Subscription } from '@/entities/subscription'
import { getAnnouncement, type AnnouncementState } from './announcement'
import type { ProblemSources } from './problems'

const IDENTITY = { accountFingerprint: '3F2A', deviceFingerprint: '1234', isBackedUp: true }
const NOTHING: ProblemSources = {
  syncProblem: '',
  isVaultSynced: false,
  identity: IDENTITY,
  subscription: null,
  isSubscriptionConfirmed: false,
  health: [],
}
const NOT_READ: ProblemSources = { ...NOTHING, identity: null, subscription: undefined }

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

const FULL = createLine('storage-full')
const SIGN_IN = createLine('sign-in-failed')
const NEEDED = createLine('subscription-needed')
const UNREACHABLE = createLine('server-unreachable', 'warning')
const ENDED = { ...NOTHING, subscription: createSubscription('expired') }

function listTitles(launches: readonly (readonly ProblemSources[])[]): readonly string[] {
  const titles: string[] = []
  let announced: AnnouncementState['announced'] = []
  for (const launch of launches) {
    let state: AnnouncementState = { announced, seen: [] }
    for (const sources of launch) {
      const next = getAnnouncement(sources, state)
      state = next.state
      announced = state.announced
      if (next.problem) titles.push(next.problem.title)
    }
  }
  return titles
}

describe('the announcement of a problem', () => {
  it('announces a returned problem after its plugin confirmed the clear at startup', () => {
    const full = { ...NOTHING, health: [FULL] }
    const cleared = { ...NOTHING, clearedHealth: [FULL.id] }
    expect(listTitles([[full], [NOT_READ, cleared, full]])).toStrictEqual([FULL.text, FULL.text])
  })

  it('keeps the announcement of a different problem with the same key', () => {
    const full = { ...NOTHING, health: [FULL] }
    const cleared = { ...NOTHING, clearedHealth: ['org.example.other/' + FULL.key] }
    expect(listTitles([[full], [NOT_READ, cleared, full]])).toStrictEqual([FULL.text])
  })

  it('is made once while the problem lasts, also over several launches', () => {
    const launch = [
      NOT_READ,
      NOTHING,
      { ...NOTHING, health: [FULL] },
      { ...NOTHING, health: [FULL] },
    ]

    expect(listTitles([launch, launch, launch])).toStrictEqual([FULL.text])
  })

  it('is made again when the problem went away and returned', () => {
    const full = { ...NOTHING, health: [FULL] }

    expect(listTitles([[full, NOTHING, full]])).toStrictEqual([FULL.text, FULL.text])
  })

  it('names only the worst of the problems that appear together', () => {
    const both = { ...ENDED, health: [FULL] }

    expect(listTitles([[NOT_READ, both, both]])).toStrictEqual(['Subscription ended'])
  })

  it('is not made for a warning and for an identity without a backup', () => {
    const sources = {
      ...NOTHING,
      identity: { ...IDENTITY, isBackedUp: false },
      isVaultSynced: true,
      health: [createLine('conflicts', 'warning')],
    }

    expect(listTitles([[sources]])).toStrictEqual([])
  })
})

describe('the announcement of an ended subscription', () => {
  it('is made once when Numen Sync and then the account server report it', () => {
    const told = { ...NOTHING, subscription: undefined, health: [NEEDED] }

    expect(listTitles([[told, { ...ENDED, health: [NEEDED] }]])).toStrictEqual([NEEDED.text])
  })

  it('is not made again at a launch that knows the subscription before Numen Sync reports', () => {
    const told = { ...NOTHING, health: [NEEDED] }

    expect(
      listTitles([
        [NOTHING, told],
        [NOTHING, told],
      ]),
    ).toStrictEqual([NEEDED.text])
  })

  it('is made again after a read of an active subscription', () => {
    const active = {
      ...NOTHING,
      subscription: createSubscription('active'),
      isSubscriptionConfirmed: true,
    }

    expect(listTitles([[ENDED], [active], [ENDED]])).toStrictEqual([
      'Subscription ended',
      'Subscription ended',
    ])
  })

  it('is not made again while the subscription is read for another identity', () => {
    expect(listTitles([[ENDED, { ...ENDED, subscription: undefined }, ENDED]])).toStrictEqual([
      'Subscription ended',
    ])
  })
})

describe('the announcement of a stopped sync', () => {
  const failed = { ...NOTHING, syncProblem: 'no answer' }

  it('is made once when the listing fails and then its cause is known', () => {
    expect(listTitles([[failed, { ...failed, health: [SIGN_IN] }]])).toStrictEqual([
      'Sync does not work',
    ])
  })

  it('is made once while the server is not reached, also over several launches', () => {
    const launch = [NOT_READ, failed, { ...failed, health: [UNREACHABLE] }]

    expect(listTitles([launch, launch])).toStrictEqual(['Sync does not work'])
  })

  it('is made again after a launch that listed the synced vaults', () => {
    expect(listTitles([[failed], [NOT_READ, NOTHING], [failed]])).toHaveLength(2)
  })
})
