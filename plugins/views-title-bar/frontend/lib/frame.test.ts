import { describe, expect, it } from 'vitest'
import {
  getControls,
  getControlsRoom,
  isBarShown,
  readButtonsSetting,
  readHideInFullscreenSetting,
} from './frame'

describe('readButtonsSetting', () => {
  it('returns mac or none when set, and defaults to windows otherwise', () => {
    expect(readButtonsSetting('mac')).toBe('mac')
    expect(readButtonsSetting('none')).toBe('none')
    expect(readButtonsSetting('windows')).toBe('windows')
    expect(readButtonsSetting(undefined)).toBe('windows')
    expect(readButtonsSetting('unknown')).toBe('windows')
    expect(readButtonsSetting(42)).toBe('windows')
  })
})

describe('getControls', () => {
  it('uses native-mac on darwin and the configured style on other platforms', () => {
    expect(getControls('darwin', 'windows')).toBe('native-mac')
    expect(getControls('darwin', 'none')).toBe('native-mac')
    expect(getControls('linux', 'mac')).toBe('mac')
    expect(getControls('windows', 'none')).toBe('none')
  })
})

describe('getControlsRoom', () => {
  it('reserves trailing space for windows, leading space for mac, and fullscreen-aware space for native-mac', () => {
    expect(getControlsRoom('windows', false)).toStrictEqual({ lead: 0, trail: 132 })
    expect(getControlsRoom('windows', true)).toStrictEqual({ lead: 0, trail: 132 })
    expect(getControlsRoom('mac', false)).toStrictEqual({ lead: 76, trail: 0 })
    expect(getControlsRoom('mac', true)).toStrictEqual({ lead: 76, trail: 0 })
    expect(getControlsRoom('native-mac', false)).toStrictEqual({ lead: 80, trail: 0 })
    expect(getControlsRoom('native-mac', true)).toStrictEqual({ lead: 0, trail: 0 })
  })
})

describe('readHideInFullscreenSetting', () => {
  it('turns on for true only', () => {
    expect(readHideInFullscreenSetting(true)).toBe(true)
    for (const value of [false, undefined, 'true', 1, null]) {
      expect(readHideInFullscreenSetting(value)).toBe(false)
    }
  })
})

describe('isBarShown', () => {
  it('hides the bar only when the setting is on and the window is in full screen', () => {
    expect(isBarShown(true, true)).toBe(false)
    expect(isBarShown(true, false)).toBe(true)
    expect(isBarShown(false, true)).toBe(true)
    expect(isBarShown(false, false)).toBe(true)
  })
})
