import { describe, expect, it } from 'vitest'
import { asValue, type Result } from '@numen/result'
import type { DeclaringPlugin } from '../lib/declaredSetting'
import { createPluginSettingValues } from './pluginSettingValues'

const PLEX = 'org.example.plex'

const createPlugins = (value: number): readonly DeclaringPlugin[] => [
  {
    id: PLEX,
    name: 'Plex',
    settings: [{ key: 'lineThickness', type: 'range', title: 'Line thickness', value }],
  },
]

describe('createPluginSettingValues', () => {
  it('invalidates the vault listing only when the active provider or its server changes', async () => {
    const values = createPluginSettingValues({
      read: () =>
        Promise.resolve(
          asValue([{ id: 'cloud', name: 'Cloud', capabilities: ['vault.provider'], settings: [] }]),
        ),
      write: () => Promise.resolve(asValue(undefined)),
    })
    await values.api.read()
    const initial = values.getProviderScope('vault.provider')
    expect(initial).toBeDefined()
    let changes = 0
    values.watchProvider('vault.provider', () => {
      changes++
    })

    await values.api.write('cloud/interval', 30)
    expect(changes).toBe(0)
    await values.api.write('cloud/server', 'https://other.example')
    expect(values.getProviderScope('vault.provider')).not.toBe(initial)
    await values.api.write('cloud/enabled', false)
    expect(values.getProviderScope('vault.provider')).toBeUndefined()
    expect(changes).toBe(2)
  })

  it('keeps a value written while a slower read brings the last one', async () => {
    let answer: (read: Result<readonly DeclaringPlugin[], string>) => void = () => undefined
    const values = createPluginSettingValues({
      read: () =>
        new Promise((resolve) => {
          answer = resolve
        }),
      write: () => Promise.resolve(asValue(undefined)),
    })
    const reading = values.api.read()

    await values.api.write(`${PLEX}/lineThickness`, 4)
    answer(asValue(createPlugins(2)))
    await reading

    expect(values.getSetting(PLEX, 'lineThickness')).toBe(4)
  })
})
