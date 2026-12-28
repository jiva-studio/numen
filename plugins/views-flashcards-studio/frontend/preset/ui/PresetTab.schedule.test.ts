/**
 * What a preset schedules, and what it reports when it schedules nothing.
 *
 * A goal renders the settings it schedules by and no others, and a preset with
 * nothing to schedule reports that where the curve would be.
 */
import { StopReason } from '../../lib/stop'
import { describe, expect, it } from 'vitest'
import { ref } from 'vue'
import { mount } from '@vue/test-utils'
import PresetTab from './PresetTab.vue'
import { NO_CURVE_POINT, type Curve } from '../../lib/presets'
import { mountPresetTab, point, rows, createTab } from '../fixtures'
import { t } from '../../lib/t'
import { formatStopReason } from '../lib/formatPreset'

describe('a preset that schedules nothing', () => {
  const STOPPING = Object.values(StopReason).filter(
    (one) => one !== StopReason.NOTHING && one !== StopReason.UNSPECIFIED,
  )

  /** The tab drawn for a preset stopped for that reason. */
  const mountStoppedTab = (why: StopReason) => {
    const { state } = createTab()
    return mount(PresetTab, {
      props: { state: { ...state, status: { ...state.status, stopped: ref(why) } } },
    })
  }

  it('has a sentence of its own for each verdict there is', () => {
    const transcriptText = STOPPING.map((one) => formatStopReason(one))
    expect(transcriptText.filter((one) => one !== '')).toHaveLength(STOPPING.length)
    expect(new Set(transcriptText).size).toBe(STOPPING.length)
  })

  it('says why, in the words that verdict has', () => {
    for (const why of STOPPING) {
      expect(mountStoppedTab(why).get('[data-preset="stopped"]').text(), `${why}`).toBe(
        formatStopReason(why),
      )
    }
  })

  it('says nothing at all of a preset that schedules', () => {
    expect(mountStoppedTab(StopReason.NOTHING).findAll('[data-preset="stopped"]')).toHaveLength(0)
  })
})

describe('a goal with nothing to work on', () => {
  const nothing: Partial<Curve> = {
    at: [point(), point(), point(), point()],
    now: NO_CURVE_POINT,
    suggested: NO_CURVE_POINT,
    decks: 0,
    cards: 0,
    overdue: 0,
    unbegun: 0,
  }

  it('says no deck points here, and draws no curve and no figures of nothing', () => {
    const { tab } = mountPresetTab(nothing)
    expect(tab.text()).toContain(t('preset.unpointed'))
    expect(tab.findAll('[data-control="picture"][role="slider"]')).toHaveLength(0)
    expect(tab.text()).not.toContain('holds 0 cards')
  })

  it('leaves its settings there to be set up before a deck points here', async () => {
    const { tab, recorded } = mountPresetTab(nothing)
    expect(tab.findAll('[data-preset-row]')).toHaveLength(6)
    const minutes = tab
      .findAll('[data-preset-row]')
      .find((one) => one.get('[data-preset="name"]').text() === t('preset.fields.minutesADay.name'))
    await minutes?.get('input').setValue('7')
    expect(recorded).toStrictEqual(['type minutesADay 7'])
  })
})

describe('the settings the chosen goal schedules by', () => {
  it('draws the day under the goal that steers it, and moves the knob by it', async () => {
    const { tab, recorded } = mountPresetTab(
      {
        goal: 'date',
        grid: [10, 20, 30, 40],
        days: ['2026-09-09', '2026-09-19', '2026-09-29', '2026-10-09'],
      },
      { goal: 'date', byDate: '2026-09-29' },
    )
    expect(rows(tab)).toStrictEqual([
      t('preset.fields.learned.name'),
      t('preset.fields.interval.name'),
      t('preset.fields.byDate.name'),
      t('preset.fields.load.name'),
      t('preset.fields.hasEvenLoad.name'),
    ])
    expect(rows(tab)).not.toContain(t('preset.fields.backlog.name'))
    const day = tab.get('[data-preset="day"]')
    expect((day.element as HTMLInputElement).value).toBe('2026-09-29')
    // A day is chosen in one gesture, so choosing it is being done with it.
    await day.setValue('2026-10-09')
    expect(recorded).toStrictEqual(['type byDate 2026-10-09', 'flushPending'])
  })
})
