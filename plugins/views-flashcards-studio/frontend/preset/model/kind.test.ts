/**
 * What one preset tab holds: the knob, the fields under it, and the written
 * file.
 *
 * The goal determines one value, and the knob and the field displaying it are two
 * views of it. Every other field is set by the user and is not derived from the
 * goal.
 */
import { describe, expect, it } from 'vitest'
import { usePresetTab } from './kind'
import { StopReason } from '../../lib/stop'
import { asFailure, asValue } from '@numen/plugin-sdk'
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

/** The same range read as days, which is the goal a date steers. */
const dated: Curve = {
  ...curve,
  goal: 'date',
  grid: [10, 20, 30, 40],
  days: ['2026-09-09', '2026-09-19', '2026-09-29', '2026-10-09'],
  at: curve.at.map((one) => ({ ...one, minutes: 45 })),
}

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

describe('the value the goal steers', () => {
  it('leaves the knob, the field and what is written at one value after a drag', async () => {
    const { state, writtenFiles } = await openPresetTab()
    state.actions.moveSlider(3)
    state.actions.flushPending()
    await Promise.resolve()
    expect(state.curves.place.value).toBe(3)
    expect(state.settings.value.minutesADay).toBe(30)
    expect(writtenFiles.at(-1)?.minutesADay).toBe(30)
  })

  // The knob covers 25 grid positions and the field accepts any number. The file
  // receives the typed number; the knob moves to the nearest grid position.
  it('is the number typed, and the knob goes to the place nearest it', async () => {
    const { state, writtenFiles } = await openPresetTab()
    state.actions.updateSetting('minutesADay', 21)
    state.actions.flushPending()
    await Promise.resolve()
    expect(state.curves.place.value).toBe(2)
    expect(state.settings.value.minutesADay).toBe(21)
    expect(writtenFiles.at(-1)?.minutesADay).toBe(21)
  })

  it('is the target typed, whatever place of the grid remains nearest', async () => {
    const { state, writtenFiles } = await openPresetTab(
      { goal: 'retention' },
      {
        ...curve,
        goal: 'retention',
        grid: [0.8, 0.85, 0.9, 0.95],
        now: { index: 1, value: 0.85, day: '' },
      },
    )
    state.actions.updateSetting('retention', 0.873)
    state.actions.flushPending()
    await Promise.resolve()
    expect(state.curves.place.value).toBe(1)
    expect(state.settings.value.retention).toBe(0.873)
    expect(writtenFiles.at(-1)?.retention).toBe(0.873)
  })

  it('is the day under a goal of a date, and a day typed moves the knob', async () => {
    const { state, writtenFiles } = await openPresetTab(
      { goal: 'date', byDate: '2026-09-09' },
      { ...dated, now: { index: 0, value: 10, day: '2026-09-09' } },
    )
    state.actions.updateSetting('byDate', '2026-09-29')
    state.actions.flushPending()
    await Promise.resolve()
    expect(state.curves.place.value).toBe(2)
    expect(state.settings.value.byDate).toBe('2026-09-29')
    expect(writtenFiles.at(-1)?.byDate).toBe('2026-09-29')
  })

  it('is the day typed, and not the day the nearest place of the grid names', async () => {
    const { state, writtenFiles } = await openPresetTab(
      { goal: 'date', byDate: '2026-09-09' },
      { ...dated, now: { index: 0, value: 10, day: '2026-09-09' } },
    )
    state.actions.updateSetting('byDate', '2026-09-22')
    state.actions.flushPending()
    await Promise.resolve()
    expect(state.curves.place.value).toBe(1)
    expect(state.settings.value.byDate).toBe('2026-09-22')
    expect(writtenFiles.at(-1)?.byDate).toBe('2026-09-22')
  })

  it('leaves a field holding no day at its current position, and the knob where it is', async () => {
    const { state } = await openPresetTab(
      { goal: 'date', byDate: '2026-09-09' },
      { ...dated, now: { index: 0, value: 10, day: '2026-09-09' } },
    )
    state.actions.updateSetting('byDate', '')
    await Promise.resolve()
    expect(state.curves.place.value).toBe(0)
  })
})

describe('the curve behind the knob', () => {
  it('is requested for once for the goal, and a walk of the grid asks nothing', async () => {
    const { state, requests } = await openPresetTab()
    state.actions.moveSlider(1)
    state.actions.moveSlider(3)
    state.actions.flushPending()
    await Promise.resolve()
    await Promise.resolve()
    await Promise.resolve()
    expect(requests).toStrictEqual(['minutes'])
  })

  it('is requested for again where a field the knob does not ride is typed', async () => {
    const { state, requests } = await openPresetTab()
    state.actions.updateSetting('newADay', 4)
    await Promise.resolve()
    expect(requests).toStrictEqual(['minutes', 'minutes'])
  })

  // What the material evaluates to is a fact about the vault: no setting moves one
  // of those figures, so they are kept beside the curve and stand at what the
  // last answer counted them while the next one is out.
  it('keeps what the material evaluates to while a curve is on its way', async () => {
    const { state } = await openPresetTab()
    expect(state.curves.material.value).toStrictEqual({
      decks: 1,
      cards: 400,
      overdue: 0,
      unbegun: 0,
    })

    state.actions.updateSetting('newADay', 4)
    expect(state.curves.isWaiting.value).toBe(true)
    expect(state.curves.curve.value.isHonest).toBe(false)
    expect(state.curves.material.value).toStrictEqual({
      decks: 1,
      cards: 400,
      overdue: 0,
      unbegun: 0,
    })
  })

  it('counts the material at nothing until an answer has counted it', async () => {
    const { state } = await openPresetTab({}, () => new Promise<Curve>(() => undefined))
    expect(state.curves.material.value).toBeNull()
  })

  // A goal whose curve is already computed is drawn again from that result, so
  // switching between the three goals is immediate and does not return the plot
  // to its waiting state.
  it('is requested for once for each goal, however often they are moved between', async () => {
    const { state, requests } = await openPresetTab()
    const settle = async () => {
      for (let i = 0; i < 4; i += 1) await Promise.resolve()
    }

    state.actions.chooseGoal('retention')
    await settle()
    state.actions.chooseGoal('date')
    await settle()
    expect(requests).toStrictEqual(['minutes', 'retention', 'date'])

    state.actions.chooseGoal('minutes')
    await settle()
    expect(state.curves.curve.value.isHonest).toBe(true)
    state.actions.chooseGoal('retention')
    await settle()
    expect(state.curves.curve.value.isHonest).toBe(true)
    expect(requests).toStrictEqual(['minutes', 'retention', 'date'])
  })

  it('leaves the knob at its current position where the file says what it already returned', async () => {
    const { state, applyPathChanges } = await openPresetTab()
    state.actions.moveSlider(3)
    applyPathChanges(['Steady.md'])
    await flushPromises()
    expect(state.curves.place.value).toBe(3)
  })

  // The counts behind a curve are the vault's, not the preset's, so a file read
  // again is a curve to ask for again however little the settings moved.
  it('is requested afresh on a re-read, so a deck pointed here since is seen', async () => {
    let decks = 0
    const { state, applyPathChanges } = await openPresetTab({}, () => ({
      ...curve,
      decks: decks++,
    }))
    expect(state.curves.curve.value.decks).toBe(0)

    applyPathChanges(['Steady.md'])
    await flushPromises()
    expect(state.curves.curve.value.decks).toBe(1)
  })

  // The curve range ends at the value the knob maps to, so a value typed past
  // the end of the range requires a new curve request.
  it('is requested for again where a value past the end of the range is typed', async () => {
    const createReachingCurve = (settings: Settings): Curve => ({
      ...curve,
      grid: [0, settings.minutesADay / 2, settings.minutesADay],
      at: [point(), point(), point()],
      now: { index: 2, value: settings.minutesADay, day: '' },
    })
    const { state, requests } = await openPresetTab({}, createReachingCurve)
    expect(state.curves.curve.value.grid.at(-1)).toBe(20)

    state.actions.updateSetting('minutesADay', 120)
    await flushPromises()
    expect(requests).toStrictEqual(['minutes', 'minutes'])
    expect(state.curves.curve.value.grid.at(-1)).toBe(120)
  })

  // The plotted figures are the result for the settings currently in the tab, so
  // the curve of an earlier request is not valid for new settings.
  it('is no request’s answer while the answer to the settings now standing is out', async () => {
    const { state } = await openPresetTab()
    expect(state.curves.curve.value.isHonest).toBe(true)

    state.actions.updateSetting('newADay', 4)
    expect(state.curves.curve.value.isHonest).toBe(false)
    await flushPromises()
    expect(state.curves.curve.value.isHonest).toBe(true)
  })
})

// The goal is the one choice applied immediately. Closing the tab before a
// curve response arrives loses nothing.
describe('the goal chosen', () => {
  it('is written without waiting on the curve behind it', async () => {
    const { state, writtenFiles } = await openPresetTab(
      {},
      () => new Promise<Curve>(() => undefined),
    )
    state.actions.chooseGoal('retention')
    await flushPromises()
    expect(writtenFiles.at(-1)?.goal).toBe('retention')
  })

  it('names a day where the file names none, since a date is aimed at one', async () => {
    const { state, writtenFiles } = await openPresetTab({ byDate: '' }, dated)
    state.actions.chooseGoal('date')
    await flushPromises()
    expect(state.settings.value.byDate).toBe('2026-09-29')
    expect(writtenFiles.at(-1)?.byDate).toBe('2026-09-29')
  })

  it('keeps the day the file names, whether it is ahead of today or behind', async () => {
    for (const day of ['2026-12-25', '2026-08-30', '2026-01-06']) {
      const { state, writtenFiles } = await openPresetTab({ byDate: day }, dated)
      state.actions.chooseGoal('date')
      await flushPromises()
      expect(state.settings.value.byDate).toBe(day)
      expect(writtenFiles.at(-1)?.byDate).toBe(day)
    }
  })
})
