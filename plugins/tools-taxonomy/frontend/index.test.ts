import { describe, expect, it } from 'vitest'
import {
  createMockHostServices,
  createMockPickerHost,
  createMockPluginContext,
} from '@numen/plugin-sdk/testing'
import { activate } from './index'

describe('tools-taxonomy plugin activation', () => {
  it('registers slot views and both commands when picker host is available', () => {
    const plugin = createMockPluginContext({ pluginId: 'md.numen.tools.taxonomy' })
    const host = createMockHostServices({ picker: createMockPickerHost() })

    activate(plugin, host)

    expect(plugin.getRegisteredSlotViews().map((v) => v.id)).toStrictEqual([
      'file-tags',
      'plex-tags',
    ])
    expect(plugin.getRegisteredCommands().map((c) => c.id)).toStrictEqual([
      'tags.delete',
      'tags.set',
    ])

    plugin.dispose()
    expect(plugin.getRegisteredSlotViews()).toStrictEqual([])
    expect(plugin.getRegisteredCommands()).toStrictEqual([])
  })

  it('registers only delete command when picker host is absent', () => {
    const plugin = createMockPluginContext({ pluginId: 'md.numen.tools.taxonomy' })
    const host = createMockHostServices()

    activate(plugin, host)

    expect(plugin.getRegisteredCommands().map((c) => c.id)).toStrictEqual(['tags.delete'])
    plugin.dispose()
    expect(plugin.getRegisteredCommands()).toStrictEqual([])
  })
})
