/**
 * Which preset schedules a deck, and what a choice of another came to.
 */
import { shallowRef } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import { StopReason } from '../../../lib/stop'
import { asFailure, asValue } from '@numen/plugin-sdk'
import { DEFAULTS, NO_BOUNDS, type Presets } from '../../../lib/presets'
import type { PresetReadResult, PresetWriteResult } from '../../../lib/presetResults'
import { t } from '../../../lib/t'
import { createDeckSchedule } from './deckSchedule'

const SCHEDULING = { stops: StopReason.NOTHING, stopsOn: StopReason.NOTHING }

const named = (path: string, title: string, problems: string[] = []): PresetReadResult =>
  asValue({
    preset: { path, title, settings: DEFAULTS, problems, ...SCHEDULING },
    at: '',
    version: 1n,
    bounds: NO_BOUNDS,
  })

const fakePresets = () => {
  const state = {
    read: named('Slow.md', 'Slow') as PresetReadResult,
    isReadDown: false,
    write: asValue({ at: '', version: 1n }) as PresetWriteResult,
    isWriteDown: false,
  }
  const scheduleDeck = vi.fn<Presets['scheduleDeck']>(async () => {
    if (state.isWriteDown) throw new Error('down')
    return state.write
  })
  const getDeckPreset = vi.fn<Presets['getDeckPreset']>(async () => {
    if (state.isReadDown) throw new Error('down')
    return state.read
  })
  return { presets: { getDeckPreset, scheduleDeck }, state, getDeckPreset, scheduleDeck }
}

const open = () => {
  const fake = fakePresets()
  const version = shallowRef('version 1')
  const file = {
    path: 'Animals.md',
    version,
    getPath: (): string => file.path,
    flush: async () => {
      version.value = 'version 2'
    },
  }
  return { ...fake, file, schedule: createDeckSchedule(fake.presets, file) }
}

describe('the preset a deck is scheduled by', () => {
  it('is the defaults where nothing was read', () => {
    const { schedule } = open()

    expect(schedule.scheduled.value).toStrictEqual({
      path: '',
      name: t('preset.defaults'),
      errorMessage: '',
    })
  })

  it('is the defaults where the vault rejected the read', async () => {
    const { schedule, state } = open()
    state.read = asFailure('notFound')

    await schedule.refresh()

    expect(schedule.scheduled.value.path).toBe('')
  })

  it('is the defaults where the read reached nothing', async () => {
    const { schedule, state } = open()
    state.read = asValue({ preset: null, at: '', version: 0n, bounds: NO_BOUNDS })

    await schedule.refresh()

    expect(schedule.scheduled.value.name).toBe(t('preset.defaults'))
  })

  it('remains where the read failed after a preset was read', async () => {
    const { schedule, state } = open()
    await schedule.refresh()
    state.isReadDown = true

    await schedule.refresh()

    expect(schedule.scheduled.value.path).toBe('Slow.md')
  })

  it('is the preset the vault says the deck names, under its title', async () => {
    const { schedule } = open()

    await schedule.refresh()

    expect(schedule.scheduled.value).toStrictEqual({
      path: 'Slow.md',
      name: 'Slow',
      errorMessage: '',
    })
  })

  it('is named by its file where it carries no title', async () => {
    const { schedule, state } = open()
    state.read = named('presets/Slow.md', '')

    await schedule.refresh()

    expect(schedule.scheduled.value.name).toBe('Slow.md')
  })

  it('is read at the path the file has now', async () => {
    const { schedule, file, getDeckPreset } = open()
    file.path = 'Beasts.md'

    await schedule.refresh()

    expect(getDeckPreset).toHaveBeenCalledExactlyOnceWith('Beasts.md')
  })

  it('says the first problem against what the deck names', async () => {
    const { schedule, state } = open()
    state.read = named('Slow.md', 'Slow', ['First', 'Second'])

    await schedule.refresh()

    expect(schedule.scheduled.value.errorMessage).toBe('First')
  })

  it('is the defaults carrying the problem where the deck names no file', async () => {
    const { schedule, state } = open()
    state.read = named('', '', ['Gone'])

    await schedule.refresh()

    expect(schedule.scheduled.value).toStrictEqual({
      path: '',
      name: t('preset.defaults'),
      errorMessage: 'Gone',
    })
  })
})

describe('a deck put on a preset', () => {
  it('is handed to the vault with the version its unsaved text was written as', async () => {
    const { schedule, scheduleDeck } = open()

    await schedule.scheduleDeck('Slow.md')

    expect(scheduleDeck).toHaveBeenCalledExactlyOnceWith('Animals.md', 'Slow.md', 'version 2')
  })

  it('is at the version the vault answers from then on', async () => {
    const { schedule, state, file } = open()
    state.write = asValue({ at: 'version 3', version: 3n })

    await schedule.scheduleDeck('Slow.md')

    expect(file.version.value).toBe('version 3')
  })

  it('keeps its version where the vault refused', async () => {
    const { schedule, state, file } = open()
    state.write = asFailure('changed' as const)

    await schedule.scheduleDeck('Slow.md')

    expect(file.version.value).toBe('version 2')
  })

  it('draws the preset it was put on', async () => {
    const { schedule } = open()

    await schedule.scheduleDeck('Slow.md')

    expect(schedule.scheduled.value.path).toBe('Slow.md')
  })

  it('says nothing once it was put on, whatever an earlier choice came to', async () => {
    const { schedule, state } = open()
    state.write = asFailure('notFound')
    await schedule.scheduleDeck('Slow.md')
    expect(schedule.scheduled.value.errorMessage).toBe(t('deck.notScheduled'))
    state.write = asValue({ at: '', version: 1n })

    await schedule.scheduleDeck('Slow.md')

    expect(schedule.scheduled.value.errorMessage).toBe('')
  })

  it('says the file changed where the vault says so', async () => {
    const { schedule, state } = open()
    state.write = asFailure('changed' as const)

    await schedule.scheduleDeck('Slow.md')

    expect(schedule.scheduled.value.errorMessage).toBe(t('deck.notScheduledChanged'))
  })

  it('says the vault could not be reached, and reads no preset', async () => {
    const { schedule, state, getDeckPreset } = open()
    state.isWriteDown = true

    await schedule.scheduleDeck('Slow.md')

    expect(schedule.scheduled.value.errorMessage).toBe(t('file.unreachable'))
    expect(getDeckPreset).not.toHaveBeenCalled()
  })
})
