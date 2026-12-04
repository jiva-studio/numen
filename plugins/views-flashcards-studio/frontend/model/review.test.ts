// @vitest-environment jsdom
/**
 * The review of one vault, as the window opens it and closes it.
 *
 * What a screen took up is declared beside the screen and released when the
 * screen is left. The round trip below names none of those holdings: it walks
 * everything the review hands out and compares it against the opening. So a
 * collaborator left un-forgotten fails it whether or not anybody remembered
 * to write a case for it.
 */
import { createNotices } from '../decks'
import { effectScope, isRef } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { ConnectionHost } from '@numen/plugin-sdk'
import { createMockNoticeHost } from '@numen/plugin-sdk/testing'
import { ApiFailure } from '../api/failure'

const wire = vi.hoisted(() => {
  /** A stream that stays open, so nothing the window follows ever ends. */
  async function* waits(): AsyncGenerator<never> {
    await new Promise<never>(() => undefined)
  }

  /** A stream that delivers what the test sends it, and stays open between sends. */
  const createChannel = () => {
    const queue: unknown[] = []
    let wake: (() => void) | null = null
    return {
      send(item: unknown) {
        queue.push(item)
        wake?.()
        wake = null
      },
      async *read(): AsyncGenerator<unknown> {
        for (;;) {
          while (queue.length) yield queue.shift()
          await new Promise<void>((isDone) => {
            wake = isDone
          })
        }
      },
    }
  }

  return {
    waits,
    createChannel,
    reloads: createChannel(),
    /** Whether a count stays on its way until the window ends it. */
    isCountPending: false,
    /** Whether the count names the vault's own numbers, after the list. */
    isVaultCounted: true,
    counts: [] as AbortSignal[],
    requestedDays: [] as { vault: string; from: string; to: string }[],
    requestedPresets: [] as unknown[],
    requestedNotes: [] as unknown[],
    responses: [] as { cardId: string }[],
    takenBack: [] as unknown[],
    scrolled: [] as boolean[],
    opened: { unwritten: [] as string[], skipped: 0 },
    isStartRefused: false,
    requestedSessions: [] as unknown[],
  }
})

/** One vault with cards due, so every screen has something to hold. */
const VAULT = {
  id: 'roots',
  name: 'Roots',
  path: '/vaults/Roots',
  reviewCards: 2,
  due: 2,
  new: 0,
  decks: [{ deck: 'decks/Suffixes.md', reviewCards: 2, due: 2, new: 0, learned: 0, unbegun: 0 }],
  presets: [],
  unread: '',
  isIndexing: false,
}

vi.mock('../api/client', async (original) => ({
  ...(await original<typeof import('../api/client')>()),
  reviewService: {
    watchCardsDue: async function* (_: unknown, how?: { signal?: AbortSignal }) {
      const signal = how?.signal ?? new AbortController().signal
      wire.counts.push(signal)
      yield { day: '2026-04-02', vaults: [VAULT] }
      if (wire.isVaultCounted) yield { day: '', vaults: [], counted: VAULT }
      if (!wire.isCountPending) return
      await new Promise<never>((_, fail) => {
        signal.addEventListener('abort', () => fail(new Error('the count was ended')))
      })
    },
    watchReloads: () => wire.reloads.read(),
    listReviewDays: async (request: { vault: string; from: string; to: string }) => {
      wire.requestedDays.push(request)
      return {
        days: [
          {
            day: '2026-04-01',
            reviewed: 3,
            again: 1,
            hard: 0,
            good: 2,
            easy: 0,
            tested: 3,
            recalled: 2,
          },
        ],
        due: [{ day: '2026-04-03', reviewed: 1 }],
        streak: 4,
        reviewed: 3,
      }
    },
    getVaultDeckPreset: async (request: unknown) => {
      wire.requestedPresets.push(request)
      return { preset: undefined }
    },
    getDeckNeighborhood: async (request: unknown) => {
      wire.requestedNotes.push(request)
      return {
        notes: [
          {
            address: 'Prefixes',
            path: 'notes/Prefixes.md',
            title: 'Prefixes',
            body: 'A word before the word.',
            label: '',
            hasPoints: true,
            isAmbiguous: false,
          },
        ],
        unread: 0,
      }
    },
    startSession: async (request: unknown) => {
      wire.requestedSessions.push(request)
      if (wire.isStartRefused) {
        throw new ApiFailure({ code: 'failed_precondition', message: 'the vault is closing' })
      }
      return {
        run: 'run-1',
        cards: [
          {
            deck: 'decks/Suffixes.md',
            section: 'Suffixes',
            cardId: 'mark-1',
            template: 'front',
            heading: '-ness',
            front: '-ness',
            back: 'the state of being',
            seen: false,
            intervals: undefined,
          },
        ],
        ...wire.opened,
      }
    },
    recordReview: async (request: { cardId: string }) => {
      wire.responses.push(request)
      return { answer: 'answer-1' }
    },
    undoReview: async (request: unknown) => {
      wire.takenBack.push(request)
      return {}
    },
  },
}))

const { useReview } = await import('./review')
const { createVaultCounts } = await import('../decks')
const { mountEmptyView } = await import('../session/model/views')

type Review = ReturnType<typeof useReview>

/** The notice host of the most recently opened review. */
let notices = createMockNoticeHost()

/** The connections of the plugin, which only the conversation view the review mounts calls. */
const connections: ConnectionHost = {
  call: async function* () {
    yield* []
    return { ok: false, error: { error: 'noConnection', message: 'no row', failures: [] } }
  },
}

/** The links of the vault, of which the notes of these decks have none. */
const relations = { resolveLinks: () => Promise.resolve([]) }

/** The callback the most recently opened review calls to return to the vaults. */
let goToVaults = vi.fn()

const settle = () => new Promise((isDone) => setTimeout(isDone, 0))

/** What ends each review a test opened, and the counting under it. */
const closers: (() => void)[] = []

const openReview = async ({ isPageDrawn = true } = {}) => {
  notices = createMockNoticeHost()
  goToVaults = vi.fn()
  const counts = createVaultCounts(createNotices(createMockNoticeHost()))
  const scope = effectScope()
  const review = scope.run(() =>
    useReview({
      vault: 'roots',
      counts,
      notices: createNotices(notices),
      connections,
      relations,
      mountView: mountEmptyView,
      goToVaults,
      getViewport: () => ({
        screen: window.screen.width,
        page: document.documentElement.clientWidth,
      }),
    }),
  ) as Review
  if (isPageDrawn) {
    review.notesPage.value = { scrollPage: (back: boolean) => wire.scrolled.push(back) }
  }
  const close = () => scope.stop()
  closers.push(close, counts.dispose)
  await settle()
  await settle()
  return { review, close }
}

const openSession = async () => {
  const result = await openReview()
  await result.review.actions.start('decks/Suffixes.md')
  return result.review
}

const shot = (value: unknown): unknown => {
  if (isRef(value)) return shot(value.value)
  if (typeof value === 'function') return null
  if (value instanceof Map) return [...value].map(([key, val]) => [key, shot(val)])
  if (Array.isArray(value)) return value.map(shot)
  if (value && typeof value === 'object') {
    return Object.fromEntries(Object.entries(value).map(([key, val]) => [key, shot(val)]))
  }
  return value
}

const press = async (review: Review, key: string) => {
  const event = new KeyboardEvent('keydown', { key, cancelable: true })
  const isKept = review.onKeyDown(event)
  await settle()
  await settle()
  return { event, isKept }
}

const setWidths = (screen: number, page: number) => {
  Object.defineProperty(window.screen, 'width', { configurable: true, value: screen })
  Object.defineProperty(document.documentElement, 'clientWidth', {
    configurable: true,
    value: page,
  })
}

beforeEach(() => {
  wire.reloads = wire.createChannel()
  wire.isCountPending = false
  wire.isVaultCounted = true
  wire.counts.length = 0
  wire.requestedDays.length = 0
  wire.requestedPresets.length = 0
  wire.requestedNotes.length = 0
  wire.responses.length = 0
  wire.takenBack.length = 0
  wire.scrolled.length = 0
  wire.opened = { unwritten: [], skipped: 0 }
  wire.isStartRefused = false
  wire.requestedSessions.length = 0
})

afterEach(() => {
  for (const close of closers.splice(0)) close()
  Reflect.deleteProperty(window.screen, 'width')
  Reflect.deleteProperty(document.documentElement, 'clientWidth')
})

describe('a person who sat down and returned to the decks', () => {
  it('finds the review as it opened', async () => {
    const { review } = await openReview()
    const asOpened = shot(review)

    await review.actions.start('decks/Suffixes.md')
    review.session.panels.toggleAgent()
    review.session.panels.toggleNotes()
    review.session.state.show()
    await settle()
    await settle()

    await review.actions.leave()
    await settle()
    await settle()

    expect(shot(review)).toStrictEqual(asOpened)
  })

  it('was holding something on the way', async () => {
    const review = await openSession()
    review.session.panels.toggleAgent()
    review.session.panels.toggleNotes()
    await settle()

    expect(review.on.value).toBe('session')
    expect(review.session.state.cards.queue.card.value?.address.cardId).toBe('mark-1')
    expect(review.decks.reviewDays.streak.value).toBe(4)
    expect(review.session.panels.agentPanel.about.value).not.toBeNull()
    expect(review.session.panels.notesPanel.content.notes.value).toHaveLength(1)
  })
})

describe('a review opened on a vault', () => {
  it('ends the counting of the vaults once its own is counted', async () => {
    wire.isCountPending = true
    await openReview()

    expect(wire.counts).toHaveLength(1)
    expect(wire.counts[0]!.aborted).toBe(true)
  })

  it('asks which preset schedules each of its decks', async () => {
    await openReview()

    expect(wire.requestedPresets).toEqual([{ vault: 'roots', deck: 'decks/Suffixes.md' }])
  })

  it('waits for its vault to be counted, and keeps the counting going until it is', async () => {
    wire.isCountPending = true
    wire.isVaultCounted = false
    const { review } = await openReview()

    expect(review.vaultCount.value?.isCounted).toBe(false)
    expect(wire.requestedPresets).toEqual([])
    expect(wire.counts[0]!.aborted).toBe(false)
    expect(wire.requestedDays.map((one) => one.vault)).toEqual(['roots'])
  })

  it('asks for the days the wider of the screen and the page would draw', async () => {
    const askDays = async (screen: number, page: number) => {
      setWidths(screen, page)
      await openReview()
      const { from, to } = wire.requestedDays.at(-1)!
      return { from, to }
    }

    const wideDays = await askDays(2000, 2000)
    expect(await askDays(400, 2000)).toEqual(wideDays)
    expect(await askDays(2000, 400)).toEqual(wideDays)
    expect(await askDays(400, 400)).not.toEqual(wideDays)
  })

  it('goes back to the vaults counting them again', async () => {
    const { review } = await openReview()
    const counted = wire.counts.length

    review.actions.goToVaults()
    await settle()

    expect(goToVaults).toHaveBeenCalledOnce()
    expect(wire.counts).toHaveLength(counted + 1)
  })
})

describe('a deck written underneath the review', () => {
  it('reads the days of its vault again, and nothing once the review is closed', async () => {
    const { close } = await openReview()

    wire.reloads.send({ reload: true })
    await settle()
    await settle()
    expect(wire.requestedDays.map((one) => one.vault)).toEqual(['roots', 'roots'])

    close()
    wire.reloads.send({ reload: true })
    await settle()
    await settle()
    expect(wire.requestedDays).toHaveLength(2)
  })
})

describe('a review closed by the window', () => {
  it('releases the session it was in', async () => {
    const review = await openSession()
    review.session.panels.toggleAgent()
    expect(review.session.panels.agentPanel.about.value).not.toBeNull()

    for (const close of closers.splice(0)) close()

    expect(review.on.value).toBe('decks')
    expect(review.session.state.cards.queue.card.value).toBeNull()
    expect(review.session.panels.agentPanel.about.value).toBeNull()
  })
})

describe('a session sat down to', () => {
  it('says once what it could not act on', async () => {
    wire.opened = { unwritten: ['decks/Suffixes.md'], skipped: 2 }
    await openSession()

    const response = notices.getShown()
    expect(response).toHaveLength(2)
    expect(response.every((one) => one.severity === 'warning')).toBe(true)
    expect(response[0]!.text).toContain('Suffixes')
    expect(response[1]!.text).toContain('2')
  })

  it('names every deck it could not act on, in one line', async () => {
    wire.opened = { unwritten: ['decks/Suffixes.md', 'decks/Prefixes.md'], skipped: 0 }
    await openSession()

    expect(notices.getShown().map((one) => one.text)).toEqual([
      'Not asked from Suffixes, Prefixes: the deck could not be written.',
    ])
  })

  it('says nothing when it could act on everything', async () => {
    const review = await openSession()

    expect(review.on.value).toBe('session')
    expect(notices.getShown()).toHaveLength(0)
  })

  it('reviews all preset decks and reports errors', async () => {
    wire.opened = { unwritten: ['decks/Suffixes.md'], skipped: 0 }
    const { review } = await openReview()
    await settle()

    await review.actions.startPreset('presets/Daily.md')

    expect(review.on.value).toBe('session')
    expect(wire.requestedSessions).toEqual([
      { vault: 'roots', deck: '', preset: 'presets/Daily.md' },
    ])
    expect(notices.getShown().map((one) => one.severity)).toEqual(['warning'])
  })

  it('stays on the decks when a preset’s session cannot be opened', async () => {
    wire.isStartRefused = true
    const { review } = await openReview()
    await settle()

    await review.actions.startPreset('presets/Daily.md')

    expect(review.on.value).toBe('decks')
    expect(notices.getShown().map((one) => one.severity)).toEqual(['error'])
  })

  it('ends the conversation with the card it was about', async () => {
    const review = await openSession()
    review.session.panels.toggleAgent()
    expect(review.session.panels.agentPanel.about.value).not.toBeNull()

    review.session.state.show()
    await review.actions.recordReview('good')

    expect(review.session.panels.agentPanel.about.value).toBeNull()
    expect(review.session.panels.agentPanel.open.value).toBe(false)
  })

  it('is left alone by a deck written underneath it', async () => {
    const review = await openSession()
    const counted = wire.counts.length
    const daysRead = wire.requestedDays.length

    wire.reloads.send({ reload: true })
    await settle()
    await settle()

    expect(review.on.value).toBe('session')
    expect(wire.counts).toHaveLength(counted)
    expect(wire.requestedDays).toHaveLength(daysRead)
  })

  it('stays on the decks when the session cannot be opened', async () => {
    wire.isStartRefused = true
    const review = await openSession()

    expect(review.on.value).toBe('decks')
    expect(notices.getShown().map((one) => one.severity)).toEqual(['error'])
  })

  it('reads the notes of the vault it is on', async () => {
    const review = await openSession()
    review.session.panels.toggleNotes()
    await settle()

    expect(wire.requestedNotes).toEqual([{ vault: 'roots', deck: 'decks/Suffixes.md' }])
  })

  it('opens the conversation on the connections of the plugin, in the vault it is on', async () => {
    const review = await openSession()
    review.session.panels.toggleAgent()

    expect(review.session.panels.agentPanel.open.value).toBe(true)
    expect(review.session.panels.agentPanel.context.value).toMatchObject({
      connections,
      vault: 'roots',
    })
  })
})

describe('the keys of the review', () => {
  it('turn the card over, answer it and take the answer back', async () => {
    const review = await openSession()

    expect((await press(review, ' ')).isKept).toBe(true)
    expect(review.session.state.cards.queue.isAnswerShown.value).toBe(true)

    //     // With the answer displayed, the space bar does nothing for the card and is
    //     // left to the page.
    expect((await press(review, ' ')).isKept).toBe(false)

    await press(review, '3')
    expect(wire.responses).toMatchObject([{ cardId: 'mark-1' }])

    await press(review, 'u')
    expect(wire.takenBack).toHaveLength(1)
    expect(review.session.state.cards.queue.card.value?.address.cardId).toBe('mark-1')
  })

  it('scroll nothing, and break nothing, while no reading is drawn', async () => {
    const { review } = await openReview({ isPageDrawn: false })
    await settle()
    await review.actions.start('decks/Suffixes.md')
    review.session.panels.toggleNotes()
    await settle()
    const faults: unknown[] = []
    const onFault = (event: ErrorEvent) => faults.push(event.error)
    window.addEventListener('error', onFault)

    await press(review, ' ')
    window.removeEventListener('error', onFault)

    expect(faults).toEqual([])
    expect(wire.scrolled).toEqual([])
  })

  it('scroll the reading with the space bar while it is up', async () => {
    const review = await openSession()
    review.session.panels.toggleNotes()
    await settle()

    await press(review, ' ')

    expect(wire.scrolled).toEqual([false])
    expect(review.session.state.cards.queue.isAnswerShown.value).toBe(false)
  })

  it('leave the session for the decks counted again, and the decks for the vaults of the window', async () => {
    const review = await openSession()
    const counted = wire.counts.length
    const daysRead = wire.requestedDays.length

    await press(review, 'Escape')
    expect(review.on.value).toBe('decks')
    expect(wire.counts).toHaveLength(counted + 1)
    expect(wire.requestedDays).toHaveLength(daysRead + 1)

    await press(review, 'Escape')
    expect(goToVaults).toHaveBeenCalledOnce()
  })
})
