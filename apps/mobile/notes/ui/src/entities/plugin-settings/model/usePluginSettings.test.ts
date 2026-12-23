import { describe, expect, it } from 'vitest'
import { asFailure, asValue } from '@numen/result'
import type { PluginSettingsApi } from '../api/pluginSettings'
import type { SettingValue } from '../lib/declaredSetting'
import { usePluginSettings } from './usePluginSettings'

const INTERVAL = 'md.example.sync/syncIntervalSeconds'

function createSettingsCore(failing: SettingValue): PluginSettingsApi {
  return {
    read: () => Promise.resolve(asValue([])),
    write: (_name, value) =>
      Promise.resolve(value === failing ? asFailure('the core failed the value') : asValue(undefined)),
  }
}

describe('usePluginSettings', () => {
  it('puts back the value last written when a later write fails', async () => {
    const settings = usePluginSettings(createSettingsCore(900))

    await settings.write(INTERVAL, 300)
    await settings.write(INTERVAL, 900)

    expect(settings.changed[INTERVAL]).toBe(300)
    expect(settings.problem.value).toBe('the core failed the value')
  })

  it('puts back the value read when the first write fails', async () => {
    const settings = usePluginSettings(createSettingsCore(900))

    await settings.write(INTERVAL, 900)

    expect(INTERVAL in settings.changed).toBe(false)
  })
})
