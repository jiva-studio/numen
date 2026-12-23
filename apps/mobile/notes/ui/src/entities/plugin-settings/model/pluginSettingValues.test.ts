import { describe, expect, it } from 'vitest'
import { asValue, type Result } from '@numen/result'
import type { DeclaringPlugin } from '../lib/declaredSetting'
import { createPluginSettingValues } from './pluginSettingValues'

const PLEX = 'org.example.plex'

const createPlugins = (value: number): readonly DeclaringPlugin[] => [
  { id: PLEX, name: 'Plex', settings: [{ key: 'lineThickness', type: 'range', title: 'Line thickness', value }] },
]

describe('createPluginSettingValues', () => {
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
