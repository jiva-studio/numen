import { describe, expect, it } from 'vitest'
import { asFailure, asValue } from '@numen/result'
import type { PluginSettingsApi, SettingValue } from '@/entities/plugin-settings'
import { usePluginSettings } from './usePluginSettings'

const INTERVAL = 'md.example.sync/syncIntervalSeconds'

function createSettingsCore(refused: SettingValue): PluginSettingsApi {
  return {
    read: () => Promise.resolve(asValue([])),
    write: (_name, value) =>
      Promise.resolve(value === refused ? asFailure('the core refused the value') : asValue(undefined)),
  }
}

describe('usePluginSettings', () => {
  it('puts back the value last written when a later write fails', async () => {
    const settings = usePluginSettings(createSettingsCore(900))

    await settings.write(INTERVAL, 300)
    await settings.write(INTERVAL, 900)

    expect(settings.changed[INTERVAL]).toBe(300)
    expect(settings.problem.value).toBe('the core refused the value')
  })

  it('puts back the value read when the first write fails', async () => {
    const settings = usePluginSettings(createSettingsCore(900))

    await settings.write(INTERVAL, 900)

    expect(INTERVAL in settings.changed).toBe(false)
  })
})
