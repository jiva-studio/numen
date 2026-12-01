import { describe, expect, it, vi } from 'vitest'
import { SETTINGS_OPEN_COMMAND } from '@numen/plugin-sdk'
import { createMockHostServices, createMockPluginContext } from '@numen/plugin-sdk/testing'
import { createSettingsOpener } from './settings'

describe('createSettingsOpener', () => {
  it('does not throw when host has no commands', () => {
    const host = createMockHostServices()
    const { commands: _commands, ...uiWithoutCommands } = host.ui
    const showSpy = vi.spyOn(host.ui.notices, 'show')
    const plugin = createMockPluginContext({ pluginId: 'md.numen.views.agent.chat' })
    const open = createSettingsOpener(plugin, { ui: uiWithoutCommands })

    expect(() => open()).not.toThrow()
    expect(showSpy).not.toHaveBeenCalled()
  })

  it('runs the settings command and reports failures via notices', async () => {
    const host = createMockHostServices()
    const showSpy = vi.spyOn(host.ui.notices, 'show')
    const run = vi.fn(async (): Promise<string> => {
      throw new Error('cannot open settings')
    })
    const plugin = createMockPluginContext({ pluginId: 'md.numen.views.agent.chat' })
    const open = createSettingsOpener(plugin, {
      ui: {
        ...host.ui,
        commands: {
          getIds: () => [],
          watch: () => ({ dispose: () => undefined }),
          listItems: async () => [],
          run,
        },
      },
    })

    open()
    await Promise.resolve()
    await Promise.resolve()

    expect(run).toHaveBeenCalledWith(SETTINGS_OPEN_COMMAND, undefined, undefined, {
      plugin: 'md.numen.views.agent.chat',
    })
    expect(showSpy).toHaveBeenCalledWith('Numen is not responding; retrying', 'error')
  })
})
