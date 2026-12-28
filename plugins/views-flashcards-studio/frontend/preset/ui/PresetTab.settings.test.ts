/**
 * The settings below the control: the rows the user types into, and the
 * messages the tab shows for operations that failed.
 *
 * A row is written once the typing is flushed, and the words of a row come from
 * one source, which both sources are checked against.
 */
import { describe, expect, it } from 'vitest'
import { ref, shallowRef } from 'vue'
import { mount } from '@vue/test-utils'
import PresetTab from './PresetTab.vue'
import { NO_BOUNDS } from '../../lib/presets'
import { BOUNDS, mountPresetTab, rows, createTab } from '../fixtures'
import { t } from '../../lib/t'
import { formatHundredths, formatReadError, formatWriteError } from '../lib/formatPreset'
import type { PresetTabState } from '../model/types'
import type { Field } from '../lib/field'
import type { SettingValue } from '../lib/settings'

describe('the settings under the control', () => {
  it('draws a row for each, with what it is alongside it', () => {
    const { tab } = mountPresetTab()
    expect(tab.text()).toContain(t('preset.fields.minutesADay.name'))
    expect(tab.text()).toContain(t('preset.fields.minutesADay.detail'))
    expect(tab.text()).toContain(t('preset.fields.load.name'))
    expect(tab.findAll('[data-preset-row]')).toHaveLength(6)
  })

  //   // What a budget is spent on is a row like any other, and changing it writes
  //   // the group the way every other row does. It is placed under the goal whose
  //   // budget is cards.
  it('offers the two things a budget is spent on', async () => {
    const { tab, recorded } = mountPresetTab({ goal: 'retention' }, { goal: 'retention' })
    expect(tab.text()).toContain(t('preset.fields.counts.name'))

    const unit = tab.findAll('button').find((one) => one.text() === t('preset.budgetUnits.shows'))
    await unit?.trigger('click')
    expect(recorded).toStrictEqual(['type counts shows', 'flushPending'])
  })

  //   // The share of a day taken by the backlog is moved along its whole range, so
  //   // every one of the hundred values is valid and none is a named position. The
  //   // track draws no figure, so the percentage is displayed beside it.
  it('moves the share of a day the debt occupies along a track, and reads it out', async () => {
    const { tab, recorded } = mountPresetTab({}, { backlog: 70 })
    expect(tab.text()).toContain(t('preset.fields.backlog.name'))
    const row = tab.get('[data-preset-row="backlog"]')

    await tab.vm.$nextTick()
    const track = row.get('[role="slider"]')
    expect(track.attributes('aria-valuenow')).toBe('70')
    // The track runs the ends the read answered, and nothing outside them is
    // taken.
    expect(track.attributes('aria-valuemin')).toBe(`${BOUNDS.backlog.min}`)
    expect(track.attributes('aria-valuemax')).toBe(`${BOUNDS.backlog.max}`)
    expect(track.attributes('aria-labelledby')).toBe('preset-backlog')
    expect(row.get('[data-preset="percent"]').text()).toBe(formatHundredths(70))

    // The value is handed on as the handle moves, and the row is written once
    // the key is release.
    await track.trigger('keydown', { key: 'ArrowLeft' })
    expect(recorded).toStrictEqual(['type backlog 69'])
    await track.trigger('keyup', { key: 'ArrowLeft' })
    expect(recorded).toStrictEqual(['type backlog 69', 'flushPending'])
  })

  // reads is not drawn at all — the same rule a goal follows for its budgets.
  it('offers the two rules for the learned, and draws the value the chosen one reads', async () => {
    const byInterval = mountPresetTab({}, { learned: 'interval', interval: 21 })
    expect(rows(byInterval.tab)).toContain(t('preset.fields.learned.name'))
    expect(rows(byInterval.tab)).toContain(t('preset.fields.interval.name'))
    expect(rows(byInterval.tab)).not.toContain(t('preset.fields.retention.name'))

    const byRetention = mountPresetTab({}, { learned: 'retention' })
    expect(rows(byRetention.tab)).toContain(t('preset.fields.retention.name'))
    expect(rows(byRetention.tab)).not.toContain(t('preset.fields.interval.name'))
  })

  // Under a goal of retention the target is the knob's own value and the rule
  // reads it too. It is one key, so the receipt draws it once.
  it('draws the target once where the goal and the rule both read it', () => {
    const { tab } = mountPresetTab(
      { goal: 'retention' },
      { goal: 'retention', learned: 'retention' },
    )
    const named = rows(tab).filter((one) => one === t('preset.fields.retention.name'))
    expect(named).toHaveLength(1)
  })

  it('opens the rules on the line that says which one is in force', async () => {
    const { tab } = mountPresetTab({}, { learned: 'interval' })
    const line = tab.get('[data-preset="choice"]')
    expect(line.text()).toContain(t('preset.rules.interval'))
    expect(line.attributes('aria-haspopup')).toBe('menu')
    expect(document.body.querySelectorAll('[role="menuitemradio"]')).toHaveLength(0)

    await line.trigger('click')
    const proposed = [...document.body.querySelectorAll('[role="menuitemradio"]')].map(
      (one) => one.textContent?.trim() ?? '',
    )
    expect(proposed).toStrictEqual([t('preset.rules.interval'), t('preset.rules.retention')])
  })

  it('passes on the rule that was chosen, and is done with it at once', async () => {
    const { tab, recorded } = mountPresetTab({}, { learned: 'interval' })
    await tab.get('[data-preset="choice"]').trigger('click')
    const selected = [
      ...document.body.querySelectorAll<HTMLElement>('[role="menuitemradio"]'),
    ].find((one) => one.textContent?.trim() === t('preset.rules.retention'))
    selected?.click()
    await tab.vm.$nextTick()
    expect(recorded).toStrictEqual(['type learned retention', 'flushPending'])
  })

  it('holds the days a card is put off inside what a preset may hold', async () => {
    const { tab, recorded } = mountPresetTab({}, { learned: 'interval', interval: 21 })
    const row = tab.get('[data-preset-row="interval"]')
    const field = row.get<HTMLInputElement>('input')
    expect(field.element.value).toBe('21')
    expect(field.attributes('aria-valuemin')).toBe(`${BOUNDS.interval.min}`)
    expect(field.attributes('aria-valuemax')).toBe(`${BOUNDS.interval.max}`)
    await field.setValue('30')
    expect(recorded).toStrictEqual(['type interval 30'])
  })

  // A tab draws its rows before the first read lands. Until the application
  // itself with.
  it('leaves a field the application has returned nothing about at its own ends', () => {
    const one = createTab({}, { learned: 'interval', interval: 21 })
    const state: PresetTabState = { ...one.state, bounds: shallowRef(NO_BOUNDS) }
    const tab = mount(PresetTab, { props: { state } })
    const field = tab.get('[data-preset-row="interval"]').get<HTMLInputElement>('input')
    expect(field.element.value).toBe('21')
    expect(field.attributes('aria-valuemax')).not.toBe(`${BOUNDS.interval.max}`)
  })
})

// // A tab that displays a failure offers a retry: the file is read again, which
// // recovers from a fixed permission bit or a restored folder.
describe('what the tab says went wrong', () => {
  const mountWithError = (words: string) => {
    const one = createTab()
    const state: PresetTabState = {
      ...one.state,
      status: { ...one.state.status, errorMessage: ref(words) },
    }
    return { tab: mount(PresetTab, { props: { state } }), recorded: one.recorded }
  }

  it('offers reading the file again along with what it says', async () => {
    const { tab, recorded } = mountWithError(formatReadError('notFound'))
    const alert = tab.get('[role="alert"]')
    expect(alert.text()).toContain(formatReadError('notFound'))
    await alert.get('button').trigger('click')
    expect(recorded).toStrictEqual(['reload'])
  })

  it('offers it for a failed write as well as a failed read', async () => {
    const { tab, recorded } = mountWithError(formatWriteError('unreadable'))
    await tab.get('[role="alert"] button').trigger('click')
    expect(recorded).toStrictEqual(['reload'])
  })

  it('offers nothing where there is nothing to say', () => {
    const { tab } = mountPresetTab()
    expect(tab.findAll('[role="alert"]')).toHaveLength(0)
  })
})

// // A file changed externally while the tab was open is not a failure, so it
// // is displayed as a status and not as an alert. The recovery is the same: read the
// // file again.
describe('a file that changed under the tab', () => {
  it('says so, and offers reading the file again', async () => {
    const one = createTab()
    const state: PresetTabState = {
      ...one.state,
      status: { ...one.state.status, hasExternalChange: ref(true) },
    }
    const tab = mount(PresetTab, { props: { state } })
    const response = tab.get('[role="status"].preset__answering')
    expect(response.text()).toContain(t('preset.changed'))
    await response.get('button').trigger('click')
    expect(one.recorded).toStrictEqual(['reload'])
  })

  it('offers the version on disk once, where settings are unsaved', async () => {
    const one = createTab()
    const state: PresetTabState = {
      ...one.state,
      status: {
        ...one.state.status,
        errorMessage: ref(t('preset.unwritten')),
        hasExternalChange: ref(true),
        hasUnsavedSettings: ref(true),
      },
    }
    const tab = mount(PresetTab, { props: { state } })

    const offers = tab.findAll('button').filter((button) => button.text() === t('file.takeDisk'))

    expect(offers).toHaveLength(1)
    await offers[0]?.trigger('click')
    expect(one.recorded).toStrictEqual(['takeFile'])
  })

  it('says nothing where the file is the one the tab read', () => {
    const { tab } = mountPresetTab()
    expect(tab.findAll('[role="status"].preset__answering')).toHaveLength(0)
    expect(tab.text()).not.toContain(t('preset.changed'))
  })
})

// The row of days draws a level and returns a day and a level. That the
// whole of a day is a hundred, and that a day back at it stops being named,
// are the file's own way of writing the week and belong to this tab.
describe('the load of the week', () => {
  /** A tab whose row of days is watched for what it puts into the settings. */
  const mountWithLoad = (load: Record<string, number>) => {
    const one = createTab({}, { load })
    const loadWrites: [Field, SettingValue][] = []
    const state: PresetTabState = {
      ...one.state,
      actions: {
        ...one.state.actions,
        updateSetting: (field, value) => {
          loadWrites.push([field, value])
          one.recorded.push('type')
        },
      },
    }
    return { tab: mount(PresetTab, { props: { state } }), loadWrites, recorded: one.recorded }
  }

  /** The chips of the row that draws the week. */
  const chips = (tab: ReturnType<typeof mount>) => tab.findAll('[data-slot="weekday-chips"] button')

  const getMenuItems = (): readonly HTMLElement[] => [
    ...document.body.querySelectorAll<HTMLElement>('[role="menuitemradio"]'),
  ]

  it('draws a day not named at the whole of a day, and the rest at their position', () => {
    const { tab } = mountWithLoad({ sat: 50, sun: 0 })
    expect(chips(tab).map((chip) => chip.attributes('aria-label'))).toStrictEqual([
      'Monday, 100%',
      'Tuesday, 100%',
      'Wednesday, 100%',
      'Thursday, 100%',
      'Friday, 100%',
      'Saturday, 50%',
      'Sunday, 0%',
    ])
  })

  it('writes the day it was handed at the share chosen, leaving the others', async () => {
    const { tab, loadWrites, recorded } = mountWithLoad({ sat: 50, sun: 0 })
    await chips(tab)[0]?.trigger('click')
    getMenuItems()[2]?.click()
    await tab.vm.$nextTick()

    expect(loadWrites).toStrictEqual([['load', { sat: 50, sun: 0, mon: 25 }]])
    expect(recorded).toStrictEqual(['type', 'flushPending'])
  })
})

describe('the column the tab is read in', () => {
  it('places the goal control and settings rows inside the shared column', () => {
    const { tab } = mountPresetTab()
    const column = tab.get('.preset__column')

    expect(column.find('[data-preset="label"]').exists()).toBe(true)
    expect(column.find('[data-control="material"]').exists()).toBe(true)
    expect(column.find('.curve-slider__island').exists()).toBe(true)
    expect(column.find('[data-preset="unpointed"]').exists()).toBe(false)
    expect(column.find('[data-preset="stopped"]').exists()).toBe(false)
    expect(column.findAll('[data-preset-row]').length).toBeGreaterThan(0)
  })

  it('replaces the curve island with the unpointed notice and shows stopped notice inside the column', () => {
    const one = createTab({ decks: 0, cards: 0 })
    const state: PresetTabState = {
      ...one.state,
      status: { ...one.state.status, stopped: ref('no_minutes') },
    }
    const tab = mount(PresetTab, { props: { state } })
    const column = tab.get('.preset__column')

    expect(column.find('.curve-slider__island').exists()).toBe(false)
    expect(column.find('[data-preset="unpointed"]').exists()).toBe(true)
    expect(column.find('[data-preset="stopped"]').exists()).toBe(true)
  })
})

// // Every figure shown for a chance of recall is a percentage: the mark on the
// // curve, the words beside it, and the axis. The row it is typed into is one too.
describe('the row a chance of recall is typed into', () => {
  it('remains in per cent, and is bounded and stepped in per cent', () => {
    const { tab } = mountPresetTab({ goal: 'retention' }, { goal: 'retention', retention: 0.87 })
    const field = tab
      .findAll('[role="spinbutton"]')
      .find((one) => one.attributes('aria-valuemax') === '99')

    expect(field).toBeDefined()
    expect((field?.element as HTMLInputElement).value).toBe('87')
    expect(field?.attributes('aria-valuemin')).toBe('70')
    expect(field?.attributes('aria-valuenow')).toBe('87')
  })

  it('passes a percentage back as the share the settings hold', async () => {
    const { tab, recorded } = mountPresetTab(
      { goal: 'retention' },
      { goal: 'retention', retention: 0.87 },
    )
    const field = tab
      .findAll('[role="spinbutton"]')
      .find((one) => one.attributes('aria-valuemax') === '99')

    await field?.setValue('90')
    expect(recorded).toStrictEqual(['type retention 0.9'])
  })
})

// // The rules are a choice between two, and focus returns to the line that
// // requested them.
describe('the rules under the learned row', () => {
  it('marks the rule in force and returns the focus to the line that requested', async () => {
    // Attached to the page, because taking the focus back is what is measured.
    const one = createTab({}, { learned: 'interval' })
    const tab = mount(PresetTab, { props: { state: one.state }, attachTo: document.body })
    const line = tab.get('[data-preset="choice"]')
    await line.trigger('click')

    // The menu is drawn onto the page and not inside the tab.
    const items = [...document.querySelectorAll('[role="menuitemradio"]')]
    expect(items.map((one) => one.getAttribute('aria-checked'))).toStrictEqual(['true', 'false'])

    ;(items[1] as HTMLElement).click()
    await tab.vm.$nextTick()
    await tab.vm.$nextTick()
    expect(document.activeElement).toBe(line.element)
  })
})
