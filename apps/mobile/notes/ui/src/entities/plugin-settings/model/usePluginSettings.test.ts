import { describe, expect, it, vi } from 'vitest'
import { asFailure, asValue, type Result } from '@numen/result'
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

function createWaitingCore() {
  const waiting: ((answer: Result<undefined, string>) => void)[] = []
  const api: PluginSettingsApi = {
    read: () => Promise.resolve(asValue([])),
    write: () => new Promise((resolve) => waiting.push(resolve)),
  }
  const answerNext = async (answer: Result<undefined, string>): Promise<void> => {
    await vi.waitFor(() => expect(waiting).not.toHaveLength(0))
    waiting.shift()?.(answer)
  }
  return { api, answerNext }
}

describe('usePluginSettings', () => {
  it('puts back the value last written when a later write fails', async () => {
    const settings = usePluginSettings(createSettingsCore(900))

    expect(await settings.write(INTERVAL, 300)).toStrictEqual(asValue(undefined))
    expect(await settings.write(INTERVAL, 900)).toStrictEqual(asFailure('the core failed the value'))

    expect(settings.changed[INTERVAL]).toBe(300)
    expect(settings.problem.value).toBe('')
  })

  it('puts back the value read when the first write fails', async () => {
    const settings = usePluginSettings(createSettingsCore(900))

    await settings.write(INTERVAL, 900)

    expect(INTERVAL in settings.changed).toBe(false)
  })

  it('keeps the newer value when an earlier write fails', async () => {
    const { api, answerNext } = createWaitingCore()
    const settings = usePluginSettings(api)

    const writes = [settings.write(INTERVAL, 300), settings.write(INTERVAL, 900)]
    await answerNext(asFailure('the core failed the value'))
    await writes[0]
    expect(settings.changed[INTERVAL]).toBe(900)
    await answerNext(asValue(undefined))

    expect(await Promise.all(writes)).toStrictEqual([asValue(undefined), asValue(undefined)])
    expect(settings.changed[INTERVAL]).toBe(900)
  })

  it('puts back the earlier value when the newer of two overlapping writes fails', async () => {
    const { api, answerNext } = createWaitingCore()
    const settings = usePluginSettings(api)

    const writes = [settings.write(INTERVAL, 300), settings.write(INTERVAL, 900)]
    await answerNext(asValue(undefined))
    await answerNext(asFailure('the core failed the value'))

    expect(await Promise.all(writes)).toStrictEqual([
      asValue(undefined),
      asFailure('the core failed the value'),
    ])
    expect(settings.changed[INTERVAL]).toBe(300)
  })
})
