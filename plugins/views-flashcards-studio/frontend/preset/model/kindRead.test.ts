import { describe, expect, it } from 'vitest'
import { usePresetTab } from './kind'
import { StopReason } from '../../lib/stop'
import { asFailure, asValue } from '@numen/plugin-sdk'
import { getGoalFields } from '../lib/fields'
import {
  DEFAULTS,
  NO_BOUNDS,
  type Curve,
  type Goal,
  type Point,
  type Presets,
  type Settings,
} from '../../lib/presets'
import type { PresetReadResult, PresetWriteResult } from '../../lib/presetResults'
import { BOUNDS } from '../fixtures'
import { createMockBufferHost } from '@numen/plugin-sdk/testing'
import { WORDS as words } from '../lib/words'
import PresetTab from '../ui/PresetTab.vue'
import type { ErrorCode, CardsFailure } from '../../types'

const point = (overrides: Partial<Point> = {}): Point => ({
  reviews: 0,
  minutes: 0,
  retained: 0,
  due: 0,
  through: 0,
  canLearnEveryCard: true,
  closed: [],
  clears: 0,
  learned: 0,
  short: 0,
  backlog: [],
  ...overrides,
})

const curve: Curve = {
  goal: 'minutes',
  grid: [0, 10, 20, 30],
  days: [],
  at: [
    point(),
    point({ reviews: 40, retained: 0.8 }),
    point({ reviews: 80, retained: 0.88 }),
    point({ reviews: 120, retained: 0.93 }),
  ],
  now: { index: 2, value: 20, day: '' },
  suggested: { index: 3, value: 30, day: '' },
  decks: 1,
  cards: 400,
  overdue: 0,
  unbegun: 0,
  isHonest: true,
}

/** The review day used by every test, so a date goal counts from one fixed day. */
const NOW = '2026-08-30'

/** A vault answering with one preset and that curve, and what was written into it. */
/** The preset every test opens; its values match the marks on the curve. */
const STEADY: Settings = { ...DEFAULTS, minutesADay: 20, reviewsADay: 80, retention: 0.88 }

type ReadPreset = Extract<PresetReadResult, { ok: true }>['value']

/** The stubbed read result: parts of the preset, or an error in place of them. */
type ReadOver = Partial<ReadPreset> & { readonly error?: ErrorCode }

/** The stubbed write result: the resulting file, or an error in place of it. */
type WriteOver = { readonly error?: CardsFailure; readonly at?: string }

const readAs = (base: ReadPreset, overrides: ReadOver): PresetReadResult =>
  overrides.error ? asFailure(overrides.error) : asValue({ ...base, ...overrides })

const writeAs = (overrides: WriteOver, version: bigint): PresetWriteResult =>
  overrides.error ? asFailure(overrides.error) : asValue({ at: overrides.at ?? 'two', version })

const openPresetTab = async (
  settings: Partial<Settings> = {},
  answers: Curve | ((request: Settings) => Curve | Promise<Curve>) = curve,
  reading: (time: number) => ReadOver = () => ({}),
  writing: (time: number) => WriteOver | Promise<WriteOver> = () => ({}),
) => {
  const content: Settings[] = []
  const request: Goal[] = []
  const closed: string[] = []
  const messages: [string, string | undefined][] = []
  let times = 0
  let writes = 0
  let stored = 1n
  const core: Presets = {
    read: async (path) =>
      readAs(
        {
          preset: {
            path,
            title: 'Steady',
            settings: { ...STEADY, ...settings },
            problems: [],
            stops: StopReason.NOTHING,
            stopsOn: StopReason.NOTHING,
          },
          at: 'one',
          version: stored,
          bounds: BOUNDS,
        },
        reading(times++),
      ),
    getDeckPreset: async () => asValue({ preset: null, at: '', version: 0n, bounds: NO_BOUNDS }),
    list: async () => [],
    createPreset: async () => asValue({ path: '' }),
    scheduleDeck: async () => asValue({ at: '', version: 1n }),
    write: async (_path, payload) => {
      content.push(payload)
      stored += 1n
      return writeAs(await writing(writes++), stored)
    },
    getCurve: async (_path, params) => {
      request.push(params.goal)
      return typeof answers === 'function' ? answers(params) : answers
    },
  }
  const buffers = createMockBufferHost()
  const kind = usePresetTab({
    component: PresetTab,
    core,
    buffers,
    closeTab: (tab: string) => {
      closed.push(tab)
    },
    writeMessage: (text, severity) => {
      messages.push([text, severity])
    },
    getToday: () => NOW,
  })
  const state = kind.kind.open?.('Steady.md', 'preset:Steady.md')
  if (!state) throw new Error('review card missing')
  // The read and the curve behind it are two answers, and both are awaited.
  await Promise.resolve()
  await Promise.resolve()
  await Promise.resolve()
  return {
    state,
    writtenFiles: content,
    requests: request,
    closed,
    messages,
    buffers,
    core,
    kind,
    getState: kind.getState,
    applyPathChanges: kind.applyPathChanges,
    flush: kind.flush,
  }
}

const flushPromises = async () => {
  for (let i = 0; i < 10; i += 1) await Promise.resolve()
}

// A tab is the only holder of a preset. Any other holder reports settings
// that were never set, and writes them into the file at the first control release.
describe('a preset no tab has open', () => {
  it('is retained by nothing, where no tab ever opened it', async () => {
    const { getState } = await openPresetTab()
    expect(getState('Nowhere.md')).toBeUndefined()
  })

  it('is what a preset becomes once its tab is shut', async () => {
    const { state, getState } = await openPresetTab()
    state.actions.close('Steady.md')
    await flushPromises()
    expect(getState('Steady.md')).toBeUndefined()
  })

  it('is what a renamed preset becomes once its tab is shut', async () => {
    const { state, getState, applyPathChanges } = await openPresetTab()
    applyPathChanges([], [{ from: 'Steady.md', to: 'Slow.md' }])
    state.actions.close('Slow.md')
    await flushPromises()
    expect(getState('Slow.md')).toBeUndefined()
    expect(getState('Steady.md')).toBeUndefined()
  })
})

// Each error code has its own message, so the user can act on it. One shared
// sentence for every error identifies none of them.
describe('what the tab says it encountered as an error', () => {
  const errors: readonly ErrorCode[] = ['notFound', 'tooLarge', 'notANote', 'unreadable']

  it('is a sentence of its own for each error a read answers', async () => {
    const messages: string[] = []
    for (const error of errors) {
      const { state } = await openPresetTab({}, curve, () => ({ error }))
      messages.push(state.status.errorMessage.value)
    }
    expect(messages.every((one) => one !== '')).toBe(true)
    expect(new Set(messages).size).toBe(errors.length)
  })

  it('is a sentence of its own for each error a write answers', async () => {
    const messages: string[] = []
    for (const error of errors) {
      const { state } = await openPresetTab(
        {},
        curve,
        () => ({}),
        () => ({ error }),
      )
      state.actions.updateSetting('newADay', 4)
      state.actions.flushPending()
      await flushPromises()
      messages.push(state.status.errorMessage.value)
    }
    expect(messages.every((one) => one !== '')).toBe(true)
    expect(new Set(messages).size).toBe(errors.length)
  })

  // After a failed write the settings exist only in the tab, and the tab reports
  // that.
  it('says the settings are still here where a write failed', async () => {
    for (const error of errors) {
      expect(words.notSaved(error)).toContain('are kept')
    }
  })

  it('says the error of a read and the error of a write in different words', async () => {
    for (const error of errors) {
      expect(words.notRead(error)).not.toBe(words.notSaved(error))
    }
  })
})

// While the plot is waiting on the vault index, the tab reports that a response
// is pending. When no response is coming, the tab reports the error and clears
// the waiting state.
describe('a curve no request answers', () => {
  it('leaves the tab saying why, and not saying it is reading', async () => {
    const { state } = await openPresetTab({}, () => Promise.reject(new Error('the vault is gone')))
    expect(state.curves.isWaiting.value).toBe(false)
    expect(state.status.errorMessage.value).not.toBe('')
  })

  it('is what a file rejected leaves, so no answer is waited on', async () => {
    const { state } = await openPresetTab({}, curve, () => ({ error: 'notAPreset' }))
    expect(state.curves.isWaiting.value).toBe(false)
    expect(state.status.errorMessage.value).not.toBe('')
  })

  it('reschedules review when target goal has no reviews', async () => {
    const { state } = await openPresetTab({}, () => new Promise<Curve>(() => undefined))
    state.actions.chooseGoal('retention')
    await flushPromises()
    expect(state.curves.isWaiting.value).toBe(true)
  })
})

// A typed setting is written when the control is released. Until then the tab
// holds the pending value and the position of the control.
describe('what a tab still has unwritten for the file', () => {
  it('is written before the tab is closed', async () => {
    const { state, writtenFiles, closed } = await openPresetTab()
    state.actions.updateSetting('newADay', 4)
    state.actions.close('Steady.md')
    await flushPromises()
    expect(writtenFiles.at(-1)?.newADay).toBe(4)
    expect(closed).toStrictEqual(['Steady.md'])
  })

  it('keeps the tab open where the write failed, and says why', async () => {
    const { state, closed } = await openPresetTab(
      {},
      curve,
      () => ({}),
      () => ({ error: 'notAPreset' }),
    )
    state.actions.updateSetting('newADay', 4)
    state.actions.close('Steady.md')
    await flushPromises()
    expect(closed).toStrictEqual([])
    expect(state.status.errorMessage.value).not.toBe('')
  })

  it('lets the tab go the second time it is requested, the person having been notified', async () => {
    const { state, closed } = await openPresetTab(
      {},
      curve,
      () => ({}),
      () => ({ error: 'notAPreset' }),
    )
    state.actions.updateSetting('newADay', 4)
    state.actions.close('Steady.md')
    await flushPromises()
    state.actions.close('Steady.md')
    await flushPromises()
    expect(closed).toStrictEqual(['Steady.md'])
  })

  it('keeps the tab open where the file moved under it and nothing was written', async () => {
    const { state, closed } = await openPresetTab(
      {},
      curve,
      () => ({}),
      () => ({ error: 'changed' }),
    )
    state.actions.updateSetting('newADay', 4)
    state.actions.close('Steady.md')
    await flushPromises()
    expect(closed).toStrictEqual([])
    expect(state.status.hasExternalChange.value).toBe(true)
  })

  it('is written when the window is closed', async () => {
    const { state, writtenFiles, flush } = await openPresetTab()
    state.actions.updateSetting('newADay', 4)
    await flush()
    expect(writtenFiles.at(-1)?.newADay).toBe(4)
  })

  it('is waited for by the window going, where a write is already out', async () => {
    let resolveWrite: () => void = () => undefined
    const { state, flush } = await openPresetTab(
      {},
      curve,
      () => ({}),
      (time) =>
        time === 0
          ? new Promise<WriteOver>((isDone) => {
              resolveWrite = () => isDone({})
            })
          : {},
    )
    state.actions.updateSetting('newADay', 4)
    state.actions.flushPending()
    await flushPromises()

    let isDone = false
    const going = flush().then(() => {
      isDone = true
    })
    await flushPromises()
    expect(isDone).toBe(false)
    resolveWrite()
    await going
    expect(isDone).toBe(true)
  })
})

describe('a file read again', () => {
  it('leaves a setting moved since the read where the person left it', async () => {
    const { state, applyPathChanges } = await openPresetTab()
    state.actions.updateSetting('newADay', 4)
    applyPathChanges(['Steady.md'])
    await flushPromises()
    expect(state.settings.value.newADay).toBe(4)
  })

  it('takes the file up where nothing remains unwritten', async () => {
    const { state, applyPathChanges } = await openPresetTab()
    applyPathChanges(['Steady.md'])
    await flushPromises()
    expect(state.settings.value.newADay).toBe(STEADY.newADay)
  })

  // Moving one field is not a claim on the rest: the file has the say over
  // every setting this person did not touch.
  it('takes up every setting alongside the one that was moved', async () => {
    const { state, applyPathChanges } = await openPresetTab({}, curve, (time) =>
      time === 0
        ? {}
        : {
            preset: {
              path: 'Steady.md',
              title: 'Steady',
              settings: { ...STEADY, newADay: 7, reviewsADay: 33, interval: 40 },
              problems: [],
              stops: StopReason.NOTHING,
              stopsOn: StopReason.NOTHING,
            },
          },
    )
    state.actions.updateSetting('newADay', 4)
    applyPathChanges(['Steady.md'])
    await flushPromises()

    expect(state.settings.value.newADay).toBe(4)
    expect(state.settings.value.reviewsADay).toBe(33)
    expect(state.settings.value.interval).toBe(40)
  })

  it('drops the problems of the file it read before, where it fails', async () => {
    const { state, applyPathChanges } = await openPresetTab({}, curve, (time) =>
      time === 0
        ? {
            preset: {
              path: 'Steady.md',
              title: 'Steady',
              settings: STEADY,
              problems: ['a line nobody could read'],
              stops: StopReason.NOTHING,
              stopsOn: StopReason.NOTHING,
            },
          }
        : { error: 'notAPreset' },
    )
    expect(state.status.problems.value).toHaveLength(1)

    applyPathChanges(['Steady.md'])
    await flushPromises()
    expect(state.status.problems.value).toStrictEqual([])
  })
})

// The goal names one budget and moves that. Every other setting is the
// person's, and the control neither predicts it nor writes it.
describe('what the control writes', () => {
  it('is the minutes alone under a goal of minutes, whatever the counts hold', async () => {
    // The case reported: a day of minutes the card limits had been cut to
    // nothing under.
    const { state, writtenFiles } = await openPresetTab({
      minutesADay: 34,
      newADay: 12,
      reviewsADay: 0,
    })
    state.actions.moveSlider(3)
    state.actions.flushPending()
    await Promise.resolve()

    expect(state.settings.value.minutesADay).toBe(30)
    expect(writtenFiles.at(-1)?.minutesADay).toBe(30)
    expect(writtenFiles.at(-1)?.newADay).toBe(12)
    expect(writtenFiles.at(-1)?.reviewsADay).toBe(0)
    expect(writtenFiles.at(-1)?.retention).toBe(0.88)
  })

  it('leaves the counts and the target alone under a goal of minutes', async () => {
    const { state, writtenFiles } = await openPresetTab({ reviewsADay: 12, retention: 0.95 })
    state.actions.moveSlider(1)
    state.actions.flushPending()
    await Promise.resolve()
    expect(state.settings.value.reviewsADay).toBe(12)
    expect(state.settings.value.retention).toBe(0.95)
    expect(writtenFiles.at(-1)?.reviewsADay).toBe(12)
    expect(writtenFiles.at(-1)?.retention).toBe(0.95)
  })
})

// A setting the goal does not name is never deleted and never zeroed: it waits
// in the file for the goal that names it to come round again.
describe('a setting the goal on screen does not name', () => {
  it('is not drawn, and keeps its value in the file across a write', async () => {
    const { state, writtenFiles } = await openPresetTab({
      minutesADay: 34,
      newADay: 12,
      reviewsADay: 7,
    })
    expect(getGoalFields(state.settings.value.goal, state.settings.value.learned)).not.toContain(
      'reviewsADay',
    )

    state.actions.moveSlider(1)
    state.actions.flushPending()
    await Promise.resolve()
    expect(writtenFiles.at(-1)?.reviewsADay).toBe(7)
    expect(writtenFiles.at(-1)?.newADay).toBe(12)
  })

  it('arrives back the moment its own goal is chosen again', async () => {
    const { state, writtenFiles } = await openPresetTab({
      minutesADay: 34,
      newADay: 12,
      reviewsADay: 7,
    })
    state.actions.moveSlider(3)
    state.actions.flushPending()
    await Promise.resolve()

    state.actions.chooseGoal('retention')
    await Promise.resolve()
    await Promise.resolve()
    await Promise.resolve()

    expect(getGoalFields('retention', DEFAULTS.learned)).toContain('reviewsADay')
    expect(state.settings.value.reviewsADay).toBe(7)
    expect(state.settings.value.newADay).toBe(12)
    expect(writtenFiles.at(-1)?.reviewsADay).toBe(7)
  })
})
