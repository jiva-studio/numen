/**
 * What one preset tab holds: the knob, the fields under it, and the written
 * file.
 *
 * The goal determines one value, and the knob and the field displaying it are two
 * views of it. Every other field is set by the user and is not derived from the
 * goal.
 */
import { describe, expect, it } from 'vitest'
import type { Curve, Settings } from '../../lib/presets'
import { curve, dated, flushPromises, openPresetTab } from '../fixtures/kind'
import { buildPoint } from '../fixtures/point'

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
      at: [buildPoint(), buildPoint(), buildPoint()],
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
