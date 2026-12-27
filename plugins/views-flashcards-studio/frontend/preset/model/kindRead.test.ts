import { describe, expect, it } from 'vitest'
import { DEFAULTS, type Curve } from '../../lib/presets'
import { StopReason } from '../../lib/stop'
import {
  STEADY,
  curve,
  flushPromises,
  openPresetTab,
  type PresetWriteReply,
} from '../fixtures/kind'
import { getGoalFields } from '../lib/fields'
import { WORDS as words } from '../lib/words'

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

describe('what the tab says it encountered as an error', () => {
  it('is the sentence of the error a read answers', async () => {
    const { state } = await openPresetTab({}, curve, () => ({ error: 'notFound' }))

    expect(state.status.errorMessage.value).toBe(words.notRead('notFound'))
  })

  it('is the sentence of the error a write answers', async () => {
    const { state } = await openPresetTab(
      {},
      curve,
      () => ({}),
      () => ({ error: 'unreadable' }),
    )
    state.actions.updateSetting('newADay', 4)
    state.actions.flushPending()
    await flushPromises()

    expect(state.status.errorMessage.value).toBe(words.notSaved('unreadable'))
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
          ? new Promise<PresetWriteReply>((isDone) => {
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
