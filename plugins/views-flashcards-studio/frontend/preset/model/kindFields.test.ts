import { describe, expect, it } from 'vitest'
import { usePresetTab } from './kind'
import { StopReason } from '../../lib/stop'
import { getGoalValue, findNearestGridValue } from '../lib/curve'
import { asFailure, asValue } from '@numen/plugin-sdk'
import type { Field } from '../lib/field'
import { getGoalFields, getGoalField } from '../lib/fields'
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
import type { PresetTabState } from './types'
import type { SettingValue } from '../lib/settings'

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

const opening = async (file: Partial<Settings>) => {
  let resolveRead: () => void = () => undefined
  const target = new Promise<void>((settle) => {
    resolveRead = settle
  })
  const content: Settings[] = []
  let stored = 1n
  const core: Presets = {
    read: async (path) => {
      await target
      return asValue({
        preset: {
          path,
          title: 'Steady',
          settings: { ...STEADY, ...file },
          problems: [],
          stops: StopReason.NOTHING,
          stopsOn: StopReason.NOTHING,
        },
        at: 'one',
        version: stored,
        bounds: BOUNDS,
      })
    },
    getDeckPreset: async () => asValue({ preset: null, at: '', version: 0n, bounds: NO_BOUNDS }),
    list: async () => [],
    createPreset: async () => asValue({ path: '' }),
    scheduleDeck: async () => asValue({ at: '', version: 1n }),
    write: async (_path, payload) => {
      content.push(payload)
      stored += 1n
      return asValue({ at: 'two', version: stored })
    },
    getCurve: async () => curve,
  }
  const kind = usePresetTab({
    component: PresetTab,
    core,
    buffers: createMockBufferHost(),
    closeTab: () => undefined,
    writeMessage: () => undefined,
    getToday: () => NOW,
  })
  return {
    tab: kind.kind.open?.('Steady.md', 'preset:Steady.md') as PresetTabState,
    written: content,
    resolveRead,
  }
}

const createRangedCurve = (settings: Settings): Curve => {
  const top = 60 + settings.backlog
  const grid = Array.from({ length: 7 }, (_, index) => Math.round((top * (index + 1)) / 7))
  const value = getGoalValue(settings, NOW)
  return {
    ...curve,
    goal: settings.goal,
    grid,
    at: grid.map((minutes) => point({ minutes, reviews: minutes * 4 })),
    now: { index: findNearestGridValue(grid, value), value, day: '' },
    suggested: { index: grid.length - 1, value: grid[grid.length - 1] ?? 0, day: '' },
  }
}

// Only the field being typed in changes. The goal's budget field is never
// modified, because the plot is scaled to it.
describe('a field the goal does not getGoalField, typed', () => {
  // A curve requested under a new share of the day returns with a different
  // range. The knob returns to the position of the preset, so the plot and the
  // file agree and the next knob change writes the value already in the file.
  it('leaves the knob standing where the preset remains, whatever range arrives back', async () => {
    const { state, writtenFiles } = await openPresetTab({ minutesADay: 23 }, createRangedCurve)
    expect(state.curves.place.value).toBe(state.curves.curve.value.now.index)

    state.actions.updateSetting('backlog', 5)
    state.actions.flushPending()
    await Promise.resolve()
    await Promise.resolve()
    await Promise.resolve()

    expect(state.curves.place.value).toBe(state.curves.curve.value.now.index)
    expect(state.settings.value.minutesADay).toBe(23)
    expect(writtenFiles.at(-1)?.minutesADay).toBe(23)
  })

  const NEW_VALUES: Partial<Record<Field, SettingValue>> = {
    newADay: 4,
    reviewsADay: 33,
    counts: 'shows',
    backlog: 5,
    load: { sat: 50 },
    hasEvenLoad: false,
  }

  it('leaves every other setting exactly as it stood, under every goal', async () => {
    for (const goal of ['minutes', 'retention'] as const) {
      for (const field of getGoalFields(goal, DEFAULTS.learned)) {
        const value = NEW_VALUES[field]
        if (field === getGoalField(goal) || value === undefined) continue

        const { state, writtenFiles } = await openPresetTab(
          { goal, minutesADay: 23 },
          createRangedCurve,
        )
        const was = state.settings.value
        state.actions.updateSetting(field, value)
        state.actions.flushPending()
        await Promise.resolve()
        await Promise.resolve()
        await Promise.resolve()

        const now = state.settings.value
        expect({ ...now, [field]: was[field] }).toStrictEqual(was)
        expect(writtenFiles.at(-1)).toStrictEqual(now)
      }
    }
  })
})

/**
 * A tab draws its rows before the first read completes, so a field can be
 * changed while the file's settings are still pending. The changed field keeps
 * its value; every other row shows a placeholder, and the file determines its
 * value. Writing the placeholders back would overwrite preset values that were
 * never displayed.
 */
describe('a field moved before the first read lands', () => {
  it('leaves every other setting to the read, and writes what the read returned', async () => {
    const {
      tab,
      written: writtenFiles,
      resolveRead,
    } = await opening({
      retention: 0.93,
      newADay: 3,
      interval: 40,
    })
    // Nothing of the file has arrived: this is what the tab opened at.
    expect(tab.settings.value.retention).toBe(DEFAULTS.retention)
    expect(tab.settings.value.interval).toBe(DEFAULTS.interval)

    tab.actions.updateSetting('backlog', 55)
    resolveRead()
    await flushPromises()

    expect(tab.settings.value.backlog).toBe(55)
    expect(tab.settings.value.retention).toBe(0.93)
    expect(tab.settings.value.newADay).toBe(3)
    expect(tab.settings.value.interval).toBe(40)

    tab.actions.flushPending()
    await flushPromises()
    expect(writtenFiles.at(-1)).toStrictEqual(tab.settings.value)
  })

  it('keeps the moved field where the person left it, whatever the file says', async () => {
    const { tab, resolveRead } = await opening({ backlog: 10 })
    tab.actions.updateSetting('backlog', 55)
    resolveRead()
    await flushPromises()
    expect(tab.settings.value.backlog).toBe(55)
  })
})

// The limits of each setting come from the application. A field using a local
// copy of the limits accepts a number that the write then rejects.
describe('how far each setting goes', () => {
  it('is what the read answered', async () => {
    const { state } = await openPresetTab()
    expect(state.bounds.value).toStrictEqual(BOUNDS)
  })

  it('is nothing at all where the read answered none', async () => {
    const { state } = await openPresetTab({}, curve, () => ({ bounds: NO_BOUNDS }))
    expect(state.bounds.value).toStrictEqual({})
  })

  it('holds a number typed past an end at the end the read answered', async () => {
    const { state } = await openPresetTab()
    state.actions.updateSetting('interval', 9_000)
    expect(state.settings.value.interval).toBe(BOUNDS.interval.max)

    state.actions.updateSetting('newADay', -4)
    expect(state.settings.value.newADay).toBe(BOUNDS.newADay.min)
  })

  it('holds each day of the week inside the share the read answered', async () => {
    const { state } = await openPresetTab()
    state.actions.updateSetting('load', { sat: 250, sun: -10, mon: 50 })
    expect(state.settings.value.load).toStrictEqual({
      sat: BOUNDS.load.max,
      sun: BOUNDS.load.min,
      mon: 50,
    })
  })
})

// Dragging a control passes through every value between the start and the end
// position, and each intermediate value would trigger a curve request.
describe('a control dragged across its range', () => {
  it('keeps one curve in the air and asks again for where the hand came to rest', async () => {
    const waiters: ((one: Curve) => void)[] = []
    const { state: tab, requests } = await openPresetTab(
      { goal: 'retention' },
      () => new Promise<Curve>((take) => waiters.push(take)),
    )

    // The read's curve is the pending request; every step of the drag is applied
    // on top of it.
    for (const share of [0.8, 0.82, 0.84, 0.86]) tab.actions.updateSetting('retention', share)
    await flushPromises()
    expect(requests).toHaveLength(1)

    waiters[0]?.(curve)
    await flushPromises()
    expect(requests).toHaveLength(2)
  })
})
