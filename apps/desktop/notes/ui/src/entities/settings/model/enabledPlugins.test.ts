/** Which plugins the window takes as enabled, from the settings and from what the core announces. */
import { describe, expect, it } from 'vitest'
import { shallowRef } from 'vue'
import { createEmitter } from '@/shared/api/emitter'
import type { SettingEdit } from '../lib/configuration'
import { createEnabledPlugins } from './enabledPlugins'

const PLEX = 'org.example.plex'
const SCANS = 'org.example.scans'

const setup = () => {
  const listed = shallowRef([{ id: PLEX }])
  const disabled = new Set<string>()
  const changes = createEmitter<readonly SettingEdit[]>()
  const plugins = createEnabledPlugins({
    changes,
    plugins: listed,
    getCommittedSetting: ([id = '']) => !disabled.has(id),
  })
  plugins.takePlugins()
  return { plugins, listed, disabled, announce: changes.emit }
}

describe('the enabled plugins', () => {
  it('are as the settings name them when they are first listed', () => {
    const { plugins, listed, disabled } = setup()
    listed.value = [{ id: PLEX }, { id: SCANS }]
    disabled.add(SCANS)

    plugins.takePlugins()

    expect(plugins.isPluginEnabled(PLEX)).toBe(true)
    expect(plugins.isPluginEnabled(SCANS)).toBe(false)
  })

  it('change with what the core announces and not with the settings', () => {
    const { plugins, disabled, announce } = setup()
    disabled.add(PLEX)
    plugins.takePlugins()
    expect(plugins.isPluginEnabled(PLEX)).toBe(true)

    announce([{ at: [PLEX, 'enabled'], value: 'false' }])
    disabled.clear()
    plugins.takePlugins()

    expect(plugins.isPluginEnabled(PLEX)).toBe(false)
  })

  it('do not change with a batch of other settings', () => {
    const { plugins, announce } = setup()

    announce([
      { at: [PLEX, 'layout'], value: 'false' },
      { at: [PLEX, 'enabled', 'nested'], value: 'false' },
    ])

    expect(plugins.isPluginEnabled(PLEX)).toBe(true)
  })

  it('are read from the settings again after the stream was lost', () => {
    const { plugins, disabled, announce } = setup()
    disabled.add(PLEX)

    announce([])

    expect(plugins.isPluginEnabled(PLEX)).toBe(false)
  })

  it('forget a plugin whose switch is gone', () => {
    const { plugins, disabled, announce } = setup()
    announce([{ at: [PLEX, 'enabled'], value: 'false' }])

    announce([{ at: [PLEX, 'enabled'], value: 'null' }])
    expect(plugins.isPluginEnabled(PLEX)).toBe(true)

    disabled.add(PLEX)
    expect(plugins.isPluginEnabled(PLEX)).toBe(false)
  })
})
