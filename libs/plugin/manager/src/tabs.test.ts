import { describe, expect, it } from 'vitest'
import {
  getFirstPluginTab,
  isContributedTab,
  getPanelElementId,
  getPluginTabs,
  getTabElementId,
  getTabIndexForKey,
} from './tabs'

describe('getPluginTabs', () => {
  it('lists Settings, Slots, About, Contributes, Code audit and Data in that order', () => {
    expect(
      getPluginTabs({ hasSettings: true, hasSlots: true, hasData: true }).map((one) => one.text),
    ).toStrictEqual(['Settings', 'Slots', 'About', 'Contributes', 'Code audit', 'Data'])
  })

  it('puts Quality after Contributes where the registry reports on the plugin', () => {
    expect(
      getPluginTabs({ hasSettings: false, hasData: false, hasQuality: true }).map((one) => one.id),
    ).toStrictEqual(['about', 'contributions', 'quality', 'audit'])
  })

  it('puts Version history last where the registry lists releases of the plugin', () => {
    expect(
      getPluginTabs({ hasSettings: false, hasData: true, hasReleases: true }).map((one) => one.id),
    ).toStrictEqual(['about', 'contributions', 'audit', 'data', 'versions'])
  })

  it('leaves out Data where the plugin has none', () => {
    expect(getPluginTabs({ hasSettings: true, hasData: false }).map((one) => one.id)).toStrictEqual(
      ['settings', 'about', 'contributions', 'audit'],
    )
  })

  it('leaves out Settings where the plugin has none', () => {
    expect(
      getPluginTabs({ hasSettings: false, hasData: false }).map((one) => one.id),
    ).toStrictEqual(['about', 'contributions', 'audit'])
  })
})

describe('getFirstPluginTab', () => {
  it('is Settings with settings and About without', () => {
    expect(getFirstPluginTab(true)).toBe('settings')
    expect(getFirstPluginTab(false)).toBe('about')
  })
})

describe('getTabIndexForKey', () => {
  it('steps with the arrow keys and wraps around', () => {
    expect(getTabIndexForKey('ArrowRight', 0, 3)).toBe(1)
    expect(getTabIndexForKey('ArrowRight', 2, 3)).toBe(0)
    expect(getTabIndexForKey('ArrowLeft', 0, 3)).toBe(2)
  })

  it('goes to the first tab on Home and to the last on End', () => {
    expect(getTabIndexForKey('Home', 2, 4)).toBe(0)
    expect(getTabIndexForKey('End', 0, 4)).toBe(3)
  })

  it('answers nothing for another key', () => {
    expect(getTabIndexForKey('Enter', 1, 3)).toBeUndefined()
    expect(getTabIndexForKey('ArrowDown', 1, 3)).toBeUndefined()
  })
})

describe('the ids of a tab and its panel', () => {
  it('differ, and both carry the base and the tab', () => {
    expect(getTabElementId('plugin-a', 'about')).toBe('plugin-a-tab-about')
    expect(getPanelElementId('plugin-a', 'about')).toBe('plugin-a-panel-about')
  })
})

describe('the Slots tab', () => {
  it('is there only where the plugin has slot entries, after Settings', () => {
    expect(
      getPluginTabs({ hasSettings: true, hasSlots: true, hasData: false }).map((one) => one.id),
    ).toStrictEqual(['settings', 'slots', 'about', 'contributions', 'audit'])
    expect(getPluginTabs({ hasSettings: true, hasData: false }).map((one) => one.id)).not.toContain(
      'slots',
    )
  })
})

describe('the tabs a plugin contributes', () => {
  const contributed = [{ id: 'sync', title: 'Sync' }]

  it('follow Settings and come before Slots, About, Contributes, Code audit and Data', () => {
    expect(
      getPluginTabs({ hasSettings: true, hasSlots: true, hasData: true, contributed }).map(
        (one) => one.text,
      ),
    ).toStrictEqual(['Settings', 'Sync', 'Slots', 'About', 'Contributes', 'Code audit', 'Data'])
  })

  it('come first where the plugin has no Settings tab', () => {
    expect(
      getPluginTabs({ hasSettings: false, hasData: false, contributed }).map((one) => one.id),
    ).toStrictEqual(['sync', 'about', 'contributions', 'audit'])
  })

  it('leave the tabs of a plugin that contributes none as they were', () => {
    expect(
      getPluginTabs({ hasSettings: true, hasData: false, contributed: [] }).map((one) => one.id),
    ).toStrictEqual(['settings', 'about', 'contributions', 'audit'])
  })

  it('get element ids from their own id', () => {
    expect(getTabElementId('plugin-a', 'sync')).toBe('plugin-a-tab-sync')
    expect(getPanelElementId('plugin-a', 'sync')).toBe('plugin-a-panel-sync')
  })
})

describe('isContributedTab', () => {
  const contributed = [{ id: 'chart', title: 'Chart' }] as never

  it('is true for the id of a tab the plugin contributes', () => {
    expect(isContributedTab(contributed, 'chart')).toBe(true)
  })

  it('is false for a built-in tab and where nothing is contributed', () => {
    expect(isContributedTab(contributed, 'about')).toBe(false)
    expect(isContributedTab([], 'chart')).toBe(false)
  })
})
