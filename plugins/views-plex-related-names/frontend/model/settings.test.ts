/** The settings of the names, as the plugin context holds them. */
import { describe, expect, it } from 'vitest'
import { createMockPluginContext } from '@numen/plugin-sdk/testing'
import { readSettings } from './settings'

const createContext = (initialSettings = {}) =>
  createMockPluginContext({ pluginId: 'md.numen.views.plex.related.names', initialSettings })

describe('the setting showRelationArrows', () => {
  it('is on where nothing is set', () => {
    expect(readSettings(createContext()).showRelationArrows.value).toBe(true)
  })

  it('is off when it is set to false', () => {
    expect(
      readSettings(createContext({ showRelationArrows: false })).showRelationArrows.value,
    ).toBe(false)
  })

  it('is on for a value that is not a yes or no', () => {
    expect(readSettings(createContext({ showRelationArrows: 'no' })).showRelationArrows.value).toBe(
      true,
    )
  })

  it('follows a change of the setting', () => {
    const context = createContext()
    const settings = readSettings(context)

    context.setSetting('showRelationArrows', false)
    expect(settings.showRelationArrows.value).toBe(false)

    context.setSetting('showRelationArrows', true)
    expect(settings.showRelationArrows.value).toBe(true)
  })

  it('returns to the default when a stored change has no boolean value', () => {
    const context = createContext({ showRelationArrows: false })
    const settings = readSettings(context)
    context.setSetting('showRelationArrows', 0)
    expect(settings.showRelationArrows.value).toBe(true)
  })
})

describe('the setting namesPerNote', () => {
  it('defaults to 6 where nothing is set or the value is not a finite number', () => {
    expect(readSettings(createContext()).namesPerNote.value).toBe(6)
    expect(readSettings(createContext({ namesPerNote: '8' })).namesPerNote.value).toBe(6)
    expect(readSettings(createContext({ namesPerNote: Number.NaN })).namesPerNote.value).toBe(6)
    expect(
      readSettings(createContext({ namesPerNote: Number.POSITIVE_INFINITY })).namesPerNote.value,
    ).toBe(6)
  })

  it('rounds and clamps a finite number between 1 and 12 and follows changes', () => {
    const context = createContext({ namesPerNote: 4.6 })
    const settings = readSettings(context)
    expect(settings.namesPerNote.value).toBe(5)

    context.setSetting('namesPerNote', 0)
    expect(settings.namesPerNote.value).toBe(1)

    context.setSetting('namesPerNote', 20)
    expect(settings.namesPerNote.value).toBe(12)

    context.setSetting('namesPerNote', '2')
    expect(settings.namesPerNote.value).toBe(6)
  })
})
