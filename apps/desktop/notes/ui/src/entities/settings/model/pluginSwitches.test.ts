/** Which plugins the window takes as enabled, from the settings and from what the core announces. */
import { describe, expect, it } from 'vitest'
import { shallowRef } from 'vue'
import { createPluginSwitches } from './pluginSwitches'

const PLEX = 'org.example.plex'
const SCANS = 'org.example.scans'

const setup = () => {
  const listed = shallowRef([{ id: PLEX }])
  const disabled = new Set<string>()
  const plugins = createPluginSwitches(listed, ([id = '']) => !disabled.has(id))
  plugins.takePlugins()
  return { plugins, listed, disabled, announce: plugins.changes.emit }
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

  it('count each announcement, also of the value they already have', () => {
    const { plugins, announce } = setup()
    expect(plugins.getAnnouncementCount(PLEX)).toBe(0)

    announce([{ at: [PLEX, 'enabled'], value: 'true' }])
    announce([{ at: [PLEX, 'enabled'], value: 'true' }])

    expect(plugins.getAnnouncementCount(PLEX)).toBe(2)
    expect(plugins.getAnnouncementCount(SCANS)).toBe(0)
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
