import { describe, expect, it } from 'vitest'
import { DEFAULTS, NO_BOUNDS, type Curve, type Settings } from '../../lib/presets'
import { BOUNDS } from '../fixtures'
import {
  NOW,
  curve,
  flushPromises,
  openPresetTab,
  openWaitingPresetTab,
} from '../fixtures/kind'
import { buildPoint } from '../fixtures/point'
import { findNearestGridValue, getGoalValue } from '../lib/curve'
import type { Field } from '../lib/field'
import { getGoalField, getGoalFields } from '../lib/fields'
import type { SettingValue } from '../lib/settings'

const createRangedCurve = (settings: Settings): Curve => {
  const top = 60 + settings.backlog
  const grid = Array.from({ length: 7 }, (_, index) => Math.round((top * (index + 1)) / 7))
  const value = getGoalValue(settings, NOW)
  return {
    ...curve,
    goal: settings.goal,
    grid,
    at: grid.map((minutes) => buildPoint({ minutes, reviews: minutes * 4 })),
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
    } = openWaitingPresetTab({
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
    const { tab, resolveRead } = openWaitingPresetTab({ backlog: 10 })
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
