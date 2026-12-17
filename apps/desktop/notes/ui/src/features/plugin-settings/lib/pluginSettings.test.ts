import { describe, expect, it } from 'vitest'
import type { PluginInfo, PluginSettingInfo } from '@/entities/settings'
import { createPluginInfo } from '@/testing/settings/installation'
import { hasPluginSettings, hasRowSettings, isListSetting, isRowSetting } from './pluginSettings'

const setting = (type: PluginSettingInfo['type'], isShown?: boolean): PluginSettingInfo => ({
  key: type,
  type,
  title: type,
  description: '',
  default: type === 'list' ? [] : false,
  ...(isShown === undefined ? {} : { isShown }),
})

const plugin = (settings: readonly PluginSettingInfo[]): PluginInfo =>
  createPluginInfo('sample.tasks', 'Tasks', { settings: [...settings] })

describe('the kinds of setting the Settings tab draws', () => {
  it('draws a list as a card of its own and never as a row', () => {
    expect(isListSetting(setting('list'))).toBe(true)
    expect(isRowSetting(setting('list'))).toBe(false)
    expect(hasRowSettings([setting('list')])).toBe(false)
  })

  it('draws a switch as a row and connections, slots and launch rules as neither', () => {
    expect(isRowSetting(setting('boolean'))).toBe(true)
    expect(isRowSetting(setting('connections'))).toBe(false)
    expect(isRowSetting(setting('slots'))).toBe(false)
    expect(isRowSetting(setting('launchRules'))).toBe(false)
  })

  it('has settings to draw when the only setting is a list', () => {
    expect(hasPluginSettings(plugin([setting('list')]))).toBe(true)
  })

  it('has nothing to draw when the only list is hidden', () => {
    expect(hasPluginSettings(plugin([setting('list', false)]))).toBe(false)
  })
})
